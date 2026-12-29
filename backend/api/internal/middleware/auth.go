package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"sotopos/internal/platform"
)

const authContextKey = "sotopos.auth_context"

type AuthContext struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	Role      string
	TenantID  *uuid.UUID
	OutletID  *uuid.UUID
	DeviceID  *uuid.UUID
}

type errorResponse struct {
	Error string `json:"error"`
}

func RequireAuth(tokens *platform.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if tokens == nil {
			abortJSON(c, http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
			return
		}
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			c.Header("WWW-Authenticate", "Bearer")
			abortJSON(c, http.StatusUnauthorized, http.StatusText(http.StatusUnauthorized))
			return
		}

		claims, err := tokens.Parse(parts[1])
		if err != nil {
			c.Header("WWW-Authenticate", "Bearer")
			abortJSON(c, http.StatusUnauthorized, http.StatusText(http.StatusUnauthorized))
			return
		}

		userID, err := uuid.Parse(claims.Subject)
		if err != nil {
			c.Header("WWW-Authenticate", "Bearer")
			abortJSON(c, http.StatusUnauthorized, http.StatusText(http.StatusUnauthorized))
			return
		}

		c.Set(authContextKey, AuthContext{
			UserID:    userID,
			SessionID: claims.SessionID,
			Role:      claims.Role,
			TenantID:  copyUUID(claims.TenantID),
			OutletID:  copyUUID(claims.OutletID),
			DeviceID:  copyUUID(claims.DeviceID),
		})
		c.Next()
	}
}

func RequireRoles(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(c *gin.Context) {
		auth, ok := Auth(c)
		if !ok {
			c.Header("WWW-Authenticate", "Bearer")
			abortJSON(c, http.StatusUnauthorized, http.StatusText(http.StatusUnauthorized))
			return
		}
		if _, ok := allowed[auth.Role]; !ok {
			abortJSON(c, http.StatusForbidden, http.StatusText(http.StatusForbidden))
			return
		}
		c.Next()
	}
}

func Auth(c *gin.Context) (AuthContext, bool) {
	value, ok := c.Get(authContextKey)
	if !ok {
		return AuthContext{}, false
	}
	auth, ok := value.(AuthContext)
	return auth, ok
}

func abortJSON(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, errorResponse{Error: message})
}

func copyUUID(id *uuid.UUID) *uuid.UUID {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	copied := *id
	return &copied
}
