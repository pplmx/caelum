package server

import (
	"context"

	oteltracing "github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// grpcTracing creates server spans while recording only sanitized error data.
// The original error (including transport-specific status types) still flows
// to the gRPC transport.
func grpcTracing() middleware.Middleware {
	tracer := oteltracing.NewTracer(
		trace.SpanKindServer,
		oteltracing.WithTracerName("caelum"),
	)
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, err error) {
			if tr, ok := transport.FromServerContext(ctx); ok {
				ctx, span := tracer.Start(ctx, tr.Operation(), tr.RequestHeader())
				span.SetAttributes(attribute.String("rpc.system", tr.Kind().String()))
				defer func() {
					tracer.End(ctx, span, reply, sanitizeError(err))
				}()
			}
			return handler(ctx, req)
		}
	}
}
