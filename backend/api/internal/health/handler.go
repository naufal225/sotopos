package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const readinessTimeout = 2 * time.Second

type Handler struct {
	svc    Service
	logger *slog.Logger
}

func NewHandler(svc Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: svc, logger: logger}
}

func (h *Handler) GetHealth(c *gin.Context) {
	status, err := h.svc.Status(c.Request.Context())
	if err != nil {
		code := HTTPStatus(err)
		c.JSON(code, ErrorResponse{Error: http.StatusText(code)})
		return
	}

	c.JSON(http.StatusOK, HealthResponse{
		Status:  status.Status,
		Service: status.Service,
	})
}

func (h *Handler) GetReady(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
	defer cancel()

	if err := h.svc.Readiness(ctx); err != nil {
		h.logger.Warn("readiness check failed", "error", err)
		code := HTTPStatus(err)
		c.JSON(code, ErrorResponse{Error: http.StatusText(code)})
		return
	}

	c.JSON(http.StatusOK, ReadyResponse{Status: "ready"})
}
