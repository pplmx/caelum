package server

import (
	"context"
	"log/slog"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	kmiddleware "github.com/go-kratos/kratos/v3/middleware"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/health"
	"github.com/pplmx/caelum/internal/metrics"
	"github.com/pplmx/caelum/internal/service"
	"google.golang.org/grpc/health/grpc_health_v1"
)

// NewGRPCServer creates a Kratos gRPC server.
func NewGRPCServer(
	cfg *config.Config,
	logger *slog.Logger,
	checker health.Checker,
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
		middlewares = append(middlewares, grpcTracing())
	}
	if cfg != nil && cfg.Metrics.Enabled && metricsRegistry != nil {
		middlewares = append(middlewares, metricsRegistry.Middleware())
	}
	middlewares = append(middlewares,
		requestLogging(logger),
		recoveryMiddleware(logger),
		validateProto(),
	)
	opts := []kgrpc.ServerOption{
		kgrpc.Middleware(middlewares...),
		kgrpc.Address(grpcCfg.Addr),
		kgrpc.Timeout(grpcCfg.Timeout),
		kgrpc.CustomHealth(),
	}
	if !grpcCfg.Reflection {
		opts = append(opts, kgrpc.DisableReflection())
	}

	srv := kgrpc.NewServer(opts...)
	grpc_health_v1.RegisterHealthServer(srv.Server, newGRPCHealthServer(checker))
	srv.Use("/grpc.channelz.v1.Channelz/*", blockAdminServices())

	caelumv1.RegisterCategoryServiceServer(srv, categoryService)
	caelumv1.RegisterCommentServiceServer(srv, commentService)
	caelumv1.RegisterPostServiceServer(srv, postService)
	caelumv1.RegisterTagServiceServer(srv, tagService)
	return srv
}

func blockAdminServices() kmiddleware.Middleware {
	return func(_ kmiddleware.Handler) kmiddleware.Handler {
		return func(_ context.Context, _ any) (any, error) {
			return nil, kerrors.Forbidden("FORBIDDEN", "grpc admin services are disabled")
		}
	}
}
