package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

const (
	defaultPort           = "8080"
	defaultMaxConnections = 10
	defaultQueryTimeout   = 5 * time.Second
	defaultConnectTimeout = 10 * time.Second
)

// Database holds the PostgreSQL connection pool settings.
type Database struct {
	MaxConnections int32
	ConnectTimeout time.Duration
	QueryTimeout   time.Duration
}

type Config struct {
	Port        string
	DatabaseURL string
	Database    Database
}

func AppVersion() string {
	if version := os.Getenv("APP_VERSION"); version != "" {
		return version
	}
	return "dev"
}

func Load() (Config, error) {
	c := Config{
		Port:        os.Getenv("APP_PORT"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Database: Database{
			MaxConnections: defaultMaxConnections,
			ConnectTimeout: defaultConnectTimeout,
			QueryTimeout:   defaultQueryTimeout,
		},
	}
	if c.Port == "" {
		c.Port = defaultPort
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	maxConnections, err := intFromEnv("DB_MAX_CONNECTIONS", int(c.Database.MaxConnections))
	if err != nil {
		return Config{}, err
	}
	if maxConnections < 1 {
		return Config{}, fmt.Errorf("DB_MAX_CONNECTIONS must be positive")
	}
	c.Database.MaxConnections = int32(maxConnections)

	if c.Database.ConnectTimeout, err = durationFromEnv("DB_CONNECT_TIMEOUT", c.Database.ConnectTimeout); err != nil {
		return Config{}, err
	}
	if c.Database.QueryTimeout, err = durationFromEnv("DB_QUERY_TIMEOUT", c.Database.QueryTimeout); err != nil {
		return Config{}, err
	}

	return c, nil
}

func intFromEnv(name string, fallback int) (int, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number: %w", name, err)
	}
	return parsed, nil
}

func durationFromEnv(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration: %w", name, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be positive", name)
	}
	return parsed, nil
}
