package config

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/spf13/viper"
)

const envPrefix = "CAELUM"

// Config holds all runtime configuration.
type Config struct {
	DB      DBConfig      `mapstructure:"db"`
	HTTP    HTTPConfig    `mapstructure:"http"`
	GRPC    GRPCConfig    `mapstructure:"grpc"`
	Log     LogConfig     `mapstructure:"log"`
	Metrics MetricsConfig `mapstructure:"metrics"`
	Tracing TracingConfig `mapstructure:"tracing"`
}

// MetricsConfig configures Prometheus metrics exposure.
type MetricsConfig struct {
	Enabled bool `mapstructure:"enabled"`
}

// DBConfig configures the database connection and schema management.
type DBConfig struct {
	Driver          string        `mapstructure:"driver"`
	DSN             string        `mapstructure:"dsn"`
	AutoMigrate     bool          `mapstructure:"auto_migrate"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn_max_idle_time"`
}

// WithDefaults returns a copy with zero-valued operational fields replaced by defaults.
func (c DBConfig) WithDefaults() DBConfig {
	if c.Driver == "" {
		c.Driver = "sqlite"
	}
	if c.DSN == "" {
		c.DSN = "caelum.db"
	}
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = 25
	}
	if c.MaxIdleConns < 0 {
		c.MaxIdleConns = 0
	}
	if c.ConnMaxLifetime <= 0 {
		c.ConnMaxLifetime = 5 * time.Minute
	}
	if c.ConnMaxIdleTime <= 0 {
		c.ConnMaxIdleTime = time.Minute
	}
	return c
}

// HTTPConfig configures the HTTP server and request limits.
type HTTPConfig struct {
	Addr              string        `mapstructure:"addr"`
	Timeout           time.Duration `mapstructure:"timeout"`
	ReadHeaderTimeout time.Duration `mapstructure:"read_header_timeout"`
	ReadTimeout       time.Duration `mapstructure:"read_timeout"`
	WriteTimeout      time.Duration `mapstructure:"write_timeout"`
	IdleTimeout       time.Duration `mapstructure:"idle_timeout"`
	MaxBodyBytes      int64         `mapstructure:"max_body_bytes"`
}

// WithDefaults returns a copy with zero-valued fields replaced by defaults.
func (c HTTPConfig) WithDefaults() HTTPConfig {
	if c.Addr == "" {
		c.Addr = ":8080"
	}
	if c.Timeout <= 0 {
		c.Timeout = 5 * time.Second
	}
	if c.ReadHeaderTimeout <= 0 {
		c.ReadHeaderTimeout = 5 * time.Second
	}
	if c.ReadTimeout <= 0 {
		c.ReadTimeout = 15 * time.Second
	}
	if c.WriteTimeout <= 0 {
		c.WriteTimeout = 15 * time.Second
	}
	if c.IdleTimeout <= 0 {
		c.IdleTimeout = 60 * time.Second
	}
	if c.MaxBodyBytes <= 0 {
		c.MaxBodyBytes = 1 << 20
	}
	return c
}

// GRPCConfig configures the gRPC server.
type GRPCConfig struct {
	Addr       string        `mapstructure:"addr"`
	Timeout    time.Duration `mapstructure:"timeout"`
	Reflection bool          `mapstructure:"reflection"`
}

// WithDefaults returns a copy with zero-valued fields replaced by defaults.
func (c GRPCConfig) WithDefaults() GRPCConfig {
	if c.Addr == "" {
		c.Addr = ":9000"
	}
	if c.Timeout <= 0 {
		c.Timeout = 5 * time.Second
	}
	return c
}

// LogConfig configures structured application logging.
type LogConfig struct {
	Level     string `mapstructure:"level"`
	Format    string `mapstructure:"format"`
	AddSource bool   `mapstructure:"add_source"`
}

// WithDefaults returns a copy with zero-valued fields replaced by defaults.
func (c LogConfig) WithDefaults() LogConfig {
	c.Level = strings.ToLower(strings.TrimSpace(c.Level))
	if c.Level == "" {
		c.Level = "info"
	}
	c.Format = strings.ToLower(strings.TrimSpace(c.Format))
	if c.Format == "" {
		c.Format = "text"
	}
	return c
}

// TracingConfig configures optional OpenTelemetry tracing export.
type TracingConfig struct {
	Enabled     bool    `mapstructure:"enabled"`
	ServiceName string  `mapstructure:"service_name"`
	Endpoint    string  `mapstructure:"endpoint"`
	Insecure    bool    `mapstructure:"insecure"`
	SampleRatio float64 `mapstructure:"sample_ratio"`
}

// WithDefaults returns a copy with zero-valued string fields replaced by defaults.
func (c TracingConfig) WithDefaults() TracingConfig {
	c.ServiceName = strings.TrimSpace(c.ServiceName)
	if c.ServiceName == "" {
		c.ServiceName = "caelum"
	}
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	if c.Endpoint == "" {
		c.Endpoint = "localhost:4317"
	}
	return c
}

// WithDefaults returns a copy with zero-valued fields replaced by defaults.
func (c Config) WithDefaults() Config {
	c.DB = c.DB.WithDefaults()
	c.HTTP = c.HTTP.WithDefaults()
	c.GRPC = c.GRPC.WithDefaults()
	c.Log = c.Log.WithDefaults()
	c.Tracing = c.Tracing.WithDefaults()
	return c
}

func defaultConfig() Config {
	cfg := Config{}.WithDefaults()
	cfg.DB.AutoMigrate = true
	cfg.DB.MaxIdleConns = 5
	cfg.Metrics.Enabled = true
	cfg.Tracing.Insecure = true
	cfg.Tracing.SampleRatio = 1.0
	return cfg
}

// Load reads configuration from an explicit file, the default search paths,
// and CAELUM_* environment variables. Missing default files are ignored.
func Load(path string) (*Config, error) {
	v := viper.New()
	setDefaults(v)

	v.SetEnvPrefix(envPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if path != "" {
		v.SetConfigFile(path)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath("./configs")
		v.AddConfigPath("$HOME/.config/caelum")
		v.AddConfigPath(".")
	}

	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if path != "" || !errors.As(err, &notFound) {
			return nil, fmt.Errorf("read config: %w", err)
		}
	}

	var cfg Config
	if err := v.UnmarshalExact(&cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	normalize(&cfg)
	if err := validate(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	d := defaultConfig()
	v.SetDefault("db.driver", d.DB.Driver)
	v.SetDefault("db.dsn", d.DB.DSN)
	v.SetDefault("db.auto_migrate", d.DB.AutoMigrate)
	v.SetDefault("db.max_open_conns", d.DB.MaxOpenConns)
	v.SetDefault("db.max_idle_conns", d.DB.MaxIdleConns)
	v.SetDefault("db.conn_max_lifetime", d.DB.ConnMaxLifetime)
	v.SetDefault("db.conn_max_idle_time", d.DB.ConnMaxIdleTime)

	v.SetDefault("http.addr", d.HTTP.Addr)
	v.SetDefault("http.timeout", d.HTTP.Timeout)
	v.SetDefault("http.read_header_timeout", d.HTTP.ReadHeaderTimeout)
	v.SetDefault("http.read_timeout", d.HTTP.ReadTimeout)
	v.SetDefault("http.write_timeout", d.HTTP.WriteTimeout)
	v.SetDefault("http.idle_timeout", d.HTTP.IdleTimeout)
	v.SetDefault("http.max_body_bytes", d.HTTP.MaxBodyBytes)

	v.SetDefault("grpc.addr", d.GRPC.Addr)
	v.SetDefault("grpc.timeout", d.GRPC.Timeout)
	v.SetDefault("grpc.reflection", d.GRPC.Reflection)

	v.SetDefault("log.level", d.Log.Level)
	v.SetDefault("log.format", d.Log.Format)
	v.SetDefault("log.add_source", d.Log.AddSource)

	v.SetDefault("metrics.enabled", d.Metrics.Enabled)

	v.SetDefault("tracing.enabled", d.Tracing.Enabled)
	v.SetDefault("tracing.service_name", d.Tracing.ServiceName)
	v.SetDefault("tracing.endpoint", d.Tracing.Endpoint)
	v.SetDefault("tracing.insecure", d.Tracing.Insecure)
	v.SetDefault("tracing.sample_ratio", d.Tracing.SampleRatio)
}

func normalize(cfg *Config) {
	cfg.DB.Driver = strings.ToLower(strings.TrimSpace(cfg.DB.Driver))
	*cfg = cfg.WithDefaults()
}

func validate(cfg *Config) error {
	switch cfg.DB.Driver {
	case "sqlite", "postgres":
	default:
		return fmt.Errorf("invalid db.driver %q: must be sqlite or postgres", cfg.DB.Driver)
	}
	if cfg.DB.MaxIdleConns > cfg.DB.MaxOpenConns {
		return fmt.Errorf(
			"db.max_idle_conns (%d) must not exceed db.max_open_conns (%d)",
			cfg.DB.MaxIdleConns,
			cfg.DB.MaxOpenConns,
		)
	}

	switch cfg.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("invalid log.level %q: must be debug, info, warn, or error", cfg.Log.Level)
	}
	switch cfg.Log.Format {
	case "text", "json":
	default:
		return fmt.Errorf("invalid log.format %q: must be text or json", cfg.Log.Format)
	}

	if math.IsNaN(cfg.Tracing.SampleRatio) || cfg.Tracing.SampleRatio < 0 || cfg.Tracing.SampleRatio > 1 {
		return fmt.Errorf(
			"invalid tracing.sample_ratio %v: must be between 0 and 1",
			cfg.Tracing.SampleRatio,
		)
	}
	return nil
}
