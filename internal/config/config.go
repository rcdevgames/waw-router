package config

import (
	"os"
	"strings"
)

type Config struct {
	DBPath         string
	DBPassword     string
	ServerPort     string
	JWTSecret      string
	AdminUsername  string
	AdminPassword  string
}

func Load() *Config {
	return &Config{
		DBPath:        getEnv("DB_PATH", "./data/waw-router.db"),  // renamed from 9router-go.db
		DBPassword:    getEnv("DB_PASSWORD", ""),
		ServerPort:    getEnv("SERVER_PORT", "38522"),
		JWTSecret:     getEnv("JWT_SECRET", "default-secret"),
		AdminUsername: getEnv("ADMIN_USERNAME", "admin"),
		AdminPassword: getEnv("ADMIN_PASSWORD", "adminpass123"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return fallback
}
