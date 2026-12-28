// Package server wires HTTP and gRPC transports, middleware, and generated handlers.
package server

import (
	"log/slog"

	oteltracing "github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	kmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/health"
	"github.com/pplmx/caelum/internal/metrics"
	"github.com/pplmx/caelum/internal/service"
)

// NewHTTPServer creates a Kratos HTTP server.
func NewHTTPServer(
	cfg *config.Config,
	logger *slog.Logger,
	checker health.Checker,
	metricsRegistry *metrics.Registry,
	categoryService *service.CategoryService,
	commentService *service.CommentService,
	postService *service.PostService,
	tagService *service.TagService,
) *khttp.Server {
	httpCfg := config.HTTPConfig{}
	if cfg != nil {
		httpCfg = cfg.HTTP
	}
	httpCfg = httpCfg.WithDefaults()

	middlewares := []kmiddleware.Middleware{requestID()}
	if cfg != nil && cfg.Tracing.Enabled {
		middlewares = append(middlewares, oteltracing.Server(oteltracing.WithTracerName("caelum")))
	}
	metricsEnabled := cfg != nil && cfg.Metrics.Enabled && metricsRegistry != nil
	if metricsEnabled {
		middlewares = append(middlewares, metricsRegistry.Middleware())
	}
	middlewares = append(middlewares,
		requestLogging(logger),
		recovery.Recovery(recovery.WithLogger(logger)),
		validateProto(),
	)
	opts := []khttp.ServerOption{
		khttp.Filter(securityHeaders, requestBodyLimit(httpCfg.MaxBodyBytes)),
		khttp.Middleware(middlewares...),
		khttp.NotFoundHandler(notFoundHandler()),
		khttp.MethodNotAllowedHandler(methodNotAllowedHandler()),
		khttp.Address(httpCfg.Addr),
		khttp.Timeout(httpCfg.Timeout),
	}

	srv := khttp.NewServer(opts...)
	srv.ReadHeaderTimeout = httpCfg.ReadHeaderTimeout
	srv.ReadTimeout = httpCfg.ReadTimeout
	srv.WriteTimeout = httpCfg.WriteTimeout
	srv.IdleTimeout = httpCfg.IdleTimeout

	srv.HandleFunc("/healthz", healthHandler())
	srv.HandleFunc("/readyz", readinessHandler(checker))
	if metricsEnabled {
		srv.HandleFunc("/metrics", metricsRegistry.Handler().ServeHTTP)
	}

	caelumv1.RegisterCategoryServiceHTTPServer(srv, categoryService)
	caelumv1.RegisterCommentServiceHTTPServer(srv, commentService)
	caelumv1.RegisterPostServiceHTTPServer(srv, postService)
	caelumv1.RegisterTagServiceHTTPServer(srv, tagService)
	return srv
}
