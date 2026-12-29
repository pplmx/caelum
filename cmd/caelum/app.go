package main

import (
	"context"
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/pplmx/caelum/internal/app"
	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/data"
	"github.com/pplmx/caelum/internal/metrics"
	"github.com/pplmx/caelum/internal/server"
	"github.com/pplmx/caelum/internal/service"
	"gorm.io/gorm"
)

// initApp constructs the dependency graph explicitly and returns the Kratos
// application together with the database cleanup callback.
func initApp(
	ctx context.Context,
	logger *slog.Logger,
	cfg *config.Config,
) (*kratos.App, func(), error) {
	db, cleanup, err := data.NewDBConnContext(ctx, cfg, logger)
	if err != nil {
		return nil, nil, err
	}
	//nolint:contextcheck // Kratos generated HTTP handlers propagate request contexts; linter cannot trace generated code.
	return buildApp(ctx, db, logger, cfg), cleanup, nil
}

func buildApp(ctx context.Context, db *gorm.DB, logger *slog.Logger, cfg *config.Config) *kratos.App {
	checker := data.NewDBChecker(db)
	registry := metrics.New()

	categoryRepo := data.NewCategoryRepository(db)
	tagRepo := data.NewTagRepository(db)
	postRepo := data.NewPostRepository(db)
	commentRepo := data.NewCommentRepository(db)

	categoryUseCase := biz.NewCategoryUseCase(categoryRepo)
	tagUseCase := biz.NewTagUseCase(tagRepo)
	postUseCase := biz.NewPostUseCase(postRepo, categoryRepo, tagRepo)
	commentUseCase := biz.NewCommentUseCase(commentRepo, postRepo)

	categoryService := service.NewCategoryService(categoryUseCase)
	tagService := service.NewTagService(tagUseCase)
	postService := service.NewPostService(postUseCase)
	commentService := service.NewCommentService(commentUseCase)

	//nolint:contextcheck // Generated HTTP handlers propagate request contexts; linter cannot trace generated code.
	httpServer := server.NewHTTPServer(
		cfg,
		logger,
		checker,
		registry,
		categoryService,
		commentService,
		postService,
		tagService,
	)
	grpcServer := server.NewGRPCServer(
		cfg,
		logger,
		checker,
		registry,
		categoryService,
		commentService,
		postService,
		tagService,
	)
	return app.New(ctx, logger, httpServer, grpcServer)
}
