package env

import (
	"log/slog"
	"os"
	"time"
)

func Must(key string) string {
	value := os.Getenv(key)
	if value == "" {
		slog.Error("Environment variable is not set", "key", key)
		os.Exit(1)
	}

	return value
}

func Duration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		slog.Error("Environment variable is not a positive duration", "key", key, "value", value)
		os.Exit(1)
	}
	return duration
}
