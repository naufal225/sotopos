package auth

import (
	"github.com/gin-gonic/gin"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, tokens *platform.TokenManager) {
	group := rg.Group("/auth")
	group.POST("/login", h.Login)
	group.POST("/pair", h.Pair)
	group.POST("/refresh", h.Refresh)

	authenticated := group.Group("")
	authenticated.Use(middleware.RequireAuth(tokens))
	authenticated.POST("/logout", h.Logout)
	authenticated.GET("/me", h.Me)
	authenticated.POST("/pin/verify",
		middleware.RequireRoles(platform.RoleCashier),
		h.VerifyPIN,
	)

	rg.POST("/devices/pairing-codes",
		middleware.RequireAuth(tokens),
		middleware.RequireRoles(platform.RoleOwner, platform.RolePlatformAdmin),
		h.CreatePairingCode,
	)
	rg.POST("/staff/:id/deactivate",
		middleware.RequireAuth(tokens),
		middleware.RequireRoles(platform.RoleOwner),
		h.DeactivateStaff,
	)
	rg.POST("/devices/:id/revoke",
		middleware.RequireAuth(tokens),
		middleware.RequireRoles(platform.RoleOwner),
		h.RevokeDevice,
	)
}
