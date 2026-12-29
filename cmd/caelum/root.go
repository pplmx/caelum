package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/go-kratos/kratos/v3"
	"github.com/pplmx/caelum/internal/app"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/logging"
	"github.com/pplmx/caelum/internal/tracing"
	"github.com/spf13/cobra"
)

type cliOptions struct {
	configFile string
}

var configFlagBindings = map[string]string{
	"log.level":       "log-level",
	"log.format":      "log-format",
	"log.add_source":  "log-add-source",
	"http.addr":       "http-addr",
	"grpc.addr":       "grpc-addr",
	"grpc.reflection": "grpc-reflection",
	"metrics.enabled": "metrics-enabled",
	"tracing.enabled": "tracing-enabled",
}

func runApplication(ctx context.Context, application *kratos.App) error {
	runDone := make(chan struct{})
	defer close(runDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = application.Stop()
		case <-runDone:
		}
	}()
	return application.Run()
}

func newRootCmd() *cobra.Command {
	opts := &cliOptions{}
	defaults := config.Default()
	cmd := &cobra.Command{
		Use:          "caelum",
		Short:        "Caelum blog backend",
		Long:         `Caelum exposes REST and gRPC APIs for posts, categories, tags, and comments.`,
		Version:      app.Version,
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(cmd, opts.configFile)
			if err != nil {
				return err
			}
			logger, err := newLogger(cfg)
			if err != nil {
				return err
			}

			if _, shutdownTracing, err := tracing.New(cmd.Context(), cfg.Tracing, app.Version); err != nil {
				return err
			} else if shutdownTracing != nil {
				logger.Info("tracing enabled",
					slog.String("endpoint", cfg.Tracing.Endpoint),
					slog.Float64("sample_ratio", cfg.Tracing.SampleRatio),
				)
				defer func() {
					shutdownCtx, cancel := context.WithTimeout(
						context.WithoutCancel(cmd.Context()),
						5*time.Second,
					)
					defer cancel()
					if err := shutdownTracing(shutdownCtx); err != nil {
						logger.ErrorContext(shutdownCtx, "failed to shutdown tracing", slog.Any("error", err))
					}
				}()
			}

			application, cleanup, err := initApp(cmd.Context(), logger, cfg)
			if err != nil {
				return err
			}
			defer cleanup()
			if err := cmd.Context().Err(); err != nil {
				return err
			}
			return runApplication(cmd.Context(), application)
		},
	}

	persistentFlags := cmd.PersistentFlags()
	persistentFlags.StringVarP(
		&opts.configFile,
		"config",
		"c",
		"",
		"path to configuration file (default search: ./configs, $HOME/.config/caelum, .)",
	)
	persistentFlags.String("log-level", defaults.Log.Level, "log level: debug, info, warn, or error")
	persistentFlags.String("log-format", defaults.Log.Format, "log format: text or json")
	persistentFlags.Bool("log-add-source", defaults.Log.AddSource, "include source file and line in logs")

	addServerFlags(cmd, defaults)
	cmd.AddCommand(newConfigCmd(opts), newMigrateCmd(opts))
	return cmd
}

func addServerFlags(cmd *cobra.Command, defaults config.Config) {
	flags := cmd.Flags()
	flags.String("http-addr", defaults.HTTP.Addr, "HTTP listen address")
	flags.String("grpc-addr", defaults.GRPC.Addr, "gRPC listen address")
	flags.Bool("grpc-reflection", defaults.GRPC.Reflection, "enable gRPC reflection")
	flags.Bool("metrics-enabled", defaults.Metrics.Enabled, "expose Prometheus metrics at /metrics")
	flags.Bool("tracing-enabled", defaults.Tracing.Enabled, "enable OpenTelemetry tracing")
}

func loadConfig(cmd *cobra.Command, path string) (*config.Config, error) {
	v := config.NewViper()
	for key, flagName := range configFlagBindings {
		flag := cmd.Flag(flagName)
		if flag == nil {
			continue
		}
		if err := v.BindPFlag(key, flag); err != nil {
			return nil, fmt.Errorf("bind --%s: %w", flagName, err)
		}
	}
	return config.LoadWithViper(v, path)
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

// ExecuteContext runs the root command with ctx and exits non-zero on failure.
func ExecuteContext(ctx context.Context) {
	//nolint:contextcheck // Cobra exposes ctx to RunE through cmd.Context(), which contextcheck cannot trace.
	cmd := newRootCmd()
	if err := cmd.ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}
