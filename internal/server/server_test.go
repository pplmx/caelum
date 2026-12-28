package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport"
	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestRequestLoggingDropsCause(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	mw := requestLogging(logger)
	handler := mw(func(_ context.Context, _ any) (any, error) {
		return nil, kerrors.InternalServer("INTERNAL", "internal server error").
			WithCause(errors.New("secret=alice@example.com"))
	})
	if _, err := handler(t.Context(), nil); err == nil {
		t.Fatal("expected handler error")
	}

	output := buf.String()
	if strings.Contains(output, "alice@example.com") || strings.Contains(output, "cause") {
		t.Fatalf("request log leaked error cause: %q", output)
	}
	if !strings.Contains(output, "code=500") || !strings.Contains(output, "reason=INTERNAL") {
		t.Fatalf("request log missing status fields: %q", output)
	}
}

func TestRecoveryDropsRequestPayload(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	mw := recoveryMiddleware(logger)
	type payload struct {
		Body string
	}
	handler := mw(func(_ context.Context, _ any) (any, error) {
		panic("boom")
	})
	_, err := handler(t.Context(), &payload{Body: "private comment body"})
	if code := kerrors.Code(err); code != http.StatusInternalServerError {
		t.Fatalf("recovery code = %d, want 500", code)
	}
	output := buf.String()
	if strings.Contains(output, "private comment body") {
		t.Fatalf("recovery log leaked request payload: %q", output)
	}
	if !strings.Contains(output, "panic recovered") || !strings.Contains(output, "stack=") {
		t.Fatalf("recovery log missing panic details: %q", output)
	}
}

func TestValidateProtoUsesInvalidArgumentTaxonomy(t *testing.T) {
	mw := validateProto()
	handler := mw(func(_ context.Context, _ any) (any, error) {
		return "ok", nil
	})
	_, err := handler(t.Context(), &caelumv1.CreatePostRequest{Content: "body"})
	if got := kerrors.Code(err); got != http.StatusBadRequest {
		t.Fatalf("validation code = %d, want 400", got)
	}
	if got := kerrors.Reason(err); got != "INVALID_ARGUMENT" {
		t.Fatalf("validation reason = %q, want INVALID_ARGUMENT", got)
	}
}

func TestErrorAndResponseEncodersSanitizeAndFallback(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/posts", nil)
	req.Header.Set("Accept", "application/xml")
	recorder := httptest.NewRecorder()
	errorEncoder(recorder, req, errors.New("secret database value"))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("error status = %d, want 500", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("error Content-Type = %q, want application/json", got)
	}
	if strings.Contains(recorder.Body.String(), "secret") {
		t.Fatalf("error body leaked unknown error text: %q", recorder.Body.String())
	}

	response := httptest.NewRecorder()
	if err := responseEncoder(response, req, &caelumv1.ListPostsResponse{}); err != nil {
		t.Fatalf("responseEncoder() error = %v", err)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("response Content-Type = %q, want application/json", got)
	}
	if strings.Contains(response.Body.String(), "<") {
		t.Fatalf("response must not use XML fallback: %q", response.Body.String())
	}
}

type fakeTransportHeader map[string]string

func (h fakeTransportHeader) Get(key string) string { return h[key] }
func (h fakeTransportHeader) Set(key, value string) { h[key] = value }
func (h fakeTransportHeader) Add(key, value string) { h[key] = value }
func (h fakeTransportHeader) Values(key string) []string {
	if value, ok := h[key]; ok {
		return []string{value}
	}
	return nil
}
func (h fakeTransportHeader) Keys() []string {
	keys := make([]string, 0, len(h))
	for key := range h {
		keys = append(keys, key)
	}
	return keys
}

type fakeServerTransport struct {
	header fakeTransportHeader
}

func (t fakeServerTransport) Kind() transport.Kind            { return transport.KindGRPC }
func (t fakeServerTransport) Endpoint() string                { return "" }
func (t fakeServerTransport) Operation() string               { return "/caelum.v1.PostService/CreatePost" }
func (t fakeServerTransport) RequestHeader() transport.Header { return t.header }
func (t fakeServerTransport) ReplyHeader() transport.Header   { return t.header }

func TestGRPCTracingSanitizesErrorWithoutChangingReturnedError(t *testing.T) {
	previousProvider := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(previousProvider) })
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(provider)

	cause := errors.New("secret=alice@example.com")
	mw := grpcTracing()
	handler := mw(func(_ context.Context, _ any) (any, error) {
		return nil, kerrors.InternalServer("INTERNAL", "internal server error").WithCause(cause)
	})
	ctx := transport.NewServerContext(t.Context(), fakeServerTransport{header: fakeTransportHeader{}})
	_, err := handler(ctx, nil)
	if !errors.Is(err, cause) {
		t.Fatalf("returned error lost original cause: %v", err)
	}

	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("span count = %d, want 1", len(spans))
	}
	if strings.Contains(spans[0].Status.Description, "alice@example.com") {
		t.Fatalf("gRPC span status leaked cause: %q", spans[0].Status.Description)
	}
	for _, event := range spans[0].Events {
		if strings.Contains(event.Name, "alice@example.com") {
			t.Fatalf("gRPC span event leaked cause: %q", event.Name)
		}
	}
}

func TestHTTPObservationTracingSanitizesError(t *testing.T) {
	previousProvider := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(previousProvider) })
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(provider)

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	filter := httpObservationFilter{
		logger:         logger,
		tracingEnabled: true,
	}
	handler := filter.Apply(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		errorEncoder(
			w,
			r,
			kerrors.InternalServer("INTERNAL", "internal server error").
				WithCause(errors.New("secret=alice@example.com")),
		)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/posts", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("span count = %d, want 1", len(spans))
	}
	span := spans[0]
	if span.Status.Code != codes.Error {
		t.Fatalf("span status = %v, want Error", span.Status.Code)
	}
	if strings.Contains(span.Status.Description, "alice@example.com") {
		t.Fatalf("span status leaked cause: %q", span.Status.Description)
	}
	for _, event := range span.Events {
		if strings.Contains(event.Name, "alice@example.com") {
			t.Fatalf("span event leaked cause: %q", event.Name)
		}
	}
	if strings.Contains(logs.String(), "alice@example.com") {
		t.Fatalf("HTTP log leaked cause: %q", logs.String())
	}
}
