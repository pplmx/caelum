package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/pplmx/caelum/internal/app"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/logging"
	"github.com/pplmx/caelum/internal/tracing"
	"github.com/spf13/cobra"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:          "caelum",
	Short:        "Caelum blog backend",
	Long:         `Caelum exposes REST and gRPC APIs for posts, categories, tags, and comments.`,
	Version:      app.Version,
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, _ []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return err
		}
		logger, err := newLogger(cfg)
		if err != nil {
			return err
		}

		if _, shutdownTracing, err := tracing.New(context.Background(), cfg.Tracing, app.Version); err != nil {
			return err
		} else if shutdownTracing != nil {
			logger.Info("tracing enabled",
				slog.String("endpoint", cfg.Tracing.Endpoint),
				slog.Float64("sample_ratio", cfg.Tracing.SampleRatio),
			)
			defer func() {
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := shutdownTracing(shutdownCtx); err != nil {
					logger.ErrorContext(shutdownCtx, "failed to shutdown tracing", slog.Any("error", err))
				}
			}()
		}

		application, cleanup, err := initApp(logger, cfg)
		if err != nil {
			return err
		}
		if cleanup != nil {
			defer cleanup()
		}
		return application.Run()
	},
}

func newLogger(cfg *config.Config) (*slog.Logger, error) {
	logger, err := logging.New(cfg.Log, os.Stdout)
	if err != nil {
		return nil, err
	}
	logger = logger.With(
		slog.String("service.name", "caelum"),
		slog.String("service.version", app.Version),
	)
	slog.SetDefault(logger)
	return logger, nil
}

// Execute runs the root command and exits non-zero on failure.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(
		&cfgFile,
		"config",
		"c",
		"",
		"path to configuration file (default search: ./configs, $HOME/.config/caelum, .)",
	)
}
