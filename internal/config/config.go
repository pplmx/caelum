package config

import (
	"errors"
	"fmt"
	"math"
	"reflect"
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

// WithDefaults returns a copy with unset operational fields replaced by
// defaults. Negative values are preserved so validation can reject them.
// Ambiguous boolean and ratio defaults are provided by Default and Load.
func (c DBConfig) WithDefaults() DBConfig {
	c.Driver = strings.ToLower(strings.TrimSpace(c.Driver))
	if c.Driver == "" {
		c.Driver = "sqlite"
	}
	if c.DSN == "" && c.Driver == "sqlite" {
		c.DSN = "caelum.db"
	}
	if c.MaxOpenConns == 0 {
		c.MaxOpenConns = 25
	}
	if c.MaxIdleConns > 0 && c.MaxOpenConns > 0 && c.MaxIdleConns > c.MaxOpenConns {
		c.MaxIdleConns = c.MaxOpenConns
	}
	if c.ConnMaxLifetime == 0 {
		c.ConnMaxLifetime = 5 * time.Minute
	}
	if c.ConnMaxIdleTime == 0 {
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

// WithDefaults returns a copy with unset fields replaced by defaults.
// Negative values are preserved so validation can reject them.
func (c HTTPConfig) WithDefaults() HTTPConfig {
	c.Addr = strings.TrimSpace(c.Addr)
	if c.Addr == "" {
		c.Addr = ":8080"
	}
	if c.Timeout == 0 {
		c.Timeout = 5 * time.Second
	}
	if c.ReadHeaderTimeout == 0 {
		c.ReadHeaderTimeout = 5 * time.Second
	}
	if c.ReadTimeout == 0 {
		c.ReadTimeout = 15 * time.Second
	}
	if c.WriteTimeout == 0 {
		c.WriteTimeout = 15 * time.Second
	}
	if c.IdleTimeout == 0 {
		c.IdleTimeout = 60 * time.Second
	}
	if c.MaxBodyBytes == 0 {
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

// WithDefaults returns a copy with unset fields replaced by defaults.
// Negative values are preserved so validation can reject them.
func (c GRPCConfig) WithDefaults() GRPCConfig {
	c.Addr = strings.TrimSpace(c.Addr)
	if c.Addr == "" {
		c.Addr = ":9000"
	}
	if c.Timeout == 0 {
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

// WithDefaults returns a copy with unset unambiguous fields replaced by
// defaults. Boolean and sample-ratio defaults are applied by Default and Load
// because zero values may be explicitly configured.
func (c Config) WithDefaults() Config {
	c.DB = c.DB.WithDefaults()
	c.HTTP = c.HTTP.WithDefaults()
	c.GRPC = c.GRPC.WithDefaults()
	c.Log = c.Log.WithDefaults()
	c.Tracing = c.Tracing.WithDefaults()
	return c
}

// Validate normalizes a copy of the configuration and runs the same validation
// used by Load.
func (c Config) Validate() error {
	c.DB.Driver = strings.ToLower(strings.TrimSpace(c.DB.Driver))
	normalize(&c)
	return validate(&c)
}

// Default returns the complete documented default configuration. It is used by
// Load and can seed programmatic configurations without bypassing defaults.
func Default() Config {
	cfg := Config{}.WithDefaults()
	cfg.DB.AutoMigrate = true
	cfg.DB.MaxIdleConns = 5
	cfg.Metrics.Enabled = true
	cfg.Tracing.Insecure = true
	cfg.Tracing.SampleRatio = 1.0
	return cfg
}

// NewViper returns a Viper instance configured with Caelum defaults and
// CAELUM_* environment variables. Callers may bind Cobra flags before passing
// it to LoadWithViper.
func NewViper() *viper.Viper {
	v := viper.New()
	setDefaults(v)

	v.SetEnvPrefix(envPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	v.MustBindEnv("db.dsn")
	return v
}

// Load reads configuration from an explicit file, the default search paths,
// and CAELUM_* environment variables. Missing default files are ignored.
func Load(path string) (*Config, error) {
	return LoadWithViper(NewViper(), path)
}

// LoadWithViper reads configuration using a caller-prepared Viper instance.
// Precedence follows Viper's standard order: explicit flag bindings, environment
// variables, config files, and defaults.
func LoadWithViper(v *viper.Viper, path string) (*Config, error) {
	if v == nil {
		v = NewViper()
	}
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
	if err := v.UnmarshalExact(&cfg, viper.DecodeHook(durationDecodeHook)); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	normalize(&cfg)
	if err := validate(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func durationDecodeHook(_ reflect.Type, to reflect.Type, data any) (any, error) {
	if to != reflect.TypeFor[time.Duration]() {
		return data, nil
	}
	if value, ok := data.(time.Duration); ok {
		return value, nil
	}
	raw, ok := data.(string)
	if !ok {
		return nil, fmt.Errorf(
			"invalid duration %v (%T): use a string with units such as 5s",
			data,
			data,
		)
	}
	duration, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid duration %q: must include a unit such as 5s", raw)
	}
	return duration, nil
}

func setDefaults(v *viper.Viper) {
	d := Default()
	v.SetDefault("db.driver", d.DB.Driver)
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
	if strings.TrimSpace(cfg.DB.DSN) == "" {
		return fmt.Errorf("db.dsn is required for driver %s", cfg.DB.Driver)
	}
	if cfg.DB.MaxOpenConns <= 0 {
		return fmt.Errorf("db.max_open_conns must be positive, got %d", cfg.DB.MaxOpenConns)
	}
	if cfg.DB.MaxIdleConns < 0 {
		return fmt.Errorf("db.max_idle_conns must not be negative, got %d", cfg.DB.MaxIdleConns)
	}
	if cfg.DB.MaxIdleConns > cfg.DB.MaxOpenConns {
		return fmt.Errorf(
			"db.max_idle_conns (%d) must not exceed db.max_open_conns (%d)",
			cfg.DB.MaxIdleConns,
			cfg.DB.MaxOpenConns,
		)
	}
	if cfg.DB.ConnMaxLifetime <= 0 {
		return fmt.Errorf("db.conn_max_lifetime must be positive, got %s", cfg.DB.ConnMaxLifetime)
	}
	if cfg.DB.ConnMaxIdleTime <= 0 {
		return fmt.Errorf("db.conn_max_idle_time must be positive, got %s", cfg.DB.ConnMaxIdleTime)
	}

	if err := validateHTTPServerConfig(cfg.HTTP); err != nil {
		return err
	}
	if err := validateGRPCServerConfig(cfg.GRPC); err != nil {
		return err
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

func validateHTTPServerConfig(cfg HTTPConfig) error {
	durations := []struct {
		name  string
		value time.Duration
	}{
		{name: "http.timeout", value: cfg.Timeout},
		{name: "http.read_header_timeout", value: cfg.ReadHeaderTimeout},
		{name: "http.read_timeout", value: cfg.ReadTimeout},
		{name: "http.write_timeout", value: cfg.WriteTimeout},
		{name: "http.idle_timeout", value: cfg.IdleTimeout},
	}
	for _, item := range durations {
		if item.value <= 0 {
			return fmt.Errorf("%s must be positive, got %s", item.name, item.value)
		}
	}
	if cfg.MaxBodyBytes <= 0 {
		return fmt.Errorf("http.max_body_bytes must be positive, got %d", cfg.MaxBodyBytes)
	}
	if cfg.Addr == "" {
		return errors.New("http.addr is required")
	}
	return nil
}

func validateGRPCServerConfig(cfg GRPCConfig) error {
	if cfg.Timeout <= 0 {
		return fmt.Errorf("grpc.timeout must be positive, got %s", cfg.Timeout)
	}
	if cfg.Addr == "" {
		return errors.New("grpc.addr is required")
	}
	return nil
}
