package server

import (
	"log/slog"

	oteltracing "github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	kmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/metrics"
	"github.com/pplmx/caelum/internal/service"
)

// NewGRPCServer creates a Kratos gRPC server.
func NewGRPCServer(
	cfg *config.Config,
	logger *slog.Logger,
	metricsRegistry *metrics.Registry,
	categoryService *service.CategoryService,
	commentService *service.CommentService,
	postService *service.PostService,
	tagService *service.TagService,
) *kgrpc.Server {
	grpcCfg := config.GRPCConfig{}
	if cfg != nil {
		grpcCfg = cfg.GRPC
	}
	grpcCfg = grpcCfg.WithDefaults()

	middlewares := []kmiddleware.Middleware{requestID()}
	if cfg != nil && cfg.Tracing.Enabled {
		middlewares = append(middlewares, oteltracing.Server(oteltracing.WithTracerName("caelum")))
	}
	if cfg != nil && cfg.Metrics.Enabled && metricsRegistry != nil {
		middlewares = append(middlewares, metricsRegistry.Middleware())
	}
	middlewares = append(middlewares,
		requestLogging(logger),
		recovery.Recovery(recovery.WithLogger(logger)),
		validateProto(),
	)
	opts := []kgrpc.ServerOption{
		kgrpc.Middleware(middlewares...),
		kgrpc.Address(grpcCfg.Addr),
		kgrpc.Timeout(grpcCfg.Timeout),
	}
	if !grpcCfg.Reflection {
		opts = append(opts, kgrpc.DisableReflection())
	}

	srv := kgrpc.NewServer(opts...)

	caelumv1.RegisterCategoryServiceServer(srv, categoryService)
	caelumv1.RegisterCommentServiceServer(srv, commentService)
	caelumv1.RegisterPostServiceServer(srv, postService)
	caelumv1.RegisterTagServiceServer(srv, tagService)
	return srv
}
