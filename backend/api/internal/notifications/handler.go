package notifications

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"sotopos/internal/middleware"
)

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

func (h *Handler) List(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	filter := ListFilter{
		UnreadOnly: strings.EqualFold(strings.TrimSpace(c.Query("unread_only")), "true"),
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "limit must be an integer"})
			return
		}
		filter.Limit = v
	}
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "offset must be a non-negative integer"})
			return
		}
		filter.Offset = v
	}
	res, err := h.svc.List(c.Request.Context(), actor, filter)
	if err != nil {
		h.fail(c, err, "list notifications")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) MarkRead(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "notification id must be a valid UUID"})
		return
	}
	res, err := h.svc.MarkRead(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err, "mark notification read")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) MarkAllRead(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	res, err := h.svc.MarkAllRead(c.Request.Context(), actor)
	if err != nil {
		h.fail(c, err, "mark all notifications read")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) actor(c *gin.Context) (middleware.AuthContext, bool) {
	actor, ok := middleware.Auth(c)
	if !ok {
		c.Header("WWW-Authenticate", "Bearer")
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: http.StatusText(http.StatusUnauthorized)})
		return middleware.AuthContext{}, false
	}
	return actor, true
}

func (h *Handler) fail(c *gin.Context, err error, operation string) {
	status := HTTPStatus(err)
	if status >= http.StatusInternalServerError &&
		!errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		h.logger.Error(operation+" failed", "error", err, "client_ip", c.ClientIP())
	}
	c.JSON(status, ErrorResponse{Error: publicMessage(err)})
}