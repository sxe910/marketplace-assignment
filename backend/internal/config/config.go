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
	"strconv"
	"strings"
	"time"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"

	DefaultDatabaseURL = "postgres://eneba:eneba@localhost:5432/eneba?sslmode=disable"

	// Dev-only secrets. Never used when APP_ENV=production: Load refuses them
	// there even if someone copies them into the environment.
	devJWTSecret     = "dev-jwt-secret-change-me-dev-jwt-secret"
	devWebhookSecret = "dev-webhook-secret-change-me-dev-webhook"
	devKeyEncKey     = "ZGV2LWtleS1lbmNyeXB0aW9uLWtleS0zMi1ieXRlcyE=" // "dev-key-encryption-key-32-bytes!"

	minSecretLen = 32
)

type Config struct {
	Env         string
	Port        string
	DatabaseURL string

	JWTSecret        []byte
	WebhookSecret    []byte
	KeyEncryptionKey []byte // 32 bytes, AES-256-GCM

	CORSOrigins []string

	// Number of reverse proxies in front of the API that append to
	// X-Forwarded-For. 0: the TCP peer is the client (local development).
	// The client IP is the entry this many hops from the right; anything to
	// its left was written by the client and is never trusted.
	TrustedProxyHops int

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

	defaultHops := "0"
	if c.IsProduction() {
		defaultHops = "3" // Render: Cloudflare, Render's load balancer, an internal proxy
	}
	hops, err := strconv.Atoi(getenv("TRUSTED_PROXY_HOPS", defaultHops))
	if err != nil || hops < 0 || hops > 5 {
		errs = append(errs, errors.New("TRUSTED_PROXY_HOPS must be a number from 0 to 5"))
	}
	c.TrustedProxyHops = hops

	c.JWTSecret = []byte(c.secret("JWT_SECRET", devJWTSecret, &errs))
	if len(c.JWTSecret) < minSecretLen {
		errs = append(errs, fmt.Errorf("JWT_SECRET must be at least %d bytes", minSecretLen))
	}
	c.WebhookSecret = []byte(c.secret("WEBHOOK_SECRET", devWebhookSecret, &errs))
	if len(c.WebhookSecret) < minSecretLen {
		errs = append(errs, fmt.Errorf("WEBHOOK_SECRET must be at least %d bytes", minSecretLen))
	}
	if string(c.JWTSecret) == string(c.WebhookSecret) {
		errs = append(errs, errors.New("JWT_SECRET and WEBHOOK_SECRET must be different"))
	}

	key, err := base64.StdEncoding.DecodeString(c.secret("KEY_ENCRYPTION_KEY", devKeyEncKey, &errs))
	if err != nil || len(key) != 32 {
		errs = append(errs, errors.New("KEY_ENCRYPTION_KEY must be 32 bytes, base64-encoded (openssl rand -base64 32)"))
	}
	c.KeyEncryptionKey = key

	return c, errors.Join(errs...)
}

// secret returns the env var, falling back to a dev default outside
// production. In production the dev default itself is refused, so a copied
// .env.example or dev config can't ship the public, in-repo secrets.
func (c Config) secret(name, devDefault string, errs *[]error) string {
	v := os.Getenv(name)
	if !c.IsProduction() {
		if v == "" {
			return devDefault
		}
		return v
	}
	switch v {
	case "":
		*errs = append(*errs, fmt.Errorf("%s is required in production", name))
	case devDefault:
		*errs = append(*errs, fmt.Errorf("%s is the public development value; generate a real one", name))
		return ""
	}
	return v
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
