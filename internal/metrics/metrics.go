// Package metrics provides Prometheus instrumentation for server requests and
// Go runtime metrics.
package metrics

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry owns a Prometheus registry and the request instruments recorded by
// the server middleware.
type Registry struct {
	handler  http.Handler
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight *prometheus.GaugeVec
}

// New creates a Prometheus registry with Go runtime, process, and server
// request metrics.
func New() *Registry {
	registry := prometheus.NewRegistry()
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "caelum",
		Subsystem: "server",
		Name:      "requests_total",
		Help:      "Total server requests by transport, operation, and result code.",
	}, []string{"kind", "operation", "code", "reason"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "caelum",
		Subsystem: "server",
		Name:      "request_duration_seconds",
		Help:      "Server request latency in seconds.",
		Buckets:   []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
	}, []string{"kind", "operation"})
	inFlight := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "caelum",
		Subsystem: "server",
		Name:      "requests_in_flight",
		Help:      "Number of in-flight server requests.",
	}, []string{"kind"})

	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		requests,
		duration,
		inFlight,
	)
	return &Registry{
		handler:  promhttp.HandlerFor(registry, promhttp.HandlerOpts{}),
		requests: requests,
		duration: duration,
		inFlight: inFlight,
	}
}

// Handler returns the Prometheus HTTP scrape handler.
func (r *Registry) Handler() http.Handler {
	return r.handler
}

// TrackInFlight increments the in-flight gauge for kind and returns a function
// that decrements it. Callers must invoke the returned function exactly once.
func (r *Registry) TrackInFlight(kind string) func() {
	gauge := r.inFlight.WithLabelValues(kind)
	gauge.Inc()
	return gauge.Dec
}

// Observe records a completed server request.
func (r *Registry) Observe(
	kind, operation string,
	code int,
	reason string,
	duration time.Duration,
) {
	r.requests.WithLabelValues(kind, operation, strconv.Itoa(code), reason).Inc()
	r.duration.WithLabelValues(kind, operation).Observe(duration.Seconds())
}

// Middleware records request counts, latency, and in-flight requests for the
// configured transport.
func (r *Registry) Middleware() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, err error) {
			start := time.Now()
			kind := "unknown"
			operation := "unknown"
			if tr, ok := transport.FromServerContext(ctx); ok {
				kind = tr.Kind().String()
				operation = tr.Operation()
			}

			stopInFlight := r.TrackInFlight(kind)
			defer stopInFlight()

			reply, err = handler(ctx, req)

			code := kerrors.Code(err)
			reason := errorReason(err)
			r.Observe(kind, operation, code, reason, time.Since(start))
			return reply, err
		}
	}
}

func errorReason(err error) string {
	if err == nil {
		return "OK"
	}
	if reason := kerrors.Reason(err); reason != "" {
		return reason
	}
	if code := kerrors.Code(err); code > 0 {
		if text := http.StatusText(code); text != "" {
			return strings.ToUpper(strings.ReplaceAll(text, " ", "_"))
		}
	}
	return "UNKNOWN"
}
