package notifications

import (
	"github.com/gin-gonic/gin"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, tokens *platform.TokenManager) {
	group := rg.Group("/notifications")
	group.Use(
		middleware.RequireAuth(tokens),
		middleware.RequireRoles(platform.RoleCashier, platform.RoleOwner, platform.RolePlatformAdmin),
	)
	group.GET("", h.List)
	group.PATCH("/:id/read", h.MarkRead)
	group.POST("/read-all", h.MarkAllRead)
}