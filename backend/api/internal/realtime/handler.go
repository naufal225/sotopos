package realtime

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

const heartbeatInterval = 25 * time.Second

type Handler struct {
	broker *Broker
	logger *slog.Logger
}

func NewHandler(broker *Broker, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{broker: broker, logger: logger}
}

func (h *Handler) Stream(c *gin.Context) {
	actor, ok := middleware.Auth(c)
	if !ok {
		c.Header("WWW-Authenticate", "Bearer")
		c.JSON(http.StatusUnauthorized, gin.H{"error": http.StatusText(http.StatusUnauthorized)})
		return
	}
	if actor.Role == platform.RoleOwner && (actor.TenantID == nil || *actor.TenantID == [16]byte{}) {
		c.JSON(http.StatusForbidden, gin.H{"error": http.StatusText(http.StatusForbidden)})
		return
	}

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Streaming not supported"})
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	var subTenant *([16]byte)
	_ = subTenant
	events, unsubscribe := h.broker.Subscribe(actor.TenantID)
	defer unsubscribe()

	// Kirim event awal agar client tahu stream sudah tersambung.
	_, _ = fmt.Fprintf(c.Writer, "event: connected\ndata: {\"role\":%q}\n\n", actor.Role)
	flusher.Flush()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := fmt.Fprint(c.Writer, ": heartbeat\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case ev, open := <-events:
			if !open {
				return
			}
			data, err := json.Marshal(ev)
			if err != nil {
				h.logger.Error("marshal sse event failed", "error", err, "event_type", ev.Type)
				continue
			}
			if _, err := fmt.Fprintf(c.Writer, "id: %s\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}