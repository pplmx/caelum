package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"text/tabwriter"
	"time"

	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/data"
	"github.com/spf13/cobra"
)

type migrationStatusRow struct {
	Version   int64  `json:"version"`
	Name      string `json:"name"`
	State     string `json:"state"`
	AppliedAt string `json:"applied_at,omitempty"`
}

type migrationReport struct {
	Driver         string               `json:"driver"`
	CurrentVersion int64                `json:"current_version"`
	TargetVersion  int64                `json:"target_version"`
	Applied        int                  `json:"applied"`
	Pending        int                  `json:"pending"`
	Migrations     []migrationStatusRow `json:"migrations"`
}

func newMigrateCmd(opts *cliOptions) *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:          "migrate",
		Short:        "Apply database schema migrations and exit",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(cmd, opts.configFile)
			if err != nil {
				return err
			}
			if dryRun {
				return showMigrationStatus(cmd, cfg, false, false, true)
			}
			logger, err := newLogger(cfg)
			if err != nil {
				return err
			}
			cfg.DB.AutoMigrate = true
			_, cleanup, err := data.NewDBConnContext(cmd.Context(), cfg, logger)
			if err != nil {
				return err
			}
			defer cleanup()
			logger.Info("database schema migrated", slog.String("driver", cfg.DB.Driver))
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show pending migrations without applying them")
	cmd.AddCommand(newMigrateStatusCmd(opts))
	return cmd
}

func newMigrateStatusCmd(opts *cliOptions) *cobra.Command {
	var (
		jsonOutput bool
		check      bool
	)
	cmd := &cobra.Command{
		Use:          "status",
		Short:        "Show applied and pending migrations",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(cmd, opts.configFile)
			if err != nil {
				return err
			}
			return showMigrationStatus(cmd, cfg, jsonOutput, check, false)
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "output migration status as JSON")
	cmd.Flags().BoolVar(&check, "check", false, "exit non-zero when pending migrations exist")
	return cmd
}

func showMigrationStatus(
	cmd *cobra.Command,
	cfg *config.Config,
	jsonOutput, check, dryRun bool,
) error {
	cfgCopy := *cfg
	cfgCopy.DB.AutoMigrate = false
	db, cleanup, err := data.NewDBConnContext(
		cmd.Context(),
		&cfgCopy,
		slog.New(slog.DiscardHandler),
	)
	if err != nil {
		return err
	}
	defer cleanup()

	statuses, err := data.MigrationStatuses(cmd.Context(), db, cfg.DB.Driver)
	if err != nil {
		return err
	}
	report := migrationReport{
		Driver:     cfg.DB.Driver,
		Migrations: make([]migrationStatusRow, 0, len(statuses)),
	}
	for _, status := range statuses {
		row := migrationStatusRow{
			Version: status.Version,
			Name:    status.Name,
			State:   status.State,
		}
		if status.Version > report.TargetVersion {
			report.TargetVersion = status.Version
		}
		if status.State == "applied" {
			report.Applied++
			if status.Version > report.CurrentVersion {
				report.CurrentVersion = status.Version
			}
			if !status.AppliedAt.IsZero() {
				row.AppliedAt = status.AppliedAt.UTC().Format(time.RFC3339)
			}
		} else {
			report.Pending++
		}
		report.Migrations = append(report.Migrations, row)
	}

	if jsonOutput {
		encoder := json.NewEncoder(cmd.OutOrStdout())
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return err
		}
	} else {
		out := cmd.OutOrStdout()
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		if _, err := fmt.Fprintln(tw, "STATE\tVERSION\tMIGRATION\tAPPLIED AT"); err != nil {
			return err
		}
		for _, row := range report.Migrations {
			if _, err := fmt.Fprintf(
				tw,
				"%s\t%d\t%s\t%s\n",
				row.State,
				row.Version,
				row.Name,
				row.AppliedAt,
			); err != nil {
				return err
			}
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(
			out,
			"\ndriver: %s\ncurrent_version: %d\ntarget_version: %d\napplied: %d\npending: %d\n",
			report.Driver,
			report.CurrentVersion,
			report.TargetVersion,
			report.Applied,
			report.Pending,
		); err != nil {
			return err
		}
		if dryRun {
			if report.Pending > 0 {
				if _, err := fmt.Fprintf(
					out,
					"dry_run: %d pending migration(s) would be applied\n",
					report.Pending,
				); err != nil {
					return err
				}
			} else if _, err := fmt.Fprintln(out, "dry_run: no pending migrations"); err != nil {
				return err
			}
		}
	}

	if check && report.Pending > 0 {
		return fmt.Errorf("%d pending migration(s)", report.Pending)
	}
	return nil
}
