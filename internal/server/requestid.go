package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/pplmx/caelum/internal/reqctx"
)

const (
	requestIDHeader  = "x-request-id"
	maxRequestIDSize = 64
)

// requestIDFilter resolves the request ID before routing so every HTTP
// response, including bind errors, redirects, probes, and body-limit failures,
// carries the same header and context value.
func requestIDFilter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := resolveRequestID(r.Header.Get(requestIDHeader))
		w.Header().Set(requestIDHeader, id)
		r = r.WithContext(reqctx.WithRequestID(r.Context(), id))
		next.ServeHTTP(w, r)
	})
}

func requestID() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, err error) {
			id := reqctx.RequestID(ctx)
			if validRequestID(id) == "" {
				id = generateRequestID()
				if tr, ok := transport.FromServerContext(ctx); ok {
					if incoming := validRequestID(tr.RequestHeader().Get(requestIDHeader)); incoming != "" {
						id = incoming
					}
				}
			} else {
				id = validRequestID(id)
			}
			if tr, ok := transport.FromServerContext(ctx); ok {
				tr.ReplyHeader().Set(requestIDHeader, id)
			}
			ctx = reqctx.WithRequestID(ctx, id)
			return handler(ctx, req)
		}
	}
}

func resolveRequestID(raw string) string {
	if id := validRequestID(raw); id != "" {
		return id
	}
	return generateRequestID()
}

func validRequestID(raw string) string {
	id := strings.TrimSpace(raw)
	if id == "" || len(id) > maxRequestIDSize {
		return ""
	}
	for i := range len(id) {
		c := id[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '.' && c != '_' && c != '-' {
			return ""
		}
	}
	return id
}

func generateRequestID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}
	return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
}
