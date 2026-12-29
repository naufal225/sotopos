package sync

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"sotopos/internal/middleware"
)

type Handler struct {
	logger  *slog.Logger
	svc     Service
	limiter *middleware.RateLimiter
}

func NewHandler(svc Service, limiter *middleware.RateLimiter, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		svc:     svc,
		limiter: limiter,
		logger:  logger,
	}
}

func (h *Handler) Push(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if !h.allow(c, middleware.RateLimitSync, actor.UserID.String()) {
		return
	}

	var req SyncPushRequest
	if !bindJSON(c, &req) {
		return
	}

	resp, err := h.svc.Push(c.Request.Context(), actor, req, c.ClientIP())
	if err != nil {
		h.fail(c, err, "sync push")
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) Pull(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if !h.allow(c, middleware.RateLimitSync, actor.UserID.String()) {
		return
	}

	var req SyncPullRequest
	if !bindJSON(c, &req) {
		return
	}

	resp, err := h.svc.Pull(c.Request.Context(), actor, req)
	if err != nil {
		h.fail(c, err, "sync pull")
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) Status(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if !h.allow(c, middleware.RateLimitSync, actor.UserID.String()) {
		return
	}

	resp, err := h.svc.Status(c.Request.Context(), actor)
	if err != nil {
		h.fail(c, err, "sync status")
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) actor(c *gin.Context) (middleware.AuthContext, bool) {
	actor, ok := middleware.Auth(c)
	if !ok {
		c.Header("WWW-Authenticate", "Bearer")
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: http.StatusText(http.StatusUnauthorized)})
		return middleware.AuthContext{}, false
	}
	if actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		c.JSON(http.StatusForbidden, ErrorResponse{Error: http.StatusText(http.StatusForbidden)})
		return middleware.AuthContext{}, false
	}
	return actor, true
}

func (h *Handler) allow(c *gin.Context, kind middleware.RateLimitKind, subject string) bool {
	if h.limiter == nil || h.limiter.Allow(kind, subject) {
		return true
	}
	c.Header("Retry-After", "1")
	c.JSON(http.StatusTooManyRequests, ErrorResponse{Error: http.StatusText(http.StatusTooManyRequests)})
	return false
}

func (h *Handler) fail(c *gin.Context, err error, operation string) {
	status := HTTPStatus(err)
	if status >= http.StatusInternalServerError &&
		!errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		h.logger.Error(operation+" failed", "error", err, "client_ip", c.ClientIP())
	}
	c.JSON(status, ErrorResponse{Error: publicMessage(err)})
}

func bindJSON(c *gin.Context, target any) bool {
	if err := c.ShouldBindJSON(target); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "Invalid request body"})
		return false
	}
	return true
}