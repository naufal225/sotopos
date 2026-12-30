package audit

import (
	"github.com/gin-gonic/gin"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, tokens *platform.TokenManager) {
	group := rg.Group("/audit-logs")
	group.Use(middleware.RequireAuth(tokens), middleware.RequireRoles(platform.RoleOwner))
	group.GET("", h.List)
	group.GET("/:id", h.Get)
}