package transactions

import (
	"time"

	"github.com/google/uuid"
)

type CheckoutItemRequest struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

type CheckoutPaymentRequest struct {
	Method         string `json:"method"`
	ReceivedAmount *int64 `json:"received_amount"`
}

type CheckoutContext struct {
	WifiSSID       string   `json:"wifi_ssid"`
	Latitude       *float64 `json:"latitude"`
	Longitude      *float64 `json:"longitude"`
	LocationStatus string   `json:"location_status"`
}

type CheckoutRequest struct {
	ID               string                 `json:"id"`
	OrderType        string                 `json:"order_type"`
	Items            []CheckoutItemRequest  `json:"items"`
	DiscountPresetID *string                `json:"discount_preset_id"`
	Payment          CheckoutPaymentRequest `json:"payment"`
	Context          *CheckoutContext       `json:"context"`
}

type TransactionItem struct {
	ID           uuid.UUID  `json:"id"`
	ProductID    *uuid.UUID `json:"product_id"`
	ProductName  string     `json:"product_name"`
	CategoryName string     `json:"category_name"`
	UnitPrice    int64      `json:"unit_price"`
	Quantity     int32      `json:"quantity"`
	LineTotal    int64      `json:"line_total"`
}

type Payment struct {
	ID             uuid.UUID  `json:"id"`
	Method         string     `json:"method"`
	Amount         int64      `json:"amount"`
	ReceivedAmount int64      `json:"received_amount"`
	ChangeAmount   int64      `json:"change_amount"`
	Status         string     `json:"status"`
	PaidAt         *time.Time `json:"paid_at"`
}

type VoidRequest struct {
	ID          uuid.UUID  `json:"id"`
	Status      string     `json:"status"`
	Reason      string     `json:"reason"`
	RequestedAt time.Time  `json:"requested_at"`
	ReviewNote  string     `json:"review_note"`
	ReviewedAt  *time.Time `json:"reviewed_at"`
}

type Transaction struct {
	ID               uuid.UUID         `json:"id"`
	OutletID         uuid.UUID         `json:"outlet_id"`
	CashierID        uuid.UUID         `json:"cashier_id"`
	DeviceID         uuid.UUID         `json:"device_id"`
	ReceiptNumber    string            `json:"receipt_number"`
	OrderType        string            `json:"order_type"`
	Status           string            `json:"status"`
	GrossAmount      int64             `json:"gross_amount"`
	DiscountPresetID *uuid.UUID        `json:"discount_preset_id"`
	DiscountName     string            `json:"discount_name"`
	DiscountAmount   int64             `json:"discount_amount"`
	NetAmount        int64             `json:"net_amount"`
	Origin           string            `json:"origin"`
	OfflineFlag      string            `json:"offline_flag"`
	CreatedAtDevice  time.Time         `json:"created_at_device"`
	ReceivedAtServer time.Time         `json:"received_at_server"`
	DeviceName       string            `json:"device_name"`
	CreatedIPDevice  string            `json:"created_ip_device"`
	SyncRequestIP    string            `json:"sync_request_ip"`
	WifiSSID         string            `json:"wifi_ssid"`
	Latitude         *float64          `json:"latitude"`
	Longitude        *float64          `json:"longitude"`
	LocationStatus   string            `json:"location_status"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
	Items            []TransactionItem `json:"items"`
	Payments         []Payment         `json:"payments"`
	VoidRequests     []VoidRequest     `json:"void_requests"`
}

type TransactionListItem struct {
	ID               uuid.UUID `json:"id"`
	OutletID         uuid.UUID `json:"outlet_id"`
	CashierID        uuid.UUID `json:"cashier_id"`
	DeviceID         uuid.UUID `json:"device_id"`
	ReceiptNumber    string    `json:"receipt_number"`
	OrderType        string    `json:"order_type"`
	Status           string    `json:"status"`
	GrossAmount      int64     `json:"gross_amount"`
	DiscountAmount   int64     `json:"discount_amount"`
	NetAmount        int64     `json:"net_amount"`
	Origin           string    `json:"origin"`
	OfflineFlag      string    `json:"offline_flag"`
	CreatedAtDevice  time.Time `json:"created_at_device"`
	ReceivedAtServer time.Time `json:"received_at_server"`
}

type TransactionListResponse struct {
	Items      []TransactionListItem `json:"items"`
	NextCursor string                `json:"next_cursor,omitempty"`
}

type CheckoutResult struct {
	Transaction Transaction `json:"transaction"`
	Replayed    bool        `json:"replayed"`
}

type ListFilter struct {
	CashierID   *uuid.UUID
	OutletID    *uuid.UUID
	Status      string
	Method      string
	OfflineFlag string
	Query       string
	From        *time.Time
	To          *time.Time
	Limit       int
	Cursor      *Cursor
}

type Cursor struct {
	Time time.Time
	ID   uuid.UUID
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type CreateVoidRequest struct {
	Reason string `json:"reason"`
}

type ReviewVoidRequest struct {
	ReviewNote string `json:"review_note"`
}

type VoidRequestListItem struct {
	ID                uuid.UUID  `json:"id"`
	OutletID          uuid.UUID  `json:"outlet_id"`
	TransactionID     uuid.UUID  `json:"transaction_id"`
	ReceiptNumber     string     `json:"receipt_number"`
	NetAmount         int64      `json:"net_amount"`
	TransactionStatus string     `json:"transaction_status"`
	RequestedBy       uuid.UUID  `json:"requested_by"`
	RequestedByName   string     `json:"requested_by_name"`
	Reason            string     `json:"reason"`
	Status            string     `json:"status"`
	ReviewedBy        *uuid.UUID `json:"reviewed_by"`
	ReviewNote        string     `json:"review_note"`
	RequestedAt       time.Time  `json:"requested_at"`
	ReviewedAt        *time.Time `json:"reviewed_at"`
}

type VoidRequestListResponse struct {
	Items  []VoidRequestListItem `json:"items"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

type VoidRequestDetail struct {
	ID                uuid.UUID  `json:"id"`
	OutletID          uuid.UUID  `json:"outlet_id"`
	TransactionID     uuid.UUID  `json:"transaction_id"`
	ReceiptNumber     string     `json:"receipt_number"`
	OrderType         string     `json:"order_type"`
	GrossAmount       int64      `json:"gross_amount"`
	DiscountAmount    int64      `json:"discount_amount"`
	NetAmount         int64      `json:"net_amount"`
	TransactionStatus string     `json:"transaction_status"`
	CreatedAtDevice   time.Time  `json:"created_at_device"`
	DeviceName        string     `json:"device_name"`
	RequestedBy       uuid.UUID  `json:"requested_by"`
	RequestedByName   string     `json:"requested_by_name"`
	Reason            string     `json:"reason"`
	Status            string     `json:"status"`
	ReviewedBy        *uuid.UUID `json:"reviewed_by"`
	ReviewNote        string     `json:"review_note"`
	RequestedAt       time.Time  `json:"requested_at"`
	ReviewedAt        *time.Time `json:"reviewed_at"`
}

type VoidListFilter struct {
	Status string
	Limit  int
	Offset int
}

type VoidActionResponse struct {
	ID                uuid.UUID  `json:"id"`
	TransactionID     uuid.UUID  `json:"transaction_id"`
	Status            string     `json:"status"`
	TransactionStatus string     `json:"transaction_status"`
	ReviewedBy        *uuid.UUID `json:"reviewed_by,omitempty"`
	ReviewNote        string     `json:"review_note,omitempty"`
	ReviewedAt        *time.Time `json:"reviewed_at,omitempty"`
}