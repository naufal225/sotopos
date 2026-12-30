package transactions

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

func (h *Handler) Checkout(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if actor.DeviceID == nil {
		c.JSON(http.StatusForbidden, ErrorResponse{Error: http.StatusText(http.StatusForbidden)})
		return
	}
	if !h.allow(c, middleware.RateLimitCheckout, actor.DeviceID.String()) {
		return
	}
	var req CheckoutRequest
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.Checkout(c.Request.Context(), actor, req, c.ClientIP())
	if err != nil {
		h.fail(c, err, "checkout")
		return
	}
	status := http.StatusCreated
	if res.Replayed {
		status = http.StatusOK
	}
	c.JSON(status, res)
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
		h.fail(c, err, "list transactions")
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
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "transaction id must be a valid UUID"})
		return
	}
	res, err := h.svc.Get(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err, "get transaction")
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

func parseListFilter(c *gin.Context) (ListFilter, error) {
	filter := ListFilter{
		Status:      strings.TrimSpace(c.Query("status")),
		Method:      strings.TrimSpace(c.Query("method")),
		OfflineFlag: strings.TrimSpace(c.Query("offline_flag")),
		Query:       strings.TrimSpace(c.Query("q")),
	}
	if raw := strings.TrimSpace(c.Query("outlet_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return ListFilter{}, errors.New("outlet_id must be a valid UUID")
		}
		filter.OutletID = &id
	}
	if raw := strings.TrimSpace(c.Query("cashier_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return ListFilter{}, errors.New("cashier_id must be a valid UUID")
		}
		filter.CashierID = &id
	}
	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return ListFilter{}, errors.New("from must be an RFC3339 timestamp")
		}
		utc := parsed.UTC()
		filter.From = &utc
	}
	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return ListFilter{}, errors.New("to must be an RFC3339 timestamp")
		}
		utc := parsed.UTC()
		filter.To = &utc
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			return ListFilter{}, errors.New("limit must be an integer")
		}
		filter.Limit = limit
	}
	if raw := strings.TrimSpace(c.Query("cursor")); raw != "" {
		cursor, err := decodeCursor(raw)
		if err != nil {
			return ListFilter{}, errors.New("cursor is invalid")
		}
		filter.Cursor = cursor
	}
	return filter, nil
}

func (h *Handler) RequestVoid(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	txID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || txID == uuid.Nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "transaction id must be a valid UUID"})
		return
	}
	var req CreateVoidRequest
	if !bindJSON(c, &req) {
		return
	}
	res, err := h.svc.RequestVoid(c.Request.Context(), actor, txID, req, c.ClientIP())
	if err != nil {
		h.fail(c, err, "request void")
		return
	}
	c.JSON(http.StatusCreated, res)
}

func (h *Handler) ListVoidRequests(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	filter := VoidListFilter{
		Status: strings.TrimSpace(c.Query("status")),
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
		if err != nil {
			c.JSON(http.StatusBadRequest, ErrorResponse{Error: "offset must be an integer"})
			return
		}
		filter.Offset = v
	}
	res, err := h.svc.ListVoidRequests(c.Request.Context(), actor, filter)
	if err != nil {
		h.fail(c, err, "list void requests")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) GetVoidRequest(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "void request id must be a valid UUID"})
		return
	}
	res, err := h.svc.GetVoidRequest(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err, "get void request")
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ApproveVoidRequest(c *gin.Context) {
	h.handleReviewVoid(c, true)
}

func (h *Handler) RejectVoidRequest(c *gin.Context) {
	h.handleReviewVoid(c, false)
}

func (h *Handler) handleReviewVoid(c *gin.Context, approve bool) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "void request id must be a valid UUID"})
		return
	}
	var req ReviewVoidRequest
	if c.Request.ContentLength > 0 {
		if !bindJSON(c, &req) {
			return
		}
	}
	var (
		res VoidActionResponse
	)
	if approve {
		res, err = h.svc.ApproveVoidRequest(c.Request.Context(), actor, id, req, c.ClientIP())
	} else {
		res, err = h.svc.RejectVoidRequest(c.Request.Context(), actor, id, req, c.ClientIP())
	}
	if err != nil {
		h.fail(c, err, "review void request")
		return
	}
	c.JSON(http.StatusOK, res)
}