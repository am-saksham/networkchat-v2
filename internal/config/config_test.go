package config_test

import (
	"testing"

	"github.com/am-saksham/networkchat-v2/internal/config"
)

func TestLoadDefaults(t *testing.T) {
	cfg := config.Load()
	if cfg.APIPort != 9090 {
		t.Errorf("expected default APIPort 9090, got %d", cfg.APIPort)
	}
	if cfg.GatewayPort != 8080 {
		t.Errorf("expected default GatewayPort 8080, got %d", cfg.GatewayPort)
	}
	if cfg.ValkeyURL != "localhost:6379" {
		t.Errorf("expected default ValkeyURL localhost:6379, got %s", cfg.ValkeyURL)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("API_PORT", "9191")
	t.Setenv("GATEWAY_PORT", "8181")
	t.Setenv("JWT_SECRET", "super-secret")

	cfg := config.Load()
	if cfg.APIPort != 9191 {
		t.Errorf("expected APIPort 9191, got %d", cfg.APIPort)
	}
	if cfg.GatewayPort != 8181 {
		t.Errorf("expected GatewayPort 8181, got %d", cfg.GatewayPort)
	}
	if cfg.JWTSecret != "super-secret" {
		t.Errorf("expected JWTSecret super-secret, got %s", cfg.JWTSecret)
	}
}
