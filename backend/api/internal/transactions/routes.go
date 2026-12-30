package transactions

import (
	"github.com/gin-gonic/gin"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, tokens *platform.TokenManager) {
	group := rg.Group("/transactions")
	group.Use(middleware.RequireAuth(tokens))
	group.POST("", middleware.RequireRoles(platform.RoleCashier), h.Checkout)
	group.GET("", middleware.RequireRoles(platform.RoleCashier, platform.RoleOwner), h.List)
	group.GET("/:id", middleware.RequireRoles(platform.RoleCashier, platform.RoleOwner), h.Get)

	voids := rg.Group("/void-requests")
	voids.Use(middleware.RequireAuth(tokens), middleware.RequireRoles(platform.RoleOwner))
	voids.GET("", h.ListVoidRequests)
	voids.GET("/:id", h.GetVoidRequest)
	voids.POST("/:id/approve", h.ApproveVoidRequest)
	voids.POST("/:id/reject", h.RejectVoidRequest)
}
