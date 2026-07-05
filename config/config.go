package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// ServerConfig holds the connection details for one Subsonic server.
type ServerConfig struct {
	URL      string
	User     string
	Password string
}

// Config holds the full application configuration.
type Config struct {
	Source       ServerConfig
	Target       ServerConfig
	MigrationDir string
}

// Load reads the .env file (if present) and returns a validated Config.
func Load() (*Config, error) {
	// .env is optional – environment variables already set take precedence.
	_ = godotenv.Load()

	cfg := &Config{
		Source: ServerConfig{
			URL:      os.Getenv("SOURCE_URL"),
			User:     os.Getenv("SOURCE_USER"),
			Password: os.Getenv("SOURCE_PASS"),
		},
		Target: ServerConfig{
			URL:      os.Getenv("TARGET_URL"),
			User:     os.Getenv("TARGET_USER"),
			Password: os.Getenv("TARGET_PASS"),
		},
		MigrationDir: os.Getenv("MIGRATION_DIR"),
	}

	if cfg.MigrationDir == "" {
		cfg.MigrationDir = "./migrations"
	}

	return cfg, cfg.validate()
}

func (c *Config) validate() error {
	required := map[string]string{
		"SOURCE_URL":  c.Source.URL,
		"SOURCE_USER": c.Source.User,
		"SOURCE_PASS": c.Source.Password,
		"TARGET_URL":  c.Target.URL,
		"TARGET_USER": c.Target.User,
		"TARGET_PASS": c.Target.Password,
	}
	for k, v := range required {
		if v == "" {
			return fmt.Errorf("missing required environment variable: %s", k)
		}
	}
	return nil
}
