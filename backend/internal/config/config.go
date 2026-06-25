package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	AppPort             string
	DBHost              string
	DBPort              string
	DBName              string
	DatabaseURL         string
	JWTSecret           string
	SeedUserCount       int
	SeedPostCount       int
	SeedPassword        string
	OTELServiceName     string
	OTELServiceVersion  string
	OTELDeploymentEnv   string
	OTLPEndpoint        string
	OTLPIngestionAPIKey string
	OTELMetricsInterval int
}

func Load() Config {
	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := getEnv("DB_PORT", "5432")
	dbUser := getEnv("DB_USER", "blog_user")
	dbPassword := getEnv("DB_PASSWORD", "blog_pass")
	dbName := getEnv("DB_NAME", "blog_db")
	dbSSLMode := getEnv("DB_SSLMODE", "disable")

	databaseURL := getEnv(
		"DATABASE_URL",
		fmt.Sprintf(
			"postgres://%s:%s@%s:%s/%s?sslmode=%s",
			dbUser,
			dbPassword,
			dbHost,
			dbPort,
			dbName,
			dbSSLMode,
		),
	)

	return Config{
		AppPort:             getEnv("APP_PORT", "8080"),
		DBHost:              dbHost,
		DBPort:              dbPort,
		DBName:              dbName,
		DatabaseURL:         databaseURL,
		JWTSecret:           getEnv("JWT_SECRET", "change-me-in-production"),
		SeedUserCount:       getIntEnv("SEED_USER_COUNT", 3000),
		SeedPostCount:       getIntEnv("SEED_POST_COUNT", 180),
		SeedPassword:        getEnv("SEED_PASSWORD", "password123"),
		OTELServiceName:     getEnv("OTEL_SERVICE_NAME", "blog-api"),
		OTELServiceVersion:  getEnv("OTEL_SERVICE_VERSION", "1.0.0"),
		OTELDeploymentEnv:   getEnv("OTEL_DEPLOYMENT_ENV", "development"),
		OTLPEndpoint:        getEnv("OTLP_ENDPOINT", "http://192.168.101.2:4318"),
		OTLPIngestionAPIKey: getEnv("OTLP_INGESTION_API_KEY", "93a8dc9e-8186-4830-bd19-0746d62b71aa"),
		OTELMetricsInterval: getIntEnv("OTEL_METRICS_INTERVAL", 5000),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	valStr := getEnv(key, "")
	if val, err := strconv.Atoi(valStr); err == nil {
		return val
	}
	return fallback
}
