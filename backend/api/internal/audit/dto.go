package audit

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AuditLogListItem struct {
	ID               uuid.UUID  `json:"id"`
	OutletID         *uuid.UUID `json:"outlet_id"`
	ActorUserID      *uuid.UUID `json:"actor_user_id"`
	DeviceID         *uuid.UUID `json:"device_id"`
	DeviceName       string     `json:"device_name"`
	Action           string     `json:"action"`
	EntityType       string     `json:"entity_type"`
	EntityID         *uuid.UUID `json:"entity_id"`
	Reason           string     `json:"reason"`
	ClientIP         string     `json:"client_ip"`
	Origin           string     `json:"origin"`
	CreatedAtDevice  *time.Time `json:"created_at_device"`
	ReceivedAtServer time.Time  `json:"received_at_server"`
}

type AuditLogListResponse struct {
	Items  []AuditLogListItem `json:"items"`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
}

type AuditLogDetail struct {
	ID               uuid.UUID       `json:"id"`
	OutletID         *uuid.UUID      `json:"outlet_id"`
	ActorUserID      *uuid.UUID      `json:"actor_user_id"`
	DeviceID         *uuid.UUID      `json:"device_id"`
	DeviceName       string          `json:"device_name"`
	Action           string          `json:"action"`
	EntityType       string          `json:"entity_type"`
	EntityID         *uuid.UUID      `json:"entity_id"`
	BeforeData       json.RawMessage `json:"before_data,omitempty"`
	AfterData        json.RawMessage `json:"after_data,omitempty"`
	Reason           string          `json:"reason"`
	ClientIP         string          `json:"client_ip"`
	DeviceIP         string          `json:"device_ip"`
	WifiSSID         string          `json:"wifi_ssid"`
	Latitude         *float64        `json:"latitude"`
	Longitude        *float64        `json:"longitude"`
	LocationStatus   string          `json:"location_status"`
	Origin           string          `json:"origin"`
	CorrelationID    *uuid.UUID      `json:"correlation_id"`
	CreatedAtDevice  *time.Time      `json:"created_at_device"`
	ReceivedAtServer time.Time       `json:"received_at_server"`
}

type ListFilter struct {
	Action     string
	ActorID    *uuid.UUID
	DeviceID   *uuid.UUID
	EntityType string
	Origin     string
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
}

type ErrorResponse struct {
	Error string `json:"error"`
}