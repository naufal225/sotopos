package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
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
