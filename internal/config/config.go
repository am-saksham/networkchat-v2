package config

import (
	"os"
	"strconv"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	APIPort     int
	GatewayPort int
	GatewayID   string

	DatabaseURL string
	ValkeyURL   string
	NATSURL     string

	JWTSecret      string
	AdminUsernames []string
}

// Load reads configuration from environment variables with sensible local-dev defaults.
func Load() *Config {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "gw-local"
	}
	var admins []string
	for _, u := range strings.Split(envStr("ADMIN_USERNAMES", "saksham,am_saksham"), ",") {
		if t := strings.TrimSpace(u); t != "" {
			admins = append(admins, t)
		}
	}
	return &Config{
		APIPort:        envInt("API_PORT", 9090),
		GatewayPort:    envInt("GATEWAY_PORT", 8080),
		GatewayID:      envStr("GATEWAY_ID", hostname),
		DatabaseURL:    envStr("DATABASE_URL", "postgres://chat:localdev@localhost:5432/networkchat?sslmode=disable"),
		ValkeyURL:      envStr("VALKEY_URL", "localhost:6379"),
		NATSURL:        envStr("NATS_URL", "nats://localhost:4222"),
		JWTSecret:      envStr("JWT_SECRET", "CHANGE-ME-IN-PRODUCTION"),
		AdminUsernames: admins,
	}
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
