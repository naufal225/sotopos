package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	defaultShutdownTimeout = 10 * time.Second
	defaultPostgresPort    = 5433
)

type PostgresConfig struct {
	Host     string
	Port     uint16
	Database string
	User     string
	Password string
	SSLMode  string
}

type Config struct {
	HTTPAddr          string
	AppEnv            string
	LogLevel          string
	TrustedProxies    []string
	ShutdownTimeout   time.Duration
	Postgres          PostgresConfig
	ProductStorageDir string
}

func Load() (Config, error) {
	_ = godotenv.Load()

	cfg := Config{
		HTTPAddr:          getEnv("HTTP_ADDR", ":8080"),
		AppEnv:            getEnv("APP_ENV", "development"),
		LogLevel:          getEnv("LOG_LEVEL", "info"),
		TrustedProxies:    parseList(os.Getenv("TRUSTED_PROXIES")),
		ShutdownTimeout:   defaultShutdownTimeout,
		ProductStorageDir: getEnv("PRODUCT_STORAGE_DIR", "storage/products"),
	}

	if err := loadPostgres(&cfg); err != nil {
		return Config{}, err
	}

	if raw := strings.TrimSpace(os.Getenv("SHUTDOWN_TIMEOUT")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse SHUTDOWN_TIMEOUT: %w", err)
		}
		if d <= 0 {
			return Config{}, errors.New("SHUTDOWN_TIMEOUT must be positive")
		}
		cfg.ShutdownTimeout = d
	}

	if err := validateTrustedProxies(cfg.TrustedProxies); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func loadPostgres(cfg *Config) error {
	port, err := parsePostgresPort(getEnv("POSTGRES_PORT", strconv.Itoa(defaultPostgresPort)))
	if err != nil {
		return err
	}

	password := os.Getenv("POSTGRES_PASSWORD")
	if strings.TrimSpace(password) == "" {
		return errors.New("POSTGRES_PASSWORD is required")
	}

	pg := PostgresConfig{
		Host:     getEnv("POSTGRES_HOST", "localhost"),
		Port:     port,
		Database: strings.TrimSpace(os.Getenv("POSTGRES_DB")),
		User:     strings.TrimSpace(os.Getenv("POSTGRES_USER")),
		Password: password,
		SSLMode:  getEnv("POSTGRES_SSLMODE", "disable"),
	}

	if pg.Database == "" {
		return errors.New("POSTGRES_DB is required")
	}
	if pg.User == "" {
		return errors.New("POSTGRES_USER is required")
	}
	if !validSSLMode(pg.SSLMode) {
		return fmt.Errorf("POSTGRES_SSLMODE is invalid: %q", pg.SSLMode)
	}

	cfg.Postgres = pg
	return nil
}

func parsePostgresPort(raw string) (uint16, error) {
	port, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("POSTGRES_PORT must be a valid port: %q", raw)
	}
	return uint16(port), nil
}

func validSSLMode(mode string) bool {
	switch mode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
		return true
	default:
		return false
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func validateTrustedProxies(proxies []string) error {
	for _, proxy := range proxies {
		if proxy == "0.0.0.0/0" || proxy == "::/0" || proxy == "*" {
			return fmt.Errorf("TRUSTED_PROXIES must not trust every address: %q", proxy)
		}
		if net.ParseIP(proxy) != nil {
			continue
		}
		if _, _, err := net.ParseCIDR(proxy); err == nil {
			continue
		}
		return fmt.Errorf("TRUSTED_PROXIES contains invalid IP or CIDR: %q", proxy)
	}
	return nil
}
