package realtime

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, tokens *platform.TokenManager, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}
	group := rg.Group("/realtime")
	group.Use(
		middleware.RequireAuth(tokens),
		middleware.RequireRoles(platform.RoleOwner, platform.RolePlatformAdmin),
		middleware.Streaming(logger),
	)
	group.GET("/stream", h.Stream)
}