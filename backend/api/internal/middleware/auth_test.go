package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"sotopos/internal/platform"
)

func testMiddlewareTokens() *platform.TokenManager {
	return platform.NewTokenManager(
		"test-jwt-secret-0123456789abcdef0123456789",
		"sotopos",
		"sotopos-api",
		time.Hour,
	)
}

func TestRequireAuthAcceptsValidToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := testMiddlewareTokens()
	userID := uuid.New()
	sessionID := uuid.New()
	tenantID := uuid.New()
	outletID := uuid.New()
	deviceID := uuid.New()
	token, _, err := tokens.Issue(userID, sessionID, platform.RoleCashier, &tenantID, &outletID, &deviceID)
	require.NoError(t, err)

	r := gin.New()
	r.GET("/protected", RequireAuth(tokens), RequireRoles(platform.RoleCashier, platform.RoleOwner), func(c *gin.Context) {
		actor, ok := Auth(c)
		require.True(t, ok)
		c.JSON(http.StatusOK, actor)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var got AuthContext
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Equal(t, userID, got.UserID)
	require.Equal(t, sessionID, got.SessionID)
	require.Equal(t, platform.RoleCashier, got.Role)
	require.NotNil(t, got.TenantID)
	require.Equal(t, tenantID, *got.TenantID)
	require.NotNil(t, got.OutletID)
	require.Equal(t, outletID, *got.OutletID)
	require.NotNil(t, got.DeviceID)
	require.Equal(t, deviceID, *got.DeviceID)
}

func TestRequireAuthRejectsInvalidHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := testMiddlewareTokens()
	r := gin.New()
	r.GET("/protected", RequireAuth(tokens), func(c *gin.Context) {
		t.Fatal("handler must not run")
	})

	other := platform.NewTokenManager("another-secret-0123456789abcdef0123456789", "sotopos", "sotopos-api", time.Hour)
	userID, sessionID := uuid.New(), uuid.New()
	otherToken, _, err := other.Issue(userID, sessionID, platform.RolePlatformAdmin, nil, nil, nil)
	require.NoError(t, err)

	cases := []struct {
		name   string
		header string
	}{
		{name: "missing", header: ""},
		{name: "wrong scheme", header: "Basic abc"},
		{name: "empty bearer", header: "Bearer "},
		{name: "extra segment", header: "Bearer a b"},
		{name: "garbage token", header: "Bearer not-a-token"},
		{name: "wrong signature", header: "Bearer " + otherToken},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.JSONEq(t, `{"error":"Unauthorized"}`, rec.Body.String())
			require.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
		})
	}
}

func TestRequireRolesRejectsWrongRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := testMiddlewareTokens()
	tenantID := uuid.New()
	token, _, err := tokens.Issue(uuid.New(), uuid.New(), platform.RoleOwner, &tenantID, nil, nil)
	require.NoError(t, err)

	r := gin.New()
	r.GET("/cashier-only", RequireAuth(tokens), RequireRoles(platform.RoleCashier), func(c *gin.Context) {
		t.Fatal("handler must not run")
	})

	req := httptest.NewRequest(http.MethodGet, "/cashier-only", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.JSONEq(t, `{"error":"Forbidden"}`, rec.Body.String())
}

func TestRequireAuthFailsClosedWithoutTokenManager(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/protected", RequireAuth(nil), func(c *gin.Context) {
		t.Fatal("handler must not run")
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}
