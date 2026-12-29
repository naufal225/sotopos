package health

import "github.com/gin-gonic/gin"

func RegisterRoutes(rg *gin.RouterGroup, h *Handler) {
	rg.GET("/healthz", h.GetHealth)
	rg.GET("/readyz", h.GetReady)
}
