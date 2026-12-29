package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/pplmx/caelum/internal/metrics"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type httpRequestStateKey struct{}

type httpRequestState struct {
	start             time.Time
	status            int
	wroteHeader       bool
	operation         string
	errorCode         int
	errorReason       string
	errorMessage      string
	bodyExceeded      bool
	readTimeout       time.Duration
	serverReadTimeout time.Duration
	writer            http.ResponseWriter
}

func requestStateFromContext(ctx context.Context) *httpRequestState {
	if ctx == nil {
		return nil
	}
	state, _ := ctx.Value(httpRequestStateKey{}).(*httpRequestState)
	return state
}

func (s *httpRequestState) setError(err error) {
	if err == nil {
		s.errorCode = 0
		s.errorReason = ""
		s.errorMessage = ""
		return
	}
	info := safeErrorInfo(err)
	s.errorCode = info.code
	s.errorReason = info.reason
	s.errorMessage = info.message
}

func (s *httpRequestState) beginBodyRead() func() {
	if s == nil || s.readTimeout <= 0 || s.writer == nil {
		return func() {}
	}
	controller := http.NewResponseController(s.writer)
	if err := controller.SetReadDeadline(time.Now().Add(s.readTimeout)); err != nil {
		return func() {}
	}
	return func() {
		restore := time.Time{}
		if s.serverReadTimeout > 0 {
			restore = s.start.Add(s.serverReadTimeout)
		}
		_ = controller.SetReadDeadline(restore)
	}
}

type trackingResponseWriter struct {
	http.ResponseWriter
	state *httpRequestState
}

func (w *trackingResponseWriter) WriteHeader(statusCode int) {
	if !w.state.wroteHeader {
		w.state.status = statusCode
		w.state.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *trackingResponseWriter) Write(data []byte) (int, error) {
	if !w.state.wroteHeader {
		w.state.status = http.StatusOK
		w.state.wroteHeader = true
	}
	return w.ResponseWriter.Write(data)
}

func (w *trackingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

type httpObservationFilter struct {
	logger            *slog.Logger
	metrics           *metrics.Registry
	metricsEnabled    bool
	tracingEnabled    bool
	readTimeout       time.Duration
	serverReadTimeout time.Duration
}

func (f httpObservationFilter) Apply(next http.Handler) http.Handler {
	logger := f.logger
	if logger == nil {
		logger = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state := &httpRequestState{
			start:             time.Now(),
			status:            http.StatusOK,
			readTimeout:       f.readTimeout,
			serverReadTimeout: f.serverReadTimeout,
			writer:            w,
		}
		ctx := context.WithValue(r.Context(), httpRequestStateKey{}, state)

		var span trace.Span
		if f.tracingEnabled {
			ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.HeaderCarrier(r.Header))
			ctx, span = otel.Tracer("caelum").Start(
				ctx,
				"HTTP "+r.Method,
				trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(
					attribute.String("http.method", r.Method),
					attribute.String("http.target", r.URL.RequestURI()),
					attribute.String("client.address", r.RemoteAddr),
				),
			)
		}

		req := r.WithContext(ctx)
		tracker := &trackingResponseWriter{ResponseWriter: w, state: state}

		stopInFlight := func() {}
		if f.metricsEnabled {
			stopInFlight = f.metrics.TrackInFlight("http")
		}
		defer stopInFlight()

		next.ServeHTTP(tracker, req)

		operation := state.operation
		if operation == "" {
			operation = fallbackHTTPOperation(req)
		}
		code := state.status
		reason := state.errorReason
		if state.errorCode != 0 {
			code = state.errorCode
		}
		if reason == "" {
			reason = reasonForStatus(code)
		}
		latency := time.Since(state.start)

		if f.metricsEnabled {
			f.metrics.Observe("http", operation, code, reason, latency)
		}
		logServerRequest(ctx, logger, "http", operation, code, reason, state.errorMessage, latency)
		if span != nil {
			span.SetName(operation)
			span.SetAttributes(attribute.Int("http.response.status_code", state.status))
			if state.errorCode != 0 || state.status >= http.StatusInternalServerError {
				message := state.errorMessage
				if message == "" {
					message = http.StatusText(code)
				}
				span.SetStatus(codes.Error, message)
			} else {
				span.SetStatus(codes.Ok, "OK")
			}
			span.End()
		}
	})
}

func fallbackHTTPOperation(r *http.Request) string {
	switch r.URL.Path {
	case "/healthz", "/readyz", "/metrics":
		return r.URL.Path
	}
	switch strings.ToUpper(r.Method) {
	case http.MethodGet:
		return "http:get"
	case http.MethodPost:
		return "http:post"
	case http.MethodPut:
		return "http:put"
	case http.MethodPatch:
		return "http:patch"
	case http.MethodDelete:
		return "http:delete"
	case http.MethodHead:
		return "http:head"
	case http.MethodOptions:
		return "http:options"
	default:
		return "http:other"
	}
}

func reasonForStatus(code int) string {
	if code >= http.StatusOK && code < http.StatusMultipleChoices {
		return "OK"
	}
	switch code {
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case http.StatusRequestEntityTooLarge:
		return "PAYLOAD_TOO_LARGE"
	case 499:
		return "CLIENT_CLOSED"
	case http.StatusServiceUnavailable:
		return "SERVICE_UNAVAILABLE"
	case http.StatusGatewayTimeout:
		return "TIMEOUT"
	}
	text := strings.ToUpper(strings.ReplaceAll(http.StatusText(code), " ", "_"))
	if text == "" {
		return "UNKNOWN"
	}
	return text
}
