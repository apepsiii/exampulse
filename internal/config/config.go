package config

import (
	"os"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port              string
	DBPath            string
	JWTSecret         string
	CookieSecure      bool
	SeedAdminName     string
	SeedAdminEmail    string
	SeedAdminPassword string
}

// Load returns Config populated from environment variables with safe local defaults.
func Load() Config {
	return Config{
		Port:              getEnv("PORT", "8080"),
		DBPath:            getEnv("DB_PATH", "exampulse.db"),
		JWTSecret:         getEnv("JWT_SECRET", "dev-secret-change-me-in-production"),
		CookieSecure:      strings.EqualFold(getEnv("COOKIE_SECURE", "false"), "true"),
		SeedAdminName:     getEnv("SEED_ADMIN_NAME", "Admin Kurikulum"),
		SeedAdminEmail:    getEnv("SEED_ADMIN_EMAIL", "admin@sekolah.sch.id"),
		SeedAdminPassword: getEnv("SEED_ADMIN_PASSWORD", "admin123"),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
