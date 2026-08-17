package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds every knob the service reads at boot. Everything comes from the
// environment so the same image runs in docker compose and in CI unchanged.
type Config struct {
	AppEnv           string
	HTTPPort         string
	DatabaseURL      string
	JWTSecret        string
	JWTTTL           time.Duration
	HISHospitalABase string
	HISTimeout       time.Duration
	ShutdownTimeout  time.Duration
}

// Load reads configuration from the environment, applying development-friendly
// defaults. It fails fast when a value that has no safe default is missing.
func Load() (Config, error) {
	cfg := Config{
		AppEnv:           getEnv("APP_ENV", "development"),
		HTTPPort:         getEnv("HTTP_PORT", "8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		JWTTTL:           getDuration("JWT_TTL", time.Hour),
		HISHospitalABase: getEnv("HIS_HOSPITAL_A_BASE_URL", "https://hospital-a.api.co.th"),
		HISTimeout:       getDuration("HIS_TIMEOUT", 10*time.Second),
		ShutdownTimeout:  getDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	if len(cfg.JWTSecret) < 16 {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least 16 characters")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	if d, err := time.ParseDuration(raw); err == nil {
		return d
	}
	// Bare numbers are read as seconds, which is what most deployment tooling emits.
	if secs, err := strconv.Atoi(raw); err == nil {
		return time.Duration(secs) * time.Second
	}
	return fallback
}
