package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"buf.build/go/protovalidate"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/pplmx/caelum/internal/reqctx"
	"google.golang.org/protobuf/proto"
)

// validateProto validates protobuf requests using protovalidate rules and
// reports the same INVALID_ARGUMENT taxonomy as domain validation.
func validateProto() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if msg, ok := req.(proto.Message); ok {
				if err := protovalidate.Validate(msg); err != nil {
					return nil, kerrors.BadRequest("INVALID_ARGUMENT", err.Error()).WithCause(err)
				}
			}
			return handler(ctx, req)
		}
	}
}

// requestLogging captures service metadata for HTTP, where transport-level
// observation logs every request, and logs completed gRPC requests directly.
func requestLogging(logger *slog.Logger) middleware.Middleware {
	if logger == nil {
		logger = slog.Default()
	}
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, err error) {
			start := time.Now()
			var kind, operation string
			if tr, ok := transport.FromServerContext(ctx); ok {
				kind = tr.Kind().String()
				operation = transportOperation(tr)
			}

			reply, err = handler(ctx, req)

			if state := requestStateFromContext(ctx); state != nil {
				if operation != "" {
					state.operation = operation
				}
				state.setError(err)
				return reply, err
			}

			code := http.StatusOK
			reason := "OK"
			errorMessage := ""
			if err != nil {
				info := safeErrorInfo(err)
				code = info.code
				reason = info.reason
				errorMessage = info.message
			}
			logServerRequest(ctx, logger, kind, operation, code, reason, errorMessage, time.Since(start))
			return reply, err
		}
	}
}

func transportOperation(tr transport.Transporter) string {
	if httpTr, ok := tr.(interface{ PathTemplate() string }); ok {
		if template := httpTr.PathTemplate(); template != "" {
			return template
		}
	}
	return tr.Operation()
}

func logServerRequest(
	ctx context.Context,
	logger *slog.Logger,
	component, operation string,
	code int,
	reason, errorMessage string,
	latency time.Duration,
) {
	attrs := []slog.Attr{
		slog.String("kind", "server"),
		slog.String("component", component),
		slog.String("operation", operation),
		slog.Int("code", code),
		slog.String("reason", reason),
		slog.Float64("latency", latency.Seconds()),
	}
	attrs = append(attrs, reqctx.LogAttrs(ctx)...)
	level := slog.LevelInfo
	switch {
	case code >= http.StatusInternalServerError:
		level = slog.LevelError
	case code >= http.StatusBadRequest:
		level = slog.LevelWarn
	}
	if errorMessage != "" {
		attrs = append(attrs, slog.String("error", errorMessage))
	}
	logger.LogAttrs(ctx, level, "server request", attrs...)
}
