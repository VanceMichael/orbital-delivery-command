package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address string
	DatabasePath string
	SessionTTL time.Duration
	WorkerPoll time.Duration
	WorkerLease time.Duration
	WorkerConcurrency int
	ShutdownTimeout time.Duration
	BootstrapUsername string
	BootstrapPassword string
}

func Load() (Config, error) {
	value := Config{
		Address: env("ORBITAL_ADDRESS", ":8080"),
		DatabasePath: env("ORBITAL_DATABASE_PATH", "./data/orbital.db"),
		BootstrapUsername: env("ORBITAL_BOOTSTRAP_USERNAME", "operator"),
		BootstrapPassword: env("ORBITAL_BOOTSTRAP_PASSWORD", "change-this-before-production"),
	}
	var err error
	if value.SessionTTL, err = duration("ORBITAL_SESSION_TTL", 8*time.Hour); err != nil { return Config{}, err }
	if value.WorkerPoll, err = duration("ORBITAL_WORKER_POLL", 500*time.Millisecond); err != nil { return Config{}, err }
	if value.WorkerLease, err = duration("ORBITAL_WORKER_LEASE", 30*time.Second); err != nil { return Config{}, err }
	if value.ShutdownTimeout, err = duration("ORBITAL_SHUTDOWN_TIMEOUT", 10*time.Second); err != nil { return Config{}, err }
	if value.WorkerConcurrency, err = integer("ORBITAL_WORKER_CONCURRENCY", 2, 1, 32); err != nil { return Config{}, err }
	if strings.TrimSpace(value.Address) == "" || strings.TrimSpace(value.DatabasePath) == "" { return Config{}, fmt.Errorf("address and database path are required") }
	if len(value.BootstrapPassword) < 12 { return Config{}, fmt.Errorf("ORBITAL_BOOTSTRAP_PASSWORD must contain at least 12 characters") }
	return value, nil
}

func env(name, fallback string) string { if value, ok := os.LookupEnv(name); ok { return value }; return fallback }

func duration(name string, fallback time.Duration) (time.Duration, error) {
	value := env(name, fallback.String())
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 { return 0, fmt.Errorf("%s must be a positive duration: %q", name, value) }
	return parsed, nil
}

func integer(name string, fallback, min, max int) (int, error) {
	value := env(name, strconv.Itoa(fallback))
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < min || parsed > max { return 0, fmt.Errorf("%s must be between %d and %d: %q", name, min, max, value) }
	return parsed, nil
}
