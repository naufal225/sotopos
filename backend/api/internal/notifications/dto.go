package notifications

import (
	"time"

	"github.com/google/uuid"
)

type NotificationItem struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   *uuid.UUID `json:"tenant_id"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Type       string     `json:"type"`
	EntityType string     `json:"entity_type,omitempty"`
	EntityID   *uuid.UUID `json:"entity_id,omitempty"`
	ReadAt     *time.Time `json:"read_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type ListResponse struct {
	Items       []NotificationItem `json:"items"`
	UnreadCount int64              `json:"unread_count"`
	Limit       int                `json:"limit"`
	Offset      int                `json:"offset"`
}

type MarkReadResponse struct {
	ID     uuid.UUID  `json:"id"`
	ReadAt *time.Time `json:"read_at"`
}

type ReadAllResponse struct {
	UpdatedCount int64 `json:"updated_count"`
}

type ListFilter struct {
	UnreadOnly bool
	Limit      int
	Offset     int
}

type ErrorResponse struct {
	Error string `json:"error"`
}