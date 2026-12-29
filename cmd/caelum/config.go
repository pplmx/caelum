package main

import (
	"encoding/json"
	"fmt"

	"github.com/pplmx/caelum/internal/config"
	"github.com/spf13/cobra"
)

type configSummary struct {
	Valid          bool   `json:"valid"`
	DBDriver       string `json:"db_driver"`
	DBAutoMigrate  bool   `json:"db_auto_migrate"`
	HTTPAddr       string `json:"http_addr"`
	GRPCAddr       string `json:"grpc_addr"`
	GRPCReflection bool   `json:"grpc_reflection"`
	LogLevel       string `json:"log_level"`
	LogFormat      string `json:"log_format"`
	LogAddSource   bool   `json:"log_add_source"`
	MetricsEnabled bool   `json:"metrics_enabled"`
	TracingEnabled bool   `json:"tracing_enabled"`
}

func newConfigCmd(opts *cliOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect configuration",
	}
	cmd.AddCommand(newConfigValidateCmd(opts))
	return cmd
}

func newConfigValidateCmd(opts *cliOptions) *cobra.Command {
	defaults := config.Default()
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:          "validate",
		Short:        "Validate the effective configuration and exit",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(cmd, opts.configFile)
			if err != nil {
				return err
			}
			summary := configSummary{
				Valid:          true,
				DBDriver:       cfg.DB.Driver,
				DBAutoMigrate:  cfg.DB.AutoMigrate,
				HTTPAddr:       cfg.HTTP.Addr,
				GRPCAddr:       cfg.GRPC.Addr,
				GRPCReflection: cfg.GRPC.Reflection,
				LogLevel:       cfg.Log.Level,
				LogFormat:      cfg.Log.Format,
				LogAddSource:   cfg.Log.AddSource,
				MetricsEnabled: cfg.Metrics.Enabled,
				TracingEnabled: cfg.Tracing.Enabled,
			}
			if jsonOutput {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				return encoder.Encode(summary)
			}
			out := cmd.OutOrStdout()
			writef := func(format string, args ...any) error {
				_, err := fmt.Fprintf(out, format, args...)
				return err
			}
			if err := writef("configuration is valid\n"); err != nil {
				return err
			}
			if err := writef("  db.driver: %s\n", summary.DBDriver); err != nil {
				return err
			}
			if err := writef("  db.auto_migrate: %t\n", summary.DBAutoMigrate); err != nil {
				return err
			}
			if err := writef("  http.addr: %s\n", summary.HTTPAddr); err != nil {
				return err
			}
			if err := writef("  grpc.addr: %s\n", summary.GRPCAddr); err != nil {
				return err
			}
			if err := writef("  grpc.reflection: %t\n", summary.GRPCReflection); err != nil {
				return err
			}
			if err := writef("  log.level: %s\n", summary.LogLevel); err != nil {
				return err
			}
			if err := writef("  log.format: %s\n", summary.LogFormat); err != nil {
				return err
			}
			if err := writef("  log.add_source: %t\n", summary.LogAddSource); err != nil {
				return err
			}
			if err := writef("  metrics.enabled: %t\n", summary.MetricsEnabled); err != nil {
				return err
			}
			return writef("  tracing.enabled: %t\n", summary.TracingEnabled)
		},
	}
	addServerFlags(cmd, defaults)
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "output validation summary as JSON")
	return cmd
}
