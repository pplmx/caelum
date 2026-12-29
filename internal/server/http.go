// Package server wires HTTP and gRPC transports, middleware, and generated handlers.
package server

import (
	"log/slog"

	kmiddleware "github.com/go-kratos/kratos/v3/middleware"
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

	tracingEnabled := cfg != nil && cfg.Tracing.Enabled
	metricsEnabled := cfg != nil && cfg.Metrics.Enabled && metricsRegistry != nil
	readTimeout := httpCfg.ReadTimeout
	if httpCfg.Timeout > 0 && (readTimeout <= 0 || httpCfg.Timeout < readTimeout) {
		readTimeout = httpCfg.Timeout
	}

	middlewares := []kmiddleware.Middleware{
		requestLogging(logger),
		recoveryMiddleware(logger),
		validateProto(),
	}
	observation := httpObservationFilter{
		logger:            logger,
		metrics:           metricsRegistry,
		metricsEnabled:    metricsEnabled,
		tracingEnabled:    tracingEnabled,
		readTimeout:       readTimeout,
		serverReadTimeout: httpCfg.ReadTimeout,
	}
	opts := []khttp.ServerOption{
		khttp.Filter(
			securityHeaders,
			requestIDFilter,
			observation.Apply,
			httpRecoveryFilter(logger),
			requestBodyLimit(httpCfg.MaxBodyBytes),
		),
		khttp.Middleware(middlewares...),
		khttp.RequestDecoder(requestDecoder),
		khttp.ResponseEncoder(responseEncoder),
		khttp.ErrorEncoder(errorEncoder),
		khttp.NotFoundHandler(notFoundHandler()),
		khttp.MethodNotAllowedHandler(methodNotAllowedHandler()),
		khttp.Address(httpCfg.Addr),
		khttp.Timeout(httpCfg.Timeout),
		khttp.StrictSlash(false),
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
