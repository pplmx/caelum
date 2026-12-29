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
			fmt.Fprintln(out, "configuration is valid")
			fmt.Fprintf(out, "  db.driver: %s\n", summary.DBDriver)
			fmt.Fprintf(out, "  db.auto_migrate: %t\n", summary.DBAutoMigrate)
			fmt.Fprintf(out, "  http.addr: %s\n", summary.HTTPAddr)
			fmt.Fprintf(out, "  grpc.addr: %s\n", summary.GRPCAddr)
			fmt.Fprintf(out, "  grpc.reflection: %t\n", summary.GRPCReflection)
			fmt.Fprintf(out, "  log.level: %s\n", summary.LogLevel)
			fmt.Fprintf(out, "  log.format: %s\n", summary.LogFormat)
			fmt.Fprintf(out, "  log.add_source: %t\n", summary.LogAddSource)
			fmt.Fprintf(out, "  metrics.enabled: %t\n", summary.MetricsEnabled)
			fmt.Fprintf(out, "  tracing.enabled: %t\n", summary.TracingEnabled)
			return nil
		},
	}
	addServerFlags(cmd, defaults)
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "output validation summary as JSON")
	return cmd
}
