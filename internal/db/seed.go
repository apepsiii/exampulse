package db

import (
	"database/sql"
	"fmt"
	"log"

	"exampulse/internal/auth"
	"exampulse/internal/config"
	"exampulse/internal/models"
)

// SeedDefaultAdmin creates an initial admin account if the users table is empty.
func SeedDefaultAdmin(database *sql.DB, cfg config.Config) error {
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return nil
	}

	hash, err := auth.HashPassword(cfg.SeedAdminPassword)
	if err != nil {
		return fmt.Errorf("hash seed admin password: %w", err)
	}

	_, err = database.Exec(
		`INSERT INTO users (name, email, password_hash, role) VALUES (?, ?, ?, ?)`,
		cfg.SeedAdminName,
		cfg.SeedAdminEmail,
		hash,
		models.RoleAdmin,
	)
	if err != nil {
		return fmt.Errorf("insert seed admin: %w", err)
	}

	log.Printf("[SEED] Created default admin user (%s). Please change the default password after first login.", cfg.SeedAdminEmail)
	return nil
}
