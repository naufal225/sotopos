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
	defaultShutdownTimeout      = 10 * time.Second
	defaultPostgresPort         = 5433
	defaultAccessTTL            = time.Hour
	defaultRefreshTTL           = 7 * 24 * time.Hour
	defaultPairingCodeTTL       = 15 * time.Minute
	defaultPairingCodeMaxTTL    = 60 * time.Minute
	defaultPairingCodeMaxActive = 5
	minSecretLength             = 32
)

type PostgresConfig struct {
	Host     string
	Port     uint16
	Database string
	User     string
	Password string
	SSLMode  string
}

type AuthConfig struct {
	JWTSecret            string
	JWTIssuer            string
	JWTAudience          string
	AccessTTL            time.Duration
	RefreshTTL           time.Duration
	PairingCodePepper    string
	PairingCodeTTL       time.Duration
	PairingCodeMaxTTL    time.Duration
	PairingCodeMaxActive int
}

type RateLimitConfig struct {
	Enabled              bool
	LoginPerMinute       int
	PairPerMinute        int
	RefreshPerMinute     int
	PinPerMinute         int
	PairingCodePerMinute int
	CheckoutPerMinute    int
	SyncPerMinute     int
}

type Config struct {
	HTTPAddr          string
	AppEnv            string
	LogLevel          string
	TrustedProxies    []string
	ShutdownTimeout   time.Duration
	Postgres          PostgresConfig
	ProductStorageDir string
	Auth              AuthConfig
	RateLimit         RateLimitConfig
}

func Load() (Config, error) {
	loadDotEnv()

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
	if err := loadAuth(&cfg); err != nil {
		return Config{}, err
	}
	if err := loadRateLimit(&cfg); err != nil {
		return Config{}, err
	}

	d, err := parsePositiveDuration("SHUTDOWN_TIMEOUT", os.Getenv("SHUTDOWN_TIMEOUT"), defaultShutdownTimeout)
	if err != nil {
		return Config{}, err
	}
	cfg.ShutdownTimeout = d

	if err := validateTrustedProxies(cfg.TrustedProxies); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func loadDotEnv() {
	for _, path := range []string{".env", "../../.env"} {
		if err := godotenv.Load(path); err == nil {
			return
		}
	}
}

func loadAuth(cfg *Config) error {
	secret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(secret) < minSecretLength {
		return fmt.Errorf("JWT_SECRET is required and must be at least %d characters", minSecretLength)
	}

	pepper := strings.TrimSpace(os.Getenv("PAIRING_CODE_PEPPER"))
	if len(pepper) < minSecretLength {
		return fmt.Errorf("PAIRING_CODE_PEPPER is required and must be at least %d characters", minSecretLength)
	}

	accessTTL, err := parsePositiveDuration("JWT_ACCESS_TTL", os.Getenv("JWT_ACCESS_TTL"), defaultAccessTTL)
	if err != nil {
		return err
	}
	refreshTTL, err := parsePositiveDuration("JWT_REFRESH_TTL", os.Getenv("JWT_REFRESH_TTL"), defaultRefreshTTL)
	if err != nil {
		return err
	}
	pairingTTL, err := parsePositiveDuration("PAIRING_CODE_TTL", os.Getenv("PAIRING_CODE_TTL"), defaultPairingCodeTTL)
	if err != nil {
		return err
	}
	pairingMaxTTL, err := parsePositiveDuration("PAIRING_CODE_MAX_TTL", os.Getenv("PAIRING_CODE_MAX_TTL"), defaultPairingCodeMaxTTL)
	if err != nil {
		return err
	}
	if pairingTTL > pairingMaxTTL {
		return errors.New("PAIRING_CODE_TTL must not exceed PAIRING_CODE_MAX_TTL")
	}
	maxActive, err := parsePositiveInt("PAIRING_CODE_MAX_ACTIVE", os.Getenv("PAIRING_CODE_MAX_ACTIVE"), defaultPairingCodeMaxActive)
	if err != nil {
		return err
	}
	if maxActive > 100 {
		return errors.New("PAIRING_CODE_MAX_ACTIVE must not exceed 100")
	}

	cfg.Auth = AuthConfig{
		JWTSecret:            secret,
		JWTIssuer:            getEnv("JWT_ISSUER", "sotopos"),
		JWTAudience:          getEnv("JWT_AUDIENCE", "sotopos-api"),
		AccessTTL:            accessTTL,
		RefreshTTL:           refreshTTL,
		PairingCodePepper:    pepper,
		PairingCodeTTL:       pairingTTL,
		PairingCodeMaxTTL:    pairingMaxTTL,
		PairingCodeMaxActive: maxActive,
	}
	return nil
}

func loadRateLimit(cfg *Config) error {
	enabled := true
	if raw := strings.TrimSpace(os.Getenv("RATE_LIMIT_ENABLED")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("parse RATE_LIMIT_ENABLED: %w", err)
		}
		enabled = parsed
	}

	limits := []struct {
		key      string
		fallback int
		target   *int
	}{
		{key: "RATE_LIMIT_LOGIN_PER_MINUTE", fallback: 10},
		{key: "RATE_LIMIT_PAIR_PER_MINUTE", fallback: 10},
		{key: "RATE_LIMIT_REFRESH_PER_MINUTE", fallback: 30},
		{key: "RATE_LIMIT_PIN_PER_MINUTE", fallback: 10},
		{key: "RATE_LIMIT_PAIRING_CODE_PER_MINUTE", fallback: 10},
		{key: "RATE_LIMIT_CHECKOUT_PER_MINUTE", fallback: 120},
		{key: "RATE_LIMIT_SYNC_PER_MINUTE", fallback: 60},
	}
	cfg.RateLimit = RateLimitConfig{Enabled: enabled}

	targets := []*int{
		&cfg.RateLimit.LoginPerMinute,
		&cfg.RateLimit.PairPerMinute,
		&cfg.RateLimit.RefreshPerMinute,
		&cfg.RateLimit.PinPerMinute,
		&cfg.RateLimit.PairingCodePerMinute,
		&cfg.RateLimit.CheckoutPerMinute,
		&cfg.RateLimit.SyncPerMinute,
	}
	for i, item := range limits {
		value, err := parsePositiveInt(item.key, os.Getenv(item.key), item.fallback)
		if err != nil {
			return err
		}
		*targets[i] = value
	}
	return nil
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

func parsePositiveDuration(key, raw string, fallback time.Duration) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}
	return d, nil
}

func parsePositiveInt(key, raw string, fallback int) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}
	return value, nil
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
