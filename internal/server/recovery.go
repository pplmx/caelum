package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/pplmx/caelum/internal/reqctx"
)

// recoveryMiddleware catches panics without logging request payloads.
func recoveryMiddleware(logger *slog.Logger) middleware.Middleware {
	if logger == nil {
		logger = slog.Default()
	}
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, err error) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logPanic(ctx, logger, recovered)
					reply = nil
					err = kerrors.InternalServer("UNKNOWN", "unknown request error")
				}
			}()
			return handler(ctx, req)
		}
	}
}

// httpRecoveryFilter catches panics outside generated service handlers, such as
// custom probe routes or routing filters, and returns a consistent JSON error.
func httpRecoveryFilter(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			defer func() {
				if recovered := recover(); recovered != nil {
					logPanic(ctx, logger, recovered)
					state := requestStateFromContext(ctx)
					if state == nil || !state.wroteHeader {
						errorEncoder(w, r, kerrors.InternalServer("UNKNOWN", "unknown request error"))
					}
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func logPanic(ctx context.Context, logger *slog.Logger, recovered any) {
	var kind, operation string
	if tr, ok := transport.FromServerContext(ctx); ok {
		kind = tr.Kind().String()
		operation = transportOperation(tr)
	}
	if state := requestStateFromContext(ctx); state != nil && state.operation != "" {
		kind = "http"
		operation = state.operation
	}
	attrs := make([]slog.Attr, 0, 8)
	attrs = append(attrs,
		slog.String("kind", "server"),
		slog.String("component", kind),
		slog.String("operation", operation),
		slog.String("panic_type", fmt.Sprintf("%T", recovered)),
		slog.String("stack", string(debug.Stack())),
	)
	attrs = append(attrs, reqctx.LogAttrs(ctx)...)
	logger.LogAttrs(ctx, slog.LevelError, "panic recovered", attrs...)
}
