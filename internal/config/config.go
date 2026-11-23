package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Env         string
	HTTPAddr    string
	DatabaseURL string
	MediaDir    string
	AIBaseURL   string
	AIAPIKey    string
	AIModel     string
	Retention   RetentionConfig
}

// RetentionConfig controls automatic pruning of old content, media and
// operational history so the platform stays light under unattended running.
type RetentionConfig struct {
	MaxArticlesPerSource int
	RunsAge              time.Duration
	AttemptsAge          time.Duration
	Interval             time.Duration
	MediaRoot            string
}

func Load() Config {
	return Config{
		Env:         getenv("APP_ENV", "development"),
		HTTPAddr:    getenv("HTTP_ADDR", "127.0.0.1:8080"),
		DatabaseURL: getenv("DATABASE_URL", "postgres://news:news@127.0.0.1:5432/news_platform?sslmode=disable"),
		MediaDir:    getenv("MEDIA_DIR", "./var/media"),
		AIBaseURL:   os.Getenv("AI_BASE_URL"),
		AIAPIKey:    os.Getenv("AI_API_KEY"),
		AIModel:     os.Getenv("AI_MODEL"),
		Retention: RetentionConfig{
			MaxArticlesPerSource: getenvInt("RETENTION_MAX_ARTICLES_PER_SOURCE", 0),
			RunsAge:              getenvDur("RETENTION_RUNS_AGE", 0),
			AttemptsAge:          getenvDur("RETENTION_ATTEMPTS_AGE", 0),
			Interval:             getenvDur("RETENTION_INTERVAL", time.Hour),
			MediaRoot:            getenv("MEDIA_DIR", "./var/media"),
		},
	}
}

func getenvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return fallback
}

func getenvDur(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			return d
		}
	}
	return fallback
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
