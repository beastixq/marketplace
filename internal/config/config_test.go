package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/beastixq/marketplace/internal/config"
)

const validYAML = `
server:
  addr: ":8080"
database:
  dsn: "postgres://u:p@host/db"
redis:
  addr: "localhost:6379"
  dial_timeout: "2s"
auth:
  jwt_secret: "yaml-secret"
  jwt_ttl: "24h"
  bcrypt_cost: 10
payment:
  ttl: "15m"
  gateway_url: "http://localhost:9000"
orders:
  expiration_check_interval: "1m"
logging:
  level: "info"
  format: "json"
  file: "logs/test.log"
  console: true
  add_source: false
`

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write tmp config: %v", err)
	}
	return path
}

func TestLoad_Valid(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "")
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("JWT_SECRET")

	cfg, err := config.Load(writeConfig(t, validYAML))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Auth.JWTSecret != "yaml-secret" {
		t.Errorf("jwt_secret: got %q", cfg.Auth.JWTSecret)
	}
	if cfg.Auth.JWTTTL.Std() != 24*time.Hour {
		t.Errorf("jwt_ttl: got %v", cfg.Auth.JWTTTL.Std())
	}
	if cfg.Payment.TTL.Std() != 15*time.Minute {
		t.Errorf("payment.ttl: got %v", cfg.Payment.TTL.Std())
	}
}

func TestLoad_EnvOverridesSecrets(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://from-env")
	t.Setenv("JWT_SECRET", "env-secret")

	cfg, err := config.Load(writeConfig(t, validYAML))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Database.DSN != "postgres://from-env" {
		t.Errorf("DSN env override failed: got %q", cfg.Database.DSN)
	}
	if cfg.Auth.JWTSecret != "env-secret" {
		t.Errorf("JWT secret env override failed: got %q", cfg.Auth.JWTSecret)
	}
}

func TestLoad_EnvOverridesWebAddresses(t *testing.T) {
	const gateway = "http://127.0.0.1:8080/legacy"
	t.Setenv("WEB_BASE_PATH", "/legacy")
	t.Setenv("PAYMENT_GATEWAY_URL", gateway)

	cfg, err := config.Load(writeConfig(t, validYAML))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.WebBasePath != "/legacy" || cfg.Payment.GatewayURL != gateway {
		t.Errorf("web base path = %q, gateway URL = %q", cfg.Server.WebBasePath, cfg.Payment.GatewayURL)
	}
}

func TestLoad_RejectsUnknownField(t *testing.T) {
	body := validYAML + "\nunknown_top_level: 42\n"
	_, err := config.Load(writeConfig(t, body))
	if err == nil {
		t.Fatal("expected error on unknown field, got nil")
	}
	if !strings.Contains(err.Error(), "unknown_top_level") {
		t.Errorf("error should mention unknown field: %v", err)
	}
}

func TestLoad_RejectsBadDuration(t *testing.T) {
	body := strings.Replace(validYAML, `jwt_ttl: "24h"`, `jwt_ttl: "not-a-duration"`, 1)
	_, err := config.Load(writeConfig(t, body))
	if err == nil {
		t.Fatal("expected error on bad duration")
	}
}

func TestLoad_AuthPolicy(t *testing.T) {
	defaults, err := config.Load(writeConfig(t, validYAML))
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Auth.MaxAttempts != 5 || defaults.Auth.LockDuration.Std() != 15*time.Minute || defaults.Auth.CodeTTL.Std() != 5*time.Minute || defaults.Auth.ResendInterval.Std() != time.Minute || defaults.Auth.SMTPTimeout.Std() != 5*time.Second {
		t.Fatal("unexpected default authentication policy")
	}
	custom := strings.Replace(validYAML, "  bcrypt_cost: 10", `  bcrypt_cost: 10
  max_attempts: 7
  lock_duration: "20m"
  code_ttl: "3m"
  resend_interval: "30s"
  smtp_timeout: "8s"`, 1)
	cfg, err := config.Load(writeConfig(t, custom))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.MaxAttempts != 7 || cfg.Auth.LockDuration.Std() != 20*time.Minute || cfg.Auth.CodeTTL.Std() != 3*time.Minute || cfg.Auth.ResendInterval.Std() != 30*time.Second || cfg.Auth.SMTPTimeout.Std() != 8*time.Second {
		t.Fatal("custom authentication policy was not loaded")
	}
}

func TestValidate(t *testing.T) {
	base := func() *config.Config {
		return &config.Config{
			Redis:    config.RedisConfig{Addr: "localhost:6379", DialTimeout: config.Duration(2 * time.Second)},
			Server:   config.ServerConfig{Addr: ":8080"},
			Database: config.DatabaseConfig{DSN: "postgres://x"},
			Auth: config.AuthConfig{
				JWTSecret:      "s",
				JWTTTL:         config.Duration(time.Hour),
				BcryptCost:     10,
				MaxAttempts:    5,
				LockDuration:   config.Duration(15 * time.Minute),
				CodeTTL:        config.Duration(5 * time.Minute),
				ResendInterval: config.Duration(time.Minute),
				SMTPTimeout:    config.Duration(5 * time.Second),
			},
			Payment: config.PaymentConfig{
				TTL:        config.Duration(time.Minute),
				GatewayURL: "http://localhost",
			},
			Orders: config.OrdersConfig{
				ExpirationCheckInterval: config.Duration(time.Second),
			},
			Logging: config.LoggingConfig{
				Level:   "info",
				Format:  "json",
				File:    "logs/x.log",
				Console: true,
			},
		}
	}

	tests := []struct {
		name    string
		mutate  func(*config.Config)
		wantErr string
	}{
		{"valid", func(*config.Config) {}, ""},
		{"empty DSN", func(c *config.Config) { c.Database.DSN = "" }, "database.dsn"},
		{"empty JWT", func(c *config.Config) { c.Auth.JWTSecret = "" }, "auth.jwt_secret"},
		{"zero JWT TTL", func(c *config.Config) { c.Auth.JWTTTL = 0 }, "auth.jwt_ttl"},
		{"bcrypt below min", func(c *config.Config) { c.Auth.BcryptCost = 1 }, "auth.bcrypt_cost"},
		{"bcrypt above max", func(c *config.Config) { c.Auth.BcryptCost = 99 }, "auth.bcrypt_cost"},
		{"zero max attempts", func(c *config.Config) { c.Auth.MaxAttempts = 0 }, "auth.max_attempts"},
		{"invalid lock duration", func(c *config.Config) { c.Auth.LockDuration = 0 }, "auth.lock_duration"},
		{"invalid code duration", func(c *config.Config) { c.Auth.CodeTTL = -1 }, "auth.code_ttl"},
		{"invalid resend interval", func(c *config.Config) { c.Auth.ResendInterval = 0 }, "auth.resend_interval"},
		{"resend exceeds expiration", func(c *config.Config) { c.Auth.ResendInterval = c.Auth.CodeTTL + 1 }, "auth.resend_interval"},
		{"invalid SMTP timeout", func(c *config.Config) { c.Auth.SMTPTimeout = 0 }, "auth.smtp_timeout"},
		{"email required without relay", func(c *config.Config) { c.Auth.EmailRequired = true }, "auth.email_required"},
		{"invalid relay address", func(c *config.Config) { c.Auth.SMTPAddr = "mailpit" }, "auth.smtp_addr"},
		{"missing relay sender", func(c *config.Config) { c.Auth.SMTPAddr = "mailpit:1025" }, "auth.smtp_from"},
		{"valid email configuration", func(c *config.Config) {
			c.Auth.EmailRequired, c.Auth.SMTPAddr, c.Auth.SMTPFrom = true, "mailpit:1025", "marketplace@example.test"
		}, ""},
		{"empty addr", func(c *config.Config) { c.Server.Addr = "" }, "server.addr"},
		{"web prefix with trailing slash", func(c *config.Config) { c.Server.WebBasePath = "/legacy/" }, "server.web_base_path"},
		{"web prefix with hostname", func(c *config.Config) { c.Server.WebBasePath = "//host" }, "server.web_base_path"},
		{"web prefix with cookie separator", func(c *config.Config) { c.Server.WebBasePath = "/legacy;test" }, "server.web_base_path"},
		{"zero payment TTL", func(c *config.Config) { c.Payment.TTL = 0 }, "payment.ttl"},
		{"empty gateway URL", func(c *config.Config) { c.Payment.GatewayURL = "" }, "payment.gateway_url"},
		{"non-absolute gateway URL", func(c *config.Config) { c.Payment.GatewayURL = "/relative" }, "payment.gateway_url"},
		{"zero orders interval", func(c *config.Config) { c.Orders.ExpirationCheckInterval = 0 }, "orders.expiration_check_interval"},
		{"blank Redis", func(c *config.Config) { c.Redis.Addr = "" }, "redis.addr"},
		{"zero Redis timeout", func(c *config.Config) { c.Redis.DialTimeout = 0 }, "redis.dial_timeout"},
		{"bad Redis DB", func(c *config.Config) { c.Redis.DB = -1 }, "redis.db"},
		{"bad log level", func(c *config.Config) { c.Logging.Level = "trace" }, "logging.level"},
		{"bad log format", func(c *config.Config) { c.Logging.Format = "xml" }, "logging.format"},
		{"no log sinks", func(c *config.Config) { c.Logging.File = ""; c.Logging.Console = false }, "logging:"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := base()
			tt.mutate(cfg)
			err := cfg.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := config.Load(filepath.Join(t.TempDir(), "nonexistent.yaml"))
	if err == nil {
		t.Fatal("expected error on missing file")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected os.ErrNotExist, got %v", err)
	}
}

func TestLoad_ReadOnly(t *testing.T) {
	t.Setenv("SERVER_READ_ONLY", "true")
	cfg, err := config.Load(writeConfig(t, validYAML))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Server.ReadOnly {
		t.Fatal("read-only override not applied")
	}
	t.Setenv("SERVER_READ_ONLY", "false")
	cfg, err = config.Load(writeConfig(t, strings.Replace(validYAML, "server:", "server:\n  read_only: true", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.ReadOnly {
		t.Fatal("explicit false did not override YAML")
	}
}

func TestLoad_RejectsInvalidReadOnly(t *testing.T) {
	t.Setenv("SERVER_READ_ONLY", "invalid")
	_, err := config.Load(writeConfig(t, validYAML))
	if err == nil || !strings.Contains(err.Error(), "SERVER_READ_ONLY") {
		t.Fatalf("expected invalid SERVER_READ_ONLY, got %v", err)
	}
}

func TestLoad_MirrorSettings(t *testing.T) {
	t.Setenv("PUBLIC_API_PREFIX", "/mirror")
	t.Setenv("DISABLE_EXPIRATION_WORKER", "true")
	cfg, err := config.Load(writeConfig(t, validYAML))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.PublicAPIPrefix != "/mirror" || !cfg.Orders.DisableExpirationWorker {
		t.Fatalf("mirror configuration not applied: server=%v orders=%v", cfg.Server, cfg.Orders)
	}
	t.Setenv("PUBLIC_API_PREFIX", "/mirror/")
	if _, err = config.Load(writeConfig(t, validYAML)); err == nil {
		t.Fatal("expected invalid prefix")
	}
}
