package main

import (
	"log/slog"

	"github.com/pplmx/caelum/internal/data"
	"github.com/spf13/cobra"
)

func newMigrateCmd(opts *cliOptions) *cobra.Command {
	return &cobra.Command{
		Use:          "migrate",
		Short:        "Apply database schema migrations and exit",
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
			cfg.DB.AutoMigrate = true
			if _, cleanup, err := data.NewDBConn(cfg, logger); err != nil {
				return err
			} else if cleanup != nil {
				defer cleanup()
			}
			logger.Info("database schema migrated", slog.String("driver", cfg.DB.Driver))
			return nil
		},
	}
}
