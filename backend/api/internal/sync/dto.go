package sync

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type SyncPushRequest struct {
	BatchID      uuid.UUID              `json:"batch_id" binding:"required"` // UUIDv7 dari client
	DeviceName   string                 `json:"device_name" binding:"omitempty,max=150"`
	WifiSSID     *string                `json:"wifi_ssid" binding:"omitempty,max=128"`
	Transactions []SyncTransactionInput `json:"transactions" binding:"dive"`
	VoidRequests []SyncVoidRequestInput `json:"void_requests" binding:"dive"`
	AuditLogs    []SyncAuditLogInput    `json:"audit_logs" binding:"dive"`
}

type SyncTransactionInput struct {
	ID               uuid.UUID  `json:"id" binding:"required"` // UUIDv7 client
	ReceiptNumber    string     `json:"receipt_number" binding:"required,max=64"`
	OrderType        string     `json:"order_type" binding:"required,oneof=DINE_IN TAKEAWAY"`
	Status           string     `json:"status" binding:"required,oneof=COMPLETED"`
	GrossAmount      int64      `json:"gross_amount" binding:"min=0"`
	DiscountPresetID *uuid.UUID `json:"discount_preset_id"`
	DiscountName     *string    `json:"discount_name" binding:"omitempty,max=100"`
	DiscountAmount   int64      `json:"discount_amount" binding:"min=0"`
	NetAmount        int64      `json:"net_amount" binding:"min=0"`
	CreatedAtDevice  time.Time  `json:"created_at_device" binding:"required"` // UTC
	// Konteks audit best-effort saat checkout terjadi
	DeviceName      *string               `json:"device_name" binding:"omitempty,max=150"`
	CreatedIPDevice *string               `json:"created_ip_device" binding:"omitempty,ip"`
	WifiSSID        *string               `json:"wifi_ssid" binding:"omitempty,max=128"`
	Latitude        *float64              `json:"latitude"`
	Longitude       *float64              `json:"longitude"`
	LocationStatus  string                `json:"location_status" binding:"required,oneof=AVAILABLE DENIED UNAVAILABLE"`
	CorrelationID   *uuid.UUID            `json:"correlation_id"`
	Items           []SyncTransactionItem `json:"items" binding:"required,min=1,dive"`
	Payments        []SyncPaymentInput    `json:"payments" binding:"required,min=1,dive"`
}

type SyncTransactionItem struct {
	ID           uuid.UUID  `json:"id" binding:"required"` // UUIDv7 client
	ProductID    *uuid.UUID `json:"product_id"`
	ProductName  string     `json:"product_name" binding:"required,max=150"`  // snapshot
	CategoryName string     `json:"category_name" binding:"required,max=100"` // snapshot
	UnitPrice    int64      `json:"unit_price" binding:"min=0"`               // snapshot
	Quantity     int32      `json:"quantity" binding:"gt=0"`
	LineTotal    int64      `json:"line_total" binding:"min=0"`
}

type SyncPaymentInput struct {
	ID             uuid.UUID  `json:"id" binding:"required"`                // UUIDv7 client
	Method         string     `json:"method" binding:"required,oneof=CASH"` // QRIS wajib online
	Amount         int64      `json:"amount" binding:"min=0"`
	ReceivedAmount int64      `json:"received_amount" binding:"min=0"`
	ChangeAmount   int64      `json:"change_amount" binding:"min=0"`
	Status         string     `json:"status" binding:"required,oneof=PAID"`
	PaidAt         *time.Time `json:"paid_at"`
}

type SyncVoidRequestInput struct {
	ID            uuid.UUID `json:"id" binding:"required"`
	TransactionID uuid.UUID `json:"transaction_id" binding:"required"`
	Reason        string    `json:"reason" binding:"required,min=3"`
	RequestedAt   time.Time `json:"requested_at" binding:"required"`
}

type SyncAuditLogInput struct {
	ID              uuid.UUID       `json:"id" binding:"required"`
	Action          string          `json:"action" binding:"required,max=100"`
	EntityType      string          `json:"entity_type" binding:"required,max=64"`
	EntityID        *uuid.UUID      `json:"entity_id"`
	BeforeData      json.RawMessage `json:"before_data"`
	AfterData       json.RawMessage `json:"after_data"`
	Reason          *string         `json:"reason"`
	DeviceName      *string         `json:"device_name"`
	DeviceIP        *string         `json:"device_ip" binding:"omitempty,ip"`
	WifiSSID        *string         `json:"wifi_ssid"`
	Latitude        *float64        `json:"latitude"`
	Longitude       *float64        `json:"longitude"`
	LocationStatus  string          `json:"location_status" binding:"required,oneof=AVAILABLE DENIED UNAVAILABLE"`
	CorrelationID   *uuid.UUID      `json:"correlation_id"`
	CreatedAtDevice time.Time       `json:"created_at_device" binding:"required"`
}

type SyncPushResponse struct {
	BatchID          uuid.UUID       `json:"batch_id"`
	ReceivedAtServer time.Time       `json:"received_at_server"`
	SessionRevoked   bool            `json:"session_revoked"` // true jika kasir/tablet sudah dinonaktifkan
	Transactions     []SyncItemAck   `json:"transactions"`
	VoidRequests     []SyncItemAck   `json:"void_requests"`
	AuditLogs        []SyncItemAck   `json:"audit_logs"`
}

type SyncItemAck struct {
	ID      uuid.UUID `json:"id"`
	Status  string    `json:"status"`  // SYNCED | ALREADY_SYNCED | FLAGGED | FAILED
	Flag    string    `json:"flag,omitempty"`    // misalnya: AFTER_DEACTIVATION
	Error   string    `json:"error,omitempty"`   // pesan aman (tanpa SQL error)
}

type SyncPullRequest struct {
	LastSyncedAt *time.Time `json:"last_synced_at"` // nil saat initial pull
}

type SyncPullResponse struct {
	ServerTime      time.Time           `json:"server_time"` // cursor berikutnya untuk Android
	SessionRevoked  bool                `json:"session_revoked"`
	OfflineLimitDay int                 `json:"offline_limit_days"` // default: 7
	Categories      []PullCategoryDTO   `json:"categories"`
	Products        []PullProductDTO    `json:"products"`
	DiscountPresets []PullDiscountDTO   `json:"discount_presets"`
	VoidUpdates     []PullVoidUpdateDTO `json:"void_updates"` // status APPROVED/REJECTED dari Owner
}

type PullCategoryDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	SortOrder int32     `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PullProductDTO struct {
	ID         uuid.UUID `json:"id"`
	CategoryID uuid.UUID `json:"category_id"`
	SKU        *string   `json:"sku"`
	Name       string    `json:"name"`
	Price      int64     `json:"price"`
	ImageURL   *string   `json:"image_url"`
	IsActive   bool      `json:"is_active"`
	Version    int32     `json:"version"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type PullDiscountDTO struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	DiscountType string    `json:"discount_type"` // PERCENT | FIXED
	Value        int64     `json:"value"`
	IsActive     bool      `json:"is_active"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type PullVoidUpdateDTO struct {
	ID            uuid.UUID  `json:"id"`
	TransactionID uuid.UUID  `json:"transaction_id"`
	Status        string     `json:"status"` // PENDING | APPROVED | REJECTED
	ReviewNote    *string    `json:"review_note"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
}

type SyncStatusResponse struct {
	DeviceID         uuid.UUID  `json:"device_id"`
	DeviceName       string     `json:"device_name"`
	LastSyncedAt     *time.Time `json:"last_synced_at"`
	ServerTime       time.Time  `json:"server_time"`
	IsActive         bool       `json:"is_active"`
	OfflineLimitDays int        `json:"offline_limit_days"` // 7
	LastBatchSummary *BatchInfo `json:"last_batch_summary,omitempty"`
}

type BatchInfo struct {
	BatchID          uuid.UUID `json:"batch_id"`
	RecordCount      int32     `json:"record_count"`
	AcceptedCount    int32     `json:"accepted_count"`
	FlaggedCount     int32     `json:"flagged_count"`
	FailedCount      int32     `json:"failed_count"`
	ReceivedAtServer time.Time `json:"received_at_server"`
}