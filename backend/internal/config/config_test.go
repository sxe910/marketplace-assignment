package config

import (
	"strings"
	"testing"
)

const (
	goodJWT     = "prod-jwt-secret-0123456789abcdefghijk"
	goodWebhook = "prod-webhook-secret-0123456789abcdefg"
	goodKey     = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=" // 32 bytes
)

func setProd(t *testing.T, jwt, webhook, key string) {
	t.Setenv("APP_ENV", EnvProduction)
	t.Setenv("JWT_SECRET", jwt)
	t.Setenv("WEBHOOK_SECRET", webhook)
	t.Setenv("KEY_ENCRYPTION_KEY", key)
}

func TestProductionAcceptsRealSecrets(t *testing.T) {
	setProd(t, goodJWT, goodWebhook, goodKey)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.TrustedProxyHops != 1 {
		t.Errorf("production TrustedProxyHops = %d, want 1 by default", c.TrustedProxyHops)
	}
}

func TestProductionRefusesWeakOrMissingSecrets(t *testing.T) {
	cases := map[string][3]string{
		"missing JWT secret":         {"", goodWebhook, goodKey},
		"dev JWT secret":             {devJWTSecret, goodWebhook, goodKey},
		"short JWT secret":           {"short", goodWebhook, goodKey},
		"dev webhook secret":         {goodJWT, devWebhookSecret, goodKey},
		"short webhook secret":       {goodJWT, "short", goodKey},
		"dev key encryption key":     {goodJWT, goodWebhook, devKeyEncKey},
		"key encryption key not 32B": {goodJWT, goodWebhook, "c2hvcnQ="},
		"reused secret":              {goodJWT, goodJWT, goodKey},
	}
	for name, s := range cases {
		t.Run(name, func(t *testing.T) {
			setProd(t, s[0], s[1], s[2])
			if _, err := Load(); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestErrorsDontEchoSecretValues(t *testing.T) {
	setProd(t, "short-but-secret-value", goodWebhook, goodKey)
	_, err := Load()
	if err == nil || strings.Contains(err.Error(), "short-but-secret-value") {
		t.Fatalf("error %v must not contain the secret", err)
	}
}

func TestDevelopmentDefaultsWork(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("WEBHOOK_SECRET", "")
	t.Setenv("KEY_ENCRYPTION_KEY", "")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
}
