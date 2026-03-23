// Package config loads and provides application configuration.
package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds all application configuration.
type Config struct {
	ServerAddr    string
	WorkerCount   int
	StorageDir    string
	S3Bucket      string
	S3Region      string
	S3Endpoint    string
	InferenceAddr string
	DBPath        string
	ShutdownWait  time.Duration
	MaxJobAge     time.Duration
	RateLimitRPS  int
	LogLevel      string
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
	return &Config{
		ServerAddr:    getEnv("AUDIOVISE_ADDR", ":8080"),
		WorkerCount:   getEnvInt("AUDIOVISE_WORKERS", 2),
		StorageDir:    getEnv("AUDIOVISE_STORAGE_DIR", "/tmp/audiovise"),
		S3Bucket:      getEnv("AUDIOVISE_S3_BUCKET", ""),
		S3Region:      getEnv("AUDIOVISE_S3_REGION", "us-east-1"),
		S3Endpoint:    getEnv("AUDIOVISE_S3_ENDPOINT", ""),
		InferenceAddr: getEnv("AUDIOVISE_INFERENCE_ADDR", ""),
		DBPath:        getEnv("AUDIOVISE_DB_PATH", "/tmp/audiovise/jobs.db"),
		ShutdownWait:  getEnvDuration("AUDIOVISE_SHUTDOWN_WAIT", 30*time.Second),
		MaxJobAge:     getEnvDuration("AUDIOVISE_MAX_JOB_AGE", 24*time.Hour),
		RateLimitRPS:  getEnvInt("AUDIOVISE_RATE_LIMIT_RPS", 100),
		LogLevel:      getEnv("AUDIOVISE_LOG_LEVEL", "info"),
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getEnvDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
