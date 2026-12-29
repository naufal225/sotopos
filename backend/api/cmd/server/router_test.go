package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"sotopos/internal/config"
)

func TestRouterRegistersDocumentedSystemRoutes(t *testing.T) {
	cfg := config.Config{
		AppEnv:            "production",
		LogLevel:          "info",
		ProductStorageDir: t.TempDir(),
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	router, err := newRouter(cfg, logger, nil)
	require.NoError(t, err)

	registered := make(map[string]bool)
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	require.True(t, registered["GET /healthz"])
	require.True(t, registered["GET /readyz"])
	require.True(t, registered["GET /static/products/:filename"])

	healthRec := httptest.NewRecorder()
	router.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	require.Equal(t, http.StatusOK, healthRec.Code)
	require.JSONEq(t, `{"status":"ok","service":"sotopos-api"}`, healthRec.Body.String())

	readyRec := httptest.NewRecorder()
	router.ServeHTTP(readyRec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusServiceUnavailable, readyRec.Code)
	require.JSONEq(t, `{"error":"Service Unavailable"}`, readyRec.Body.String())
}
