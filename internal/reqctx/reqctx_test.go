package reqctx

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestRequestID(t *testing.T) {
	ctx := context.Background()
	if got := RequestID(ctx); got != "" {
		t.Fatalf("RequestID(background) = %q, want empty", got)
	}
	ctx = WithRequestID(ctx, "req-1")
	if got := RequestID(ctx); got != "req-1" {
		t.Fatalf("RequestID = %q, want req-1", got)
	}
}

func TestLogAttrs(t *testing.T) {
	ctx := WithRequestID(context.Background(), "req-2")
	spanCtx := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1, 2, 3},
		SpanID:     trace.SpanID{4, 5},
		TraceFlags: trace.FlagsSampled,
	})
	ctx = trace.ContextWithSpanContext(ctx, spanCtx)

	attrs := LogAttrs(ctx)
	values := make(map[string]string, len(attrs))
	for _, attr := range attrs {
		values[attr.Key] = attr.Value.String()
	}
	if values["request_id"] != "req-2" {
		t.Fatalf("request_id = %q, want req-2", values["request_id"])
	}
	if values["trace_id"] != spanCtx.TraceID().String() {
		t.Fatalf("trace_id = %q, want %q", values["trace_id"], spanCtx.TraceID().String())
	}
	if values["span_id"] != spanCtx.SpanID().String() {
		t.Fatalf("span_id = %q, want %q", values["span_id"], spanCtx.SpanID().String())
	}

	empty := LogAttrs(context.Background())
	if len(empty) != 0 {
		t.Fatalf("LogAttrs(background) = %v, want empty", empty)
	}
}
