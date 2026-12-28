package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/pplmx/caelum/internal/health"
)

const (
	maxRequestBodyErrMsg = "request body too large"
	readinessPingTimeout = 2 * time.Second
)

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func requestBodyLimit(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil {
				next.ServeHTTP(w, r)
				return
			}
			if r.ContentLength > maxBytes {
				khttp.DefaultErrorEncoder(
					w,
					r,
					kerrors.New(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", maxRequestBodyErrMsg),
				)
				return
			}

			original := r.Body
			data, err := io.ReadAll(http.MaxBytesReader(w, original, maxBytes))
			_ = original.Close()
			if err != nil {
				if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
					khttp.DefaultErrorEncoder(
						w,
						r,
						kerrors.New(
							http.StatusRequestEntityTooLarge,
							"PAYLOAD_TOO_LARGE",
							maxRequestBodyErrMsg,
						),
					)
					return
				}
				khttp.DefaultErrorEncoder(
					w,
					r,
					kerrors.BadRequest("BAD_REQUEST", "failed to read request body"),
				)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
			next.ServeHTTP(w, r)
		})
	}
}

func notFoundHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		khttp.DefaultErrorEncoder(w, r, kerrors.NotFound("NOT_FOUND", "route not found"))
	})
}

func methodNotAllowedHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		khttp.DefaultErrorEncoder(
			w,
			r,
			kerrors.New(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed"),
		)
	})
}

func healthHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
}

func readinessHandler(checker health.Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")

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
