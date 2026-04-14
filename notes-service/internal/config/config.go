package config

import "os"

type Config struct {
	HTTPAddress string
	DatabaseURL string
}

func Load() Config {
	return Config{
		HTTPAddress: envOrDefault("HTTP_ADDRESS", ":8080"),
		DatabaseURL: envOrDefault("DATABASE_URL", "postgres://notes:notes@localhost:5432/notes?sslmode=disable"),
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}
