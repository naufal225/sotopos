package catalog

import (
	"github.com/gin-gonic/gin"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, tokens *platform.TokenManager) {
	group := rg.Group("")
	group.Use(
		middleware.RequireAuth(tokens),
		middleware.RequireRoles(platform.RoleCashier, platform.RoleOwner),
	)
	group.GET("/catalog", h.GetCatalog)
	group.GET("/categories", h.ListCategories)
	group.GET("/products", h.ListProducts)
	group.GET("/products/:id", h.GetProduct)
	group.GET("/discount-presets", h.ListDiscountPresets)
}
