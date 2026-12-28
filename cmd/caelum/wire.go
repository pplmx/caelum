//go:build wireinject

package main

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
	"github.com/pplmx/caelum/internal/app"
	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/data"
	"github.com/pplmx/caelum/internal/metrics"
	"github.com/pplmx/caelum/internal/server"
	"github.com/pplmx/caelum/internal/service"
)

// initApp initializes the Kratos application and its cleanup function.
func initApp(logger *slog.Logger, cfg *config.Config) (*kratos.App, func(), error) {
	panic(wire.Build(
		app.New,
		biz.ProviderSet,
		data.ProviderSet,
		metrics.ProviderSet,
		server.ProviderSet,
		service.ProviderSet,
	))
}
