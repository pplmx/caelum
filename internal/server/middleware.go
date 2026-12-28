package server

import (
	"context"
	"log/slog"
	"time"

	"buf.build/go/protovalidate"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/pplmx/caelum/internal/reqctx"
	"google.golang.org/protobuf/proto"
)

// validateProto validates protobuf requests using protovalidate rules.
func validateProto() middleware.Middleware {
	return validate.Validator(func(v any) error {
		msg, ok := v.(proto.Message)
		if !ok {
			return nil
		}
		return protovalidate.Validate(msg)
	})
}

// requestLogging records request metadata and errors without logging request
// payloads, avoiding accidental exposure of post or comment content.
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
				operation = tr.Operation()
			}

			reply, err = handler(ctx, req)

			code := kerrors.Code(err)
			reason := "OK"
			if err != nil {
				reason = kerrors.Reason(err)
			}
			attrs := []slog.Attr{
				slog.String("kind", "server"),
				slog.String("component", kind),
				slog.String("operation", operation),
				slog.Int("code", code),
				slog.String("reason", reason),
				slog.Float64("latency", time.Since(start).Seconds()),
			}
			attrs = append(attrs, reqctx.LogAttrs(ctx)...)
			level := slog.LevelInfo
			switch {
			case code >= 500:
				level = slog.LevelError
			case code >= 400:
				level = slog.LevelWarn
			}
			if err != nil {
				attrs = append(attrs, slog.Any("error", err))
			}
			logger.LogAttrs(ctx, level, "server request", attrs...)
			return reply, err
		}
	}
}
