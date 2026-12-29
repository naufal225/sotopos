package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	testJWTSecret = "test-jwt-secret-0123456789abcdef0123456789"
	testPepper    = "test-pairing-pepper-0123456789abcdef0123456789"
)

func setBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("APP_ENV", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("SHUTDOWN_TIMEOUT", "")
	t.Setenv("POSTGRES_HOST", "")
	t.Setenv("POSTGRES_PORT", "")
	t.Setenv("POSTGRES_DB", "sotopos")
	t.Setenv("POSTGRES_USER", "sotopos")
	t.Setenv("POSTGRES_PASSWORD", "change-me")
	t.Setenv("POSTGRES_SSLMODE", "")
	t.Setenv("PRODUCT_STORAGE_DIR", "")
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("JWT_ISSUER", "")
	t.Setenv("JWT_AUDIENCE", "")
	t.Setenv("JWT_ACCESS_TTL", "")
	t.Setenv("JWT_REFRESH_TTL", "")
	t.Setenv("PAIRING_CODE_PEPPER", testPepper)
	t.Setenv("PAIRING_CODE_TTL", "")
	t.Setenv("PAIRING_CODE_MAX_TTL", "")
	t.Setenv("PAIRING_CODE_MAX_ACTIVE", "")
	t.Setenv("RATE_LIMIT_ENABLED", "")
	t.Setenv("RATE_LIMIT_LOGIN_PER_MINUTE", "")
	t.Setenv("RATE_LIMIT_PAIR_PER_MINUTE", "")
	t.Setenv("RATE_LIMIT_REFRESH_PER_MINUTE", "")
	t.Setenv("RATE_LIMIT_PIN_PER_MINUTE", "")
	t.Setenv("RATE_LIMIT_PAIRING_CODE_PER_MINUTE", "")
	t.Setenv("RATE_LIMIT_CHECKOUT_PER_MINUTE", "")
}

func TestLoadDefaults(t *testing.T) {
	setBaseEnv(t)

	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, ":8080", cfg.HTTPAddr)
	require.Equal(t, "development", cfg.AppEnv)
	require.Equal(t, "info", cfg.LogLevel)
	require.Nil(t, cfg.TrustedProxies)
	require.Equal(t, 10*time.Second, cfg.ShutdownTimeout)
	require.Equal(t, PostgresConfig{
		Host:     "localhost",
		Port:     5433,
		Database: "sotopos",
		User:     "sotopos",
		Password: "change-me",
		SSLMode:  "disable",
	}, cfg.Postgres)
	require.Equal(t, "storage/products", cfg.ProductStorageDir)
	require.Equal(t, AuthConfig{
		JWTSecret:            testJWTSecret,
		JWTIssuer:            "sotopos",
		JWTAudience:          "sotopos-api",
		AccessTTL:            time.Hour,
		RefreshTTL:           7 * 24 * time.Hour,
		PairingCodePepper:    testPepper,
		PairingCodeTTL:       15 * time.Minute,
		PairingCodeMaxTTL:    60 * time.Minute,
		PairingCodeMaxActive: 5,
	}, cfg.Auth)
	require.Equal(t, RateLimitConfig{
		Enabled:              true,
		LoginPerMinute:       10,
		PairPerMinute:        10,
		RefreshPerMinute:     30,
		PinPerMinute:         10,
		PairingCodePerMinute: 10,
		CheckoutPerMinute:    120,
	}, cfg.RateLimit)
}

func TestLoadFromEnv(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("HTTP_ADDR", "127.0.0.1:9090")
	t.Setenv("APP_ENV", "production")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("TRUSTED_PROXIES", "127.0.0.1, ::1, 10.0.0.0/8")
	t.Setenv("SHUTDOWN_TIMEOUT", "5s")
	t.Setenv("POSTGRES_HOST", "db.internal")
	t.Setenv("POSTGRES_PORT", "6432")
	t.Setenv("POSTGRES_DB", "sotopos_prod")
	t.Setenv("POSTGRES_USER", "sotopos_app")
	t.Setenv("POSTGRES_PASSWORD", "s3cret:with@chars")
	t.Setenv("POSTGRES_SSLMODE", "require")
	t.Setenv("PRODUCT_STORAGE_DIR", "/var/lib/sotopos/products")
	t.Setenv("JWT_SECRET", "production-jwt-secret-0123456789abcdef")
	t.Setenv("JWT_ISSUER", "sotopos-prod")
	t.Setenv("JWT_AUDIENCE", "sotopos-web")
	t.Setenv("JWT_ACCESS_TTL", "30m")
	t.Setenv("JWT_REFRESH_TTL", "48h")
	t.Setenv("PAIRING_CODE_PEPPER", "production-pepper-0123456789abcdef")
	t.Setenv("PAIRING_CODE_TTL", "5m")
	t.Setenv("PAIRING_CODE_MAX_TTL", "20m")
	t.Setenv("PAIRING_CODE_MAX_ACTIVE", "3")
	t.Setenv("RATE_LIMIT_ENABLED", "false")
	t.Setenv("RATE_LIMIT_LOGIN_PER_MINUTE", "4")
	t.Setenv("RATE_LIMIT_PAIR_PER_MINUTE", "5")
	t.Setenv("RATE_LIMIT_REFRESH_PER_MINUTE", "6")
	t.Setenv("RATE_LIMIT_PIN_PER_MINUTE", "7")
	t.Setenv("RATE_LIMIT_PAIRING_CODE_PER_MINUTE", "8")
	t.Setenv("RATE_LIMIT_CHECKOUT_PER_MINUTE", "9")

	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:9090", cfg.HTTPAddr)
	require.Equal(t, "production", cfg.AppEnv)
	require.Equal(t, "debug", cfg.LogLevel)
	require.Equal(t, []string{"127.0.0.1", "::1", "10.0.0.0/8"}, cfg.TrustedProxies)
	require.Equal(t, 5*time.Second, cfg.ShutdownTimeout)
	require.Equal(t, PostgresConfig{
		Host:     "db.internal",
		Port:     6432,
		Database: "sotopos_prod",
		User:     "sotopos_app",
		Password: "s3cret:with@chars",
		SSLMode:  "require",
	}, cfg.Postgres)
	require.Equal(t, "/var/lib/sotopos/products", cfg.ProductStorageDir)
	require.Equal(t, AuthConfig{
		JWTSecret:            "production-jwt-secret-0123456789abcdef",
		JWTIssuer:            "sotopos-prod",
		JWTAudience:          "sotopos-web",
		AccessTTL:            30 * time.Minute,
		RefreshTTL:           48 * time.Hour,
		PairingCodePepper:    "production-pepper-0123456789abcdef",
		PairingCodeTTL:       5 * time.Minute,
		PairingCodeMaxTTL:    20 * time.Minute,
		PairingCodeMaxActive: 3,
	}, cfg.Auth)
	require.Equal(t, RateLimitConfig{
		Enabled:              false,
		LoginPerMinute:       4,
		PairPerMinute:        5,
		RefreshPerMinute:     6,
		PinPerMinute:         7,
		PairingCodePerMinute: 8,
		CheckoutPerMinute:    9,
	}, cfg.RateLimit)
}

func TestLoadRequiresPostgresFields(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "missing database", key: "POSTGRES_DB", value: ""},
		{name: "missing user", key: "POSTGRES_USER", value: ""},
		{name: "missing password", key: "POSTGRES_PASSWORD", value: ""},
		{name: "blank password", key: "POSTGRES_PASSWORD", value: "   "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv(tc.key, tc.value)
			_, err := Load()
			require.Error(t, err)
		})
	}
}

func TestLoadRequiresAuthSecrets(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "missing jwt secret", key: "JWT_SECRET", value: ""},
		{name: "short jwt secret", key: "JWT_SECRET", value: "too-short"},
		{name: "missing pairing pepper", key: "PAIRING_CODE_PEPPER", value: ""},
		{name: "short pairing pepper", key: "PAIRING_CODE_PEPPER", value: "too-short"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv(tc.key, tc.value)
			_, err := Load()
			require.Error(t, err)
		})
	}
}

func TestLoadRejectsInvalidAuthSettings(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "invalid access ttl", key: "JWT_ACCESS_TTL", value: "soon"},
		{name: "zero access ttl", key: "JWT_ACCESS_TTL", value: "0s"},
		{name: "negative refresh ttl", key: "JWT_REFRESH_TTL", value: "-1h"},
		{name: "invalid pairing ttl", key: "PAIRING_CODE_TTL", value: "sometimes"},
		{name: "pairing ttl above max", key: "PAIRING_CODE_TTL", value: "2h"},
		{name: "invalid pairing max active", key: "PAIRING_CODE_MAX_ACTIVE", value: "many"},
		{name: "pairing max active above cap", key: "PAIRING_CODE_MAX_ACTIVE", value: "101"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv(tc.key, tc.value)
			_, err := Load()
			require.Error(t, err)
		})
	}
}

func TestLoadRejectsInvalidRateLimitSettings(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "invalid enabled", key: "RATE_LIMIT_ENABLED", value: "maybe"},
		{name: "invalid limit", key: "RATE_LIMIT_LOGIN_PER_MINUTE", value: "many"},
		{name: "zero limit", key: "RATE_LIMIT_CHECKOUT_PER_MINUTE", value: "0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv(tc.key, tc.value)
			_, err := Load()
			require.Error(t, err)
		})
	}
}

func TestLoadRejectsInvalidPostgresSettings(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "port not number", key: "POSTGRES_PORT", value: "abc"},
		{name: "port zero", key: "POSTGRES_PORT", value: "0"},
		{name: "port overflow", key: "POSTGRES_PORT", value: "70000"},
		{name: "invalid sslmode", key: "POSTGRES_SSLMODE", value: "sometimes"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv(tc.key, tc.value)
			_, err := Load()
			require.Error(t, err)
		})
	}
}

func TestLoadRejectsUntrustedWildcardProxies(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("TRUSTED_PROXIES", "0.0.0.0/0")
	_, err := Load()
	require.Error(t, err)

	t.Setenv("TRUSTED_PROXIES", "::/0")
	_, err = Load()
	require.Error(t, err)
}

func TestLoadRejectsInvalidTrustedProxy(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("TRUSTED_PROXIES", "not-an-ip")
	_, err := Load()
	require.Error(t, err)
}

func TestLoadRejectsInvalidShutdownTimeout(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("SHUTDOWN_TIMEOUT", "abc")
	_, err := Load()
	require.Error(t, err)

	t.Setenv("SHUTDOWN_TIMEOUT", "0s")
	_, err = Load()
	require.Error(t, err)
}
