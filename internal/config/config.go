package config

import (
	"cmp"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string
	AppURL     string
	Port       string
	// WebDir holds the built website; empty serves the API only.
	WebDir string

	GoogleClientID     string
	GoogleClientSecret string

	VoyageAPIKey string
}

// Returns config reading from environment, optionally seeded from envFile if it exists.
func NewConfig(envFile string) (*Config, error) {
	if _, err := os.Stat(envFile); err == nil {
		if err := godotenv.Load(envFile); err != nil {
			// The parser's error quotes the file's text, secrets included.
			return nil, fmt.Errorf("load %s: invalid format or unreadable file", envFile)
		}
	}
	return &Config{
		DBHost:     os.Getenv("DB_HOST"),
		DBPort:     os.Getenv("DB_PORT"),
		DBUser:     os.Getenv("DB_USER"),
		DBPassword: os.Getenv("DB_PASSWORD"),
		DBName:     os.Getenv("DB_NAME"),
		DBSSLMode:  cmp.Or(os.Getenv("DB_SSLMODE"), "verify-full"),
		AppURL:     strings.TrimRight(os.Getenv("APP_URL"), "/"),
		Port:       cmp.Or(os.Getenv("PORT"), "3000"),
		WebDir:     os.Getenv("WEB_DIR"),

		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),

		VoyageAPIKey: os.Getenv("VOYAGE_API_KEY"),
	}, nil
}
