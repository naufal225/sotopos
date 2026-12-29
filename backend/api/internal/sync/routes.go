package sync

import (
	"github.com/gin-gonic/gin"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, tokens *platform.TokenManager) {
	group := rg.Group("/sync")
	group.Use(middleware.RequireAuth(tokens))
	group.POST("/push", middleware.RequireRoles(platform.RoleCashier), h.Push)
	group.POST("/pull", middleware.RequireRoles(platform.RoleCashier), h.Pull)
	group.GET("/status", middleware.RequireRoles(platform.RoleCashier, platform.RoleOwner), h.Status)
}