package catalog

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

func (h *Handler) GetCatalog(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	res, err := h.svc.GetCatalog(c.Request.Context(), actorTenant(actor))
	if err != nil {
		h.fail(c, err, "get catalog")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ListCategories(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	res, err := h.svc.ListCategories(c.Request.Context(), actorTenant(actor))
	if err != nil {
		h.fail(c, err, "list categories")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ListProducts(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	filter := ProductFilter{Query: strings.TrimSpace(c.Query("q"))}
	if raw := strings.TrimSpace(c.Query("category_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "category_id must be a valid UUID"})
			return
		}
		filter.CategoryID = &id
	}
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "is_active must be true or false"})
			return
		}
		filter.IsActive = &value
	}

	res, err := h.svc.ListProducts(c.Request.Context(), actorTenant(actor), actor.Role, filter)
	if err != nil {
		h.fail(c, err, "list products")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) GetProduct(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "product id must be a valid UUID"})
		return
	}
	res, err := h.svc.GetProduct(c.Request.Context(), actorTenant(actor), actor.Role, id)
	if err != nil {
		h.fail(c, err, "get product")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ListDiscountPresets(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	res, err := h.svc.ListDiscountPresets(c.Request.Context(), actorTenant(actor))
	if err != nil {
		h.fail(c, err, "list discount presets")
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

func actorTenant(actor middleware.AuthContext) uuid.UUID {
	if actor.TenantID == nil {
		return uuid.Nil
	}
	return *actor.TenantID
}

func (h *Handler) fail(c *gin.Context, err error, operation string) {
	status := HTTPStatus(err)
	if status >= http.StatusInternalServerError &&
		!errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		h.logger.Error(operation+" failed", "error", err, "client_ip", c.ClientIP())
	}
	c.JSON(status, ErrorResponse{Error: publicMessage(err)})
}
