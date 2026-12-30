package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"sotopos/internal/middleware"
)

type Handler struct {
	svc     Service
	limiter *middleware.RateLimiter
	logger  *slog.Logger
}

func NewHandler(svc Service, limiter *middleware.RateLimiter, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: svc, limiter: limiter, logger: logger}
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if !bindJSON(c, &req) {
		return
	}
	if !h.allow(c, middleware.RateLimitLogin, c.ClientIP()+"|"+normalizeEmail(req.Email)) {
		return
	}
	res, err := h.svc.Login(c.Request.Context(), req, c.ClientIP())
	if err != nil {
		h.fail(c, err, "login")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) Pair(c *gin.Context) {
	if !h.allow(c, middleware.RateLimitPair, c.ClientIP()) {
		return
	}
	var req PairRequest
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.Pair(c.Request.Context(), req, c.ClientIP())
	if err != nil {
		h.fail(c, err, "pair device")
		return
	}
	c.JSON(http.StatusCreated, res)
}

func (h *Handler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if !bindJSON(c, &req) {
		return
	}
	fingerprint := hashOpaqueToken(req.RefreshToken)
	if len(fingerprint) > 16 {
		fingerprint = fingerprint[:16]
	}
	if !h.allow(c, middleware.RateLimitRefresh, c.ClientIP()+"|"+fingerprint) {
		return
	}
	res, err := h.svc.Refresh(c.Request.Context(), req, c.ClientIP())
	if err != nil {
		h.fail(c, err, "refresh session")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) Logout(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if err := h.svc.Logout(c.Request.Context(), actor, c.ClientIP()); err != nil {
		h.fail(c, err, "logout")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) Me(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	res, err := h.svc.Me(c.Request.Context(), actor)
	if err != nil {
		h.fail(c, err, "get current user")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) VerifyPIN(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if actor.DeviceID == nil {
		c.JSON(http.StatusForbidden, ErrorResponse{Error: http.StatusText(http.StatusForbidden)})
		return
	}
	if !h.allow(c, middleware.RateLimitPin, actor.DeviceID.String()+"|"+actor.UserID.String()) {
		return
	}
	var req VerifyPINRequest
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.VerifyPIN(c.Request.Context(), actor, req)
	if err != nil {
		h.fail(c, err, "verify pin")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) CreatePairingCode(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if !h.allow(c, middleware.RateLimitPairingCode, actor.UserID.String()+"|"+c.ClientIP()) {
		return
	}
	var req CreatePairingCodeRequest
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.CreatePairingCode(c.Request.Context(), actor, req, c.ClientIP())
	if err != nil {
		h.fail(c, err, "create pairing code")
		return
	}
	c.JSON(http.StatusCreated, res)
}

func (h *Handler) DeactivateStaff(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "staff id must be a valid UUID"})
		return
	}
	res, err := h.svc.DeactivateStaff(c.Request.Context(), actor, id, c.ClientIP())
	if err != nil {
		h.fail(c, err, "deactivate staff")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) RevokeDevice(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "device id must be a valid UUID"})
		return
	}
	res, err := h.svc.RevokeDevice(c.Request.Context(), actor, id, c.ClientIP())
	if err != nil {
		h.fail(c, err, "revoke device")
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
