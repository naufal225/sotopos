package audit

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	filter, err := parseListFilter(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})
		return
	}
	res, err := h.svc.List(c.Request.Context(), actor, filter)
	if err != nil {
		h.fail(c, err, "list audit logs")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) Get(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "audit log id must be a valid UUID"})
		return
	}
	res, err := h.svc.Get(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err, "get audit log")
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
	if actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		c.JSON(http.StatusForbidden, ErrorResponse{Error: http.StatusText(http.StatusForbidden)})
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

func parseListFilter(c *gin.Context) (ListFilter, error) {
	filter := ListFilter{
		Action:     strings.TrimSpace(c.Query("action")),
		EntityType: strings.TrimSpace(c.Query("entity_type")),
		Origin:     strings.TrimSpace(c.Query("origin")),
	}
	if raw := strings.TrimSpace(c.Query("actor_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return ListFilter{}, errors.New("actor_id must be a valid UUID")
		}
		filter.ActorID = &id
	}
	if raw := strings.TrimSpace(c.Query("device_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return ListFilter{}, errors.New("device_id must be a valid UUID")
		}
		filter.DeviceID = &id
	}
	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return ListFilter{}, errors.New("from must be an RFC3339 timestamp")
		}
		utc := t.UTC()
		filter.From = &utc
	}
	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return ListFilter{}, errors.New("to must be an RFC3339 timestamp")
		}
		utc := t.UTC()
		filter.To = &utc
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			return ListFilter{}, errors.New("limit must be an integer")
		}
		filter.Limit = v
	}
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			return ListFilter{}, errors.New("offset must be an integer")
		}
		filter.Offset = v
	}
	return filter, nil
}
