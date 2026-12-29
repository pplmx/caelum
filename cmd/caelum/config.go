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
			_, err = fmt.Fprintf(
				out,
				"configuration is valid\n"+
					"  db.driver: %s\n"+
					"  db.auto_migrate: %t\n"+
					"  http.addr: %s\n"+
					"  grpc.addr: %s\n"+
					"  grpc.reflection: %t\n"+
					"  log.level: %s\n"+
					"  log.format: %s\n"+
					"  log.add_source: %t\n"+
					"  metrics.enabled: %t\n"+
					"  tracing.enabled: %t\n",
				summary.DBDriver,
				summary.DBAutoMigrate,
				summary.HTTPAddr,
				summary.GRPCAddr,
				summary.GRPCReflection,
				summary.LogLevel,
				summary.LogFormat,
				summary.LogAddSource,
				summary.MetricsEnabled,
				summary.TracingEnabled,
			)
			return err
		},
	}
	addServerFlags(cmd, defaults)
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "output validation summary as JSON")
	return cmd
}
