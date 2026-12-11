package config

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

const (
	envDatabaseURL             = "DATABASE_URL"
	envJWTSecret               = "JWT_SECRET"
	envWebBasePath             = "WEB_BASE_PATH"
	envServerReadOnly          = "SERVER_READ_ONLY"
	envPublicAPIPrefix         = "PUBLIC_API_PREFIX"
	envDisableExpirationWorker = "DISABLE_EXPIRATION_WORKER"
	envPaymentGatewayURL       = "PAYMENT_GATEWAY_URL"
	envEmailRequired           = "AUTH_EMAIL_REQUIRED"
	envSMTPAddr                = "AUTH_SMTP_ADDR"
	envSMTPFrom                = "AUTH_SMTP_FROM"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Redis    RedisConfig    `yaml:"redis"`
	Auth     AuthConfig     `yaml:"auth"`
	Payment  PaymentConfig  `yaml:"payment"`
	Orders   OrdersConfig   `yaml:"orders"`
	Logging  LoggingConfig  `yaml:"logging"`
}

type ServerConfig struct {
	Addr            string `yaml:"addr"`
	InternalURL     string `yaml:"internal_url"`
	WebBasePath     string `yaml:"web_base_path"`
	ReadOnly        bool   `yaml:"read_only"`
	PublicAPIPrefix string `yaml:"public_api_prefix"`
}

type DatabaseConfig struct {
	DSN string `yaml:"dsn"`
}

type RedisConfig struct {
	Addr             string   `yaml:"addr"`
	Password         string   `yaml:"password"`
	DB               int      `yaml:"db"`
	DialTimeout      Duration `yaml:"dial_timeout"`
	OperationTimeout Duration `yaml:"operation_timeout"`
}

type AuthConfig struct {
	JWTSecret      string   `yaml:"jwt_secret"`
	JWTTTL         Duration `yaml:"jwt_ttl"`
	BcryptCost     int      `yaml:"bcrypt_cost"`
	EmailRequired  bool     `yaml:"email_required"`
	MaxAttempts    int      `yaml:"max_attempts"`
	LockDuration   Duration `yaml:"lock_duration"`
	CodeTTL        Duration `yaml:"code_ttl"`
	ResendInterval Duration `yaml:"resend_interval"`
	SMTPAddr       string   `yaml:"smtp_addr"`
	SMTPFrom       string   `yaml:"smtp_from"`
	SMTPTimeout    Duration `yaml:"smtp_timeout"`
}

type PaymentConfig struct {
	TTL        Duration `yaml:"ttl"`
	GatewayURL string   `yaml:"gateway_url"`
}

type OrdersConfig struct {
	ExpirationCheckInterval Duration `yaml:"expiration_check_interval"`
	DisableExpirationWorker bool     `yaml:"disable_expiration_worker"`
}

type LoggingConfig struct {
	Level     string `yaml:"level"`      // debug|info|warn|error
	Format    string `yaml:"format"`     // json|text
	File      string `yaml:"file"`       // path to log file; empty disables file sink
	Console   bool   `yaml:"console"`    // also write to stdout
	AddSource bool   `yaml:"add_source"` // include source file:line
}

// Duration wraps time.Duration with YAML support for human-readable strings ("15m", "24h").
type Duration time.Duration

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	parsed, err := time.ParseDuration(node.Value)
	if err != nil {
		return fmt.Errorf("parse duration %q: %w", node.Value, err)
	}
	*d = Duration(parsed)
	return nil
}

func (d Duration) Std() time.Duration { return time.Duration(d) }

// Load reads YAML and applies deployment overrides from the environment.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	cfg := Config{Auth: AuthConfig{
		MaxAttempts: 5, LockDuration: Duration(15 * time.Minute), CodeTTL: Duration(5 * time.Minute),
		ResendInterval: Duration(time.Minute), SMTPTimeout: Duration(5 * time.Second),
	}}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}

	if v, ok := os.LookupEnv(envDatabaseURL); ok {
		cfg.Database.DSN = v
	}
	if v, ok := os.LookupEnv(envJWTSecret); ok {
		cfg.Auth.JWTSecret = v
	}
	if v, ok := os.LookupEnv(envEmailRequired); ok {
		required, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid %s: %w", envEmailRequired, err)
		}
		cfg.Auth.EmailRequired = required
	}
	if v, ok := os.LookupEnv(envSMTPAddr); ok {
		cfg.Auth.SMTPAddr = v
	}
	if v, ok := os.LookupEnv(envSMTPFrom); ok {
		cfg.Auth.SMTPFrom = v
	}
	if v, ok := os.LookupEnv(envWebBasePath); ok {
		cfg.Server.WebBasePath = v
	}
	if v, ok := os.LookupEnv(envPublicAPIPrefix); ok {
		cfg.Server.PublicAPIPrefix = v
	}
	if v, ok := os.LookupEnv(envDisableExpirationWorker); ok {
		disabled, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid %s: %w", envDisableExpirationWorker, err)
		}
		cfg.Orders.DisableExpirationWorker = disabled
	}
	if v, ok := os.LookupEnv(envServerReadOnly); ok {
		readOnly, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid %s: %w", envServerReadOnly, err)
		}
		cfg.Server.ReadOnly = readOnly
	}
	if v, ok := os.LookupEnv(envPaymentGatewayURL); ok {
		cfg.Payment.GatewayURL = v
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}
	return &cfg, nil
}

func (c *Config) Validate() error {
	if c.Database.DSN == "" {
		return errors.New("database.dsn must be set (use config file or DATABASE_URL env)")
	}
	if c.Auth.JWTSecret == "" {
		return errors.New("auth.jwt_secret must be set (use config file or JWT_SECRET env)")
	}
	if c.Auth.JWTTTL <= 0 {
		return errors.New("auth.jwt_ttl must be positive")
	}
	if c.Auth.BcryptCost < bcrypt.MinCost || c.Auth.BcryptCost > bcrypt.MaxCost {
		return fmt.Errorf("auth.bcrypt_cost must be in [%d, %d], got %d",
			bcrypt.MinCost, bcrypt.MaxCost, c.Auth.BcryptCost)
	}
	if c.Auth.MaxAttempts < 1 || c.Auth.MaxAttempts > 1<<31-1 {
		return errors.New("auth.max_attempts must be a positive PostgreSQL integer")
	}
	for _, field := range []struct {
		name  string
		value Duration
	}{
		{"auth.lock_duration", c.Auth.LockDuration},
		{"auth.code_ttl", c.Auth.CodeTTL},
		{"auth.resend_interval", c.Auth.ResendInterval},
		{"auth.smtp_timeout", c.Auth.SMTPTimeout},
	} {
		if field.value.Std() < time.Microsecond {
			return fmt.Errorf("%s must be at least one microsecond", field.name)
		}
	}
	if c.Auth.ResendInterval > c.Auth.CodeTTL {
		return errors.New("auth.resend_interval must not exceed auth.code_ttl")
	}
	if c.Auth.EmailRequired && c.Auth.SMTPAddr == "" {
		return errors.New("auth.email_required requires auth.smtp_addr")
	}
	if c.Auth.SMTPAddr != "" {
		if _, _, err := net.SplitHostPort(c.Auth.SMTPAddr); err != nil {
			return errors.New("auth.smtp_addr must be host:port")
		}
		from, err := mail.ParseAddress(c.Auth.SMTPFrom)
		if err != nil || from.Address != c.Auth.SMTPFrom {
			return errors.New("auth.smtp_from must be a bare email address")
		}
	}
	if c.Server.InternalURL != "" {
		u, err := url.Parse(c.Server.InternalURL)
		if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" && u.Hostname() != "localhost") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return errors.New("server.internal_url must be a fixed HTTP loopback URL")
		}
	}
	if c.Server.Addr == "" {
		return errors.New("server.addr must be set")
	}
	for _, field := range []struct{ name, value string }{
		{"server.web_base_path", c.Server.WebBasePath},
		{"server.public_api_prefix", c.Server.PublicAPIPrefix},
	} {
		if base := field.value; base != "" {
			u, err := url.ParseRequestURI(base)
			if err != nil || base[0] != '/' || base == "/" || path.Clean(base) != base ||
				u.Path != base || u.EscapedPath() != base || strings.ContainsRune(base, ';') {
				return fmt.Errorf("%s must be empty or a clean absolute path without a trailing slash", field.name)
			}
		}
	}
	if c.Payment.TTL <= 0 {
		return errors.New("payment.ttl must be positive")
	}
	if c.Payment.GatewayURL == "" {
		return errors.New("payment.gateway_url must be set")
	}
	if u, err := url.Parse(c.Payment.GatewayURL); err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("payment.gateway_url must be absolute URL, got %q", c.Payment.GatewayURL)
	}
	if c.Orders.ExpirationCheckInterval <= 0 {
		return errors.New("orders.expiration_check_interval must be positive")
	}
	if c.Redis.Addr == "" {
		return errors.New("redis.addr must be set")
	}
	if c.Redis.DialTimeout <= 0 {
		return errors.New("redis.dial_timeout must be positive")
	}
	if c.Redis.DB < 0 {
		return fmt.Errorf("redis.db must be >= 0, got %d", c.Redis.DB)
	}
	return c.Logging.validate()
}

var (
	validLogLevels  = map[string]struct{}{"debug": {}, "info": {}, "warn": {}, "error": {}}
	validLogFormats = map[string]struct{}{"json": {}, "text": {}}
)

func (l LoggingConfig) validate() error {
	if _, ok := validLogLevels[l.Level]; !ok {
		return fmt.Errorf("logging.level must be one of debug|info|warn|error, got %q", l.Level)
	}
	if _, ok := validLogFormats[l.Format]; !ok {
		return fmt.Errorf("logging.format must be one of json|text, got %q", l.Format)
	}
	if l.File == "" && !l.Console {
		return errors.New("logging: at least one sink must be enabled (file or console)")
	}
	return nil
}

// LoopbackURL is the server-owned address used by the MPA HTTP client.
func (s ServerConfig) LoopbackURL() string {
	if s.InternalURL != "" {
		return s.InternalURL
	}
	_, port, err := net.SplitHostPort(s.Addr)
	if err != nil {
		return "http://127.0.0.1:8080"
	}
	return "http://" + net.JoinHostPort("127.0.0.1", port)
}
