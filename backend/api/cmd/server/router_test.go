package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"sotopos/internal/config"
)

func testRouterConfig(t *testing.T) config.Config {
	t.Helper()
	return config.Config{
		AppEnv:            "production",
		LogLevel:          "info",
		ProductStorageDir: t.TempDir(),
		Auth: config.AuthConfig{
			JWTSecret:         "test-jwt-secret-0123456789abcdef0123456789",
			JWTIssuer:         "sotopos",
			JWTAudience:       "sotopos-api",
			AccessTTL:         time.Hour,
			PairingCodePepper: "test-pairing-pepper-0123456789abcdef0123456789",
		},
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRouterRegistersDocumentedRoutes(t *testing.T) {
	router, err := newRouter(testRouterConfig(t), testLogger(), nil)
	require.NoError(t, err)

	registered := make(map[string]bool)
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	expected := []string{
		"GET /healthz",
		"GET /readyz",
		"GET /static/products/:filename",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/pair",
		"POST /api/v1/auth/refresh",
		"POST /api/v1/auth/logout",
		"GET /api/v1/auth/me",
		"POST /api/v1/auth/pin/verify",
		"POST /api/v1/devices/pairing-codes",
		"GET /api/v1/catalog",
		"GET /api/v1/categories",
		"GET /api/v1/products",
		"GET /api/v1/products/:id",
		"GET /api/v1/discount-presets",
		"POST /api/v1/transactions",
		"GET /api/v1/transactions",
		"GET /api/v1/transactions/:id",
		"POST /api/v1/sync/push",
		"POST /api/v1/sync/pull",
		"GET /api/v1/sync/status",
	}
	for _, route := range expected {
		require.Truef(t, registered[route], "missing route %s", route)
	}

	healthRec := httptest.NewRecorder()
	router.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	require.Equal(t, http.StatusOK, healthRec.Code)
	require.JSONEq(t, `{"status":"ok","service":"sotopos-api"}`, healthRec.Body.String())

	readyRec := httptest.NewRecorder()
	router.ServeHTTP(readyRec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusServiceUnavailable, readyRec.Code)
	require.JSONEq(t, `{"error":"Service Unavailable"}`, readyRec.Body.String())
}

func TestProtectedRoutesRequireBearerToken(t *testing.T) {
	router, err := newRouter(testRouterConfig(t), testLogger(), nil)
	require.NoError(t, err)

	targets := []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/api/v1/auth/me"},
		{method: http.MethodGet, path: "/api/v1/catalog"},
		{method: http.MethodGet, path: "/api/v1/transactions"},
		{method: http.MethodPost, path: "/api/v1/sync/push"},
		{method: http.MethodPost, path: "/api/v1/sync/pull"},
		{method: http.MethodGet, path: "/api/v1/sync/status"},
	}
	for _, target := range targets {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(target.method, target.path, nil))
		require.Equalf(t, http.StatusUnauthorized, rec.Code, "target %s %s", target.method, target.path)
		require.JSONEq(t, `{"error":"Unauthorized"}`, rec.Body.String())
	}
}