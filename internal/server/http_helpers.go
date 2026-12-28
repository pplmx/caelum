package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/pplmx/caelum/internal/health"
)

const readinessPingTimeout = 2 * time.Second

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

type boundedBody struct {
	io.ReadCloser
	state *httpRequestState
}

func (b *boundedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			b.state.bodyExceeded = true
		}
	}
	return n, err
}

func requestBodyLimit(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil {
				next.ServeHTTP(w, r)
				return
			}
			if r.ContentLength > maxBytes {
				errorEncoder(w, r, payloadTooLargeError())
				return
			}

			limited := http.MaxBytesReader(w, r.Body, maxBytes)
			if state := requestStateFromContext(r.Context()); state != nil {
				r.Body = &boundedBody{ReadCloser: limited, state: state}
			} else {
				r.Body = limited
			}
			next.ServeHTTP(w, r)
		})
	}
}

func notFoundHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		errorEncoder(w, r, kerrors.NotFound("NOT_FOUND", "route not found"))
	})
}

func methodNotAllowedHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		errorEncoder(w, r, kerrors.New(
			http.StatusMethodNotAllowed,
			"METHOD_NOT_ALLOWED",
			"method not allowed",
		))
	})
}

func healthHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
}

func readinessHandler(checker health.Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")

		ready := false
		if checker != nil {
			ctx, cancel := context.WithTimeout(r.Context(), readinessPingTimeout)
			err := checker.Check(ctx)
			cancel()
			ready = err == nil
		}
		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	}
}
