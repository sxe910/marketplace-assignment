// Package config reads the API's settings from environment variables.
//
// In development every setting has a working default (the docker-compose
// database and fixed dev secrets), so `go run ./cmd/api` needs no setup.
// In production (APP_ENV=production) the secrets are required.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"

	DefaultDatabaseURL = "postgres://eneba:eneba@localhost:5432/eneba?sslmode=disable"

	// Dev-only secrets. Never used when APP_ENV=production.
	devJWTSecret     = "dev-jwt-secret-change-me-dev-jwt-secret"
	devWebhookSecret = "dev-webhook-secret"
	devKeyEncKey     = "ZGV2LWtleS1lbmNyeXB0aW9uLWtleS0zMi1ieXRlcyE=" // "dev-key-encryption-key-32-bytes!"
)

type Config struct {
	Env         string
	Port        string
	DatabaseURL string

	JWTSecret        []byte
	WebhookSecret    []byte
	KeyEncryptionKey []byte // 32 bytes, AES-256-GCM

	CORSOrigins []string

	// How often the background job releases expired reservations.
	// 0 disables it (production on Neon: lets the compute scale to zero).
	ReaperInterval time.Duration

	// Where the simulated payment gateway delivers its webhook events (the
	// API's own endpoint), and how long it "processes" a payment first.
	WebhookURL   string
	PaymentDelay time.Duration
}

func (c Config) IsProduction() bool { return c.Env == EnvProduction }

func Load() (Config, error) {
	c := Config{
		Env:         getenv("APP_ENV", EnvDevelopment),
		Port:        getenv("PORT", "8080"),
		DatabaseURL: getenv("DATABASE_URL", DefaultDatabaseURL),
		CORSOrigins: splitList(getenv("CORS_ORIGINS", "http://localhost:5173")),
	}
	if c.Env != EnvDevelopment && c.Env != EnvProduction {
		return c, fmt.Errorf("APP_ENV must be %q or %q, got %q", EnvDevelopment, EnvProduction, c.Env)
	}

	var errs []error

	defaultReaper := "30s"
	if c.IsProduction() {
		defaultReaper = "0"
	}
	ri, err := time.ParseDuration(getenv("REAPER_INTERVAL", defaultReaper))
	if err != nil {
		errs = append(errs, fmt.Errorf("REAPER_INTERVAL: %w", err))
	}
	c.ReaperInterval = ri

	c.WebhookURL = getenv("WEBHOOK_URL", "http://localhost:"+c.Port+"/api/payments/webhook")
	pd, err := time.ParseDuration(getenv("PAYMENT_DELAY", "1500ms"))
	if err != nil {
		errs = append(errs, fmt.Errorf("PAYMENT_DELAY: %w", err))
	}
	c.PaymentDelay = pd

	c.JWTSecret = []byte(c.secret("JWT_SECRET", devJWTSecret, &errs))
	if len(c.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET must be at least 32 bytes"))
	}
	c.WebhookSecret = []byte(c.secret("WEBHOOK_SECRET", devWebhookSecret, &errs))

	key, err := base64.StdEncoding.DecodeString(c.secret("KEY_ENCRYPTION_KEY", devKeyEncKey, &errs))
	if err != nil || len(key) != 32 {
		errs = append(errs, errors.New("KEY_ENCRYPTION_KEY must be 32 bytes, base64-encoded (openssl rand -base64 32)"))
	}
	c.KeyEncryptionKey = key

	return c, errors.Join(errs...)
}

// secret returns the env var, falling back to a dev default outside production.
func (c Config) secret(name, devDefault string, errs *[]error) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	if c.IsProduction() {
		*errs = append(*errs, fmt.Errorf("%s is required in production", name))
		return ""
	}
	return devDefault
}

func getenv(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// IsRemoteNeon reports whether a database URL points at Neon. Tests and the
// seeder refuse such URLs (see docs/architecture.md, "Neon free-tier budget").
func IsRemoteNeon(databaseURL string) bool {
	return strings.Contains(strings.ToLower(databaseURL), "neon.tech")
}
