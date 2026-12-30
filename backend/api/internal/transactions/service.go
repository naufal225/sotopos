package transactions

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
	maxCheckoutItems = 100
	maxItemQuantity  = 1000
	maxQueryLength   = 100
)

type checkoutItemIntent struct {
	ProductID uuid.UUID
	Quantity  int32
}

type checkoutIntent struct {
	ID               uuid.UUID
	OrderType        string
	Items            []checkoutItemIntent
	DiscountPresetID *uuid.UUID
	PaymentMethod    string
	ReceivedAmount   int64
	WifiSSID         string
	Latitude         *float64
	Longitude        *float64
	LocationStatus   string
}

type computedLine struct {
	Product   sqlcgen.ListProductsForCheckoutRow
	Quantity  int32
	LineTotal int64
}

type Service interface {
	Checkout(ctx context.Context, actor middleware.AuthContext, req CheckoutRequest, clientIP string) (CheckoutResult, error)
	List(ctx context.Context, actor middleware.AuthContext, filter ListFilter) (TransactionListResponse, error)
	Get(ctx context.Context, actor middleware.AuthContext, id uuid.UUID) (Transaction, error)
	RequestVoid(ctx context.Context, actor middleware.AuthContext, txID uuid.UUID, req CreateVoidRequest, clientIP string) (VoidActionResponse, error)
	ListVoidRequests(ctx context.Context, actor middleware.AuthContext, filter VoidListFilter) (VoidRequestListResponse, error)
	GetVoidRequest(ctx context.Context, actor middleware.AuthContext, id uuid.UUID) (VoidRequestDetail, error)
	ApproveVoidRequest(ctx context.Context, actor middleware.AuthContext, id uuid.UUID, req ReviewVoidRequest, clientIP string) (VoidActionResponse, error)
	RejectVoidRequest(ctx context.Context, actor middleware.AuthContext, id uuid.UUID, req ReviewVoidRequest, clientIP string) (VoidActionResponse, error)
}

type service struct {
	pool    *pgxpool.Pool
	queries *sqlcgen.Queries
	now     func() time.Time
}

func NewService(pool *pgxpool.Pool) Service {
	var queries *sqlcgen.Queries
	if pool != nil {
		queries = sqlcgen.New(pool)
	}
	return &service{pool: pool, queries: queries, now: time.Now}
}

func (s *service) Checkout(
	ctx context.Context,
	actor middleware.AuthContext,
	req CheckoutRequest,
	clientIP string,
) (CheckoutResult, error) {
	intent, err := parseCheckoutRequest(req)
	if err != nil {
		return CheckoutResult{}, err
	}
	if actor.Role != platform.RoleCashier {
		return CheckoutResult{}, ErrForbidden
	}
	if actor.UserID == uuid.Nil || actor.TenantID == nil || *actor.TenantID == uuid.Nil ||
		actor.OutletID == nil || *actor.OutletID == uuid.Nil ||
		actor.DeviceID == nil || *actor.DeviceID == uuid.Nil {
		return CheckoutResult{}, ErrUnauthorized
	}
	if s.pool == nil || s.queries == nil {
		return CheckoutResult{}, errors.New("database is not configured")
	}
	tenantID := *actor.TenantID

	_, err = s.loadTransaction(ctx, s.queries, tenantID, intent.ID)
	if err == nil {
		return s.resolveExisting(ctx, actor, intent)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return CheckoutResult{}, fmt.Errorf("begin checkout tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	device, err := qtx.GetDeviceByID(ctx, *actor.DeviceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CheckoutResult{}, ErrDeviceInactive
		}
		return CheckoutResult{}, fmt.Errorf("get device by id: %w", err)
	}
	if !device.IsActive || device.RevokedAt != nil ||
		device.CashierUserID != actor.UserID ||
		device.TenantID != tenantID ||
		device.OutletID != *actor.OutletID {
		return CheckoutResult{}, ErrDeviceInactive
	}

	productIDs := make([]uuid.UUID, 0, len(intent.Items))
	for _, item := range intent.Items {
		productIDs = append(productIDs, item.ProductID)
	}
	productRows, err := qtx.ListProductsForCheckout(ctx, sqlcgen.ListProductsForCheckoutParams{
		TenantID:   tenantID,
		ProductIds: productIDs,
	})
	if err != nil {
		return CheckoutResult{}, fmt.Errorf("list products for checkout: %w", err)
	}
	if len(productRows) != len(productIDs) {
		return CheckoutResult{}, validationError("one or more products are unavailable")
	}
	productsByID := make(map[uuid.UUID]sqlcgen.ListProductsForCheckoutRow, len(productRows))
	for _, row := range productRows {
		productsByID[row.ID] = row
	}

	lines := make([]computedLine, 0, len(intent.Items))
	var grossAmount int64
	for _, item := range intent.Items {
		product, ok := productsByID[item.ProductID]
		if !ok {
			return CheckoutResult{}, validationError("one or more products are unavailable")
		}
		lineTotal, err := multiplyAmount(product.Price, int64(item.Quantity))
		if err != nil {
			return CheckoutResult{}, validationError("transaction amount is too large")
		}
		grossAmount, err = addAmount(grossAmount, lineTotal)
		if err != nil {
			return CheckoutResult{}, validationError("transaction amount is too large")
		}
		lines = append(lines, computedLine{
			Product:   product,
			Quantity:  item.Quantity,
			LineTotal: lineTotal,
		})
	}

	var discountName string
	discountAmount := int64(0)
	if intent.DiscountPresetID != nil {
		preset, err := qtx.GetDiscountPresetForCheckout(ctx, sqlcgen.GetDiscountPresetForCheckoutParams{
			ID:       *intent.DiscountPresetID,
			TenantID: tenantID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return CheckoutResult{}, validationError("discount_preset_id is invalid or inactive")
			}
			return CheckoutResult{}, fmt.Errorf("get discount preset: %w", err)
		}
		discountAmount, err = computeDiscount(grossAmount, preset.DiscountType, preset.Value)
		if err != nil {
			return CheckoutResult{}, err
		}
		discountName = preset.Name
	}
	netAmount := grossAmount - discountAmount
	if intent.ReceivedAmount < netAmount {
		return CheckoutResult{}, validationError("received_amount must be greater than or equal to net_amount")
	}
	changeAmount := intent.ReceivedAmount - netAmount

	now := s.now().UTC()
	discountPresetNull := uuid.NullUUID{}
	if intent.DiscountPresetID != nil {
		discountPresetNull = uuid.NullUUID{UUID: *intent.DiscountPresetID, Valid: true}
	}
	inserted, err := qtx.InsertTransactionIfAbsent(ctx, sqlcgen.InsertTransactionIfAbsentParams{
		ID:               intent.ID,
		TenantID:         tenantID,
		OutletID:         *actor.OutletID,
		CashierID:        actor.UserID,
		DeviceID:         *actor.DeviceID,
		ReceiptNumber:    receiptNumber(intent.ID),
		OrderType:        intent.OrderType,
		GrossAmount:      grossAmount,
		DiscountPresetID: discountPresetNull,
		DiscountName:     textValue(discountName),
		DiscountAmount:   discountAmount,
		NetAmount:        netAmount,
		CreatedAtDevice:  pgtype.Timestamptz{Time: now, Valid: true},
		DeviceName:       textValue(device.DeviceName),
		CreatedIpDevice:  ipText(clientIP),
		WifiSsid:         textValue(intent.WifiSSID),
		Latitude:         floatValue(intent.Latitude),
		Longitude:        floatValue(intent.Longitude),
		LocationStatus:   intent.LocationStatus,
	})
	if err != nil {
		return CheckoutResult{}, fmt.Errorf("insert transaction: %w", err)
	}
	if inserted == 0 {
		if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			return CheckoutResult{}, fmt.Errorf("rollback checkout tx: %w", err)
		}
		return s.resolveExisting(ctx, actor, intent)
	}

	for _, line := range lines {
		itemID, err := newUUIDv7()
		if err != nil {
			return CheckoutResult{}, err
		}
		if err := qtx.InsertTransactionItem(ctx, sqlcgen.InsertTransactionItemParams{
			ID:            itemID,
			TransactionID: intent.ID,
			ProductID:     uuid.NullUUID{UUID: line.Product.ID, Valid: true},
			ProductName:   line.Product.Name,
			CategoryName:  line.Product.CategoryName,
			UnitPrice:     line.Product.Price,
			Quantity:      line.Quantity,
			LineTotal:     line.LineTotal,
		}); err != nil {
			return CheckoutResult{}, fmt.Errorf("insert transaction item: %w", err)
		}
	}

	paymentID, err := newUUIDv7()
	if err != nil {
		return CheckoutResult{}, err
	}
	if err := qtx.InsertPayment(ctx, sqlcgen.InsertPaymentParams{
		ID:             paymentID,
		TenantID:       tenantID,
		TransactionID:  intent.ID,
		Method:         intent.PaymentMethod,
		Amount:         netAmount,
		ReceivedAmount: intent.ReceivedAmount,
		ChangeAmount:   changeAmount,
	}); err != nil {
		return CheckoutResult{}, fmt.Errorf("insert payment: %w", err)
	}

	if err := platform.InsertAudit(ctx, qtx, platform.AuditEvent{
		TenantID:        &tenantID,
		OutletID:        actor.OutletID,
		ActorUserID:     &actor.UserID,
		DeviceID:        actor.DeviceID,
		DeviceName:      device.DeviceName,
		Action:          "TRANSACTION_CREATED",
		EntityType:      "transaction",
		EntityID:        &intent.ID,
		ClientIP:        clientIP,
		DeviceIP:        clientIP,
		WifiSSID:        intent.WifiSSID,
		Latitude:        intent.Latitude,
		Longitude:       intent.Longitude,
		LocationStatus:  intent.LocationStatus,
		CreatedAtDevice: &now,
	}); err != nil {
		return CheckoutResult{}, err
	}

	created, err := s.loadTransaction(ctx, qtx, tenantID, intent.ID)
	if err != nil {
		return CheckoutResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CheckoutResult{}, fmt.Errorf("commit checkout tx: %w", err)
	}
	return CheckoutResult{Transaction: created}, nil
}

func (s *service) List(
	ctx context.Context,
	actor middleware.AuthContext,
	filter ListFilter,
) (TransactionListResponse, error) {
	if err := ctx.Err(); err != nil {
		return TransactionListResponse{}, err
	}
	if actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return TransactionListResponse{}, ErrForbidden
	}
	if actor.Role != platform.RoleCashier && actor.Role != platform.RoleOwner {
		return TransactionListResponse{}, ErrForbidden
	}
	if actor.Role == platform.RoleCashier && actor.UserID == uuid.Nil {
		return TransactionListResponse{}, ErrUnauthorized
	}

	limit := filter.Limit
	if limit == 0 {
		limit = defaultListLimit
	}
	if limit < 1 || limit > maxListLimit {
		return TransactionListResponse{}, validationError(fmt.Sprintf("limit must be between 1 and %d", maxListLimit))
	}

	status := strings.ToUpper(strings.TrimSpace(filter.Status))
	if status != "" && status != "COMPLETED" && status != "VOID_PENDING" && status != "VOID" {
		return TransactionListResponse{}, validationError("status is invalid")
	}
	method := strings.ToUpper(strings.TrimSpace(filter.Method))
	if method != "" && method != "CASH" && method != "QRIS" {
		return TransactionListResponse{}, validationError("method is invalid")
	}
	offlineFlag := strings.ToUpper(strings.TrimSpace(filter.OfflineFlag))
	if offlineFlag != "" && offlineFlag != "NONE" && offlineFlag != "AFTER_DEACTIVATION" {
		return TransactionListResponse{}, validationError("offline_flag is invalid")
	}
	query := strings.TrimSpace(filter.Query)
	if len(query) > maxQueryLength {
		return TransactionListResponse{}, validationError(fmt.Sprintf("q must not exceed %d characters", maxQueryLength))
	}
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return TransactionListResponse{}, validationError("from must not be after to")
	}

	params := sqlcgen.ListTransactionsParams{
		TenantID:    *actor.TenantID,
		Status:      textValue(status),
		OfflineFlag: textValue(offlineFlag),
		Method:      textValue(method),
		FromTime:    utcTimePointer(filter.From),
		ToTime:      utcTimePointer(filter.To),
		Q:           textValue(query),
		LimitCount:  int32(limit + 1),
	}
	if actor.Role == platform.RoleCashier {
		params.CashierID = uuid.NullUUID{UUID: actor.UserID, Valid: true}
	} else if filter.CashierID != nil && *filter.CashierID != uuid.Nil {
		params.CashierID = uuid.NullUUID{UUID: *filter.CashierID, Valid: true}
	}
	if filter.OutletID != nil && *filter.OutletID != uuid.Nil {
		params.OutletID = uuid.NullUUID{UUID: *filter.OutletID, Valid: true}
	}
	if filter.Cursor != nil {
		if filter.Cursor.ID == uuid.Nil {
			return TransactionListResponse{}, validationError("cursor is invalid")
		}
		cursorTime := filter.Cursor.Time.UTC()
		params.CursorTime = &cursorTime
		params.CursorID = uuid.NullUUID{UUID: filter.Cursor.ID, Valid: true}
	}
	if s.queries == nil {
		return TransactionListResponse{}, errors.New("database is not configured")
	}

	rows, err := s.queries.ListTransactions(ctx, params)
	if err != nil {
		return TransactionListResponse{}, fmt.Errorf("list transactions: %w", err)
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]TransactionListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, TransactionListItem{
			ID:               row.ID,
			OutletID:         row.OutletID,
			CashierID:        row.CashierID,
			DeviceID:         row.DeviceID,
			ReceiptNumber:    row.ReceiptNumber,
			OrderType:        row.OrderType,
			Status:           row.Status,
			GrossAmount:      row.GrossAmount,
			DiscountAmount:   row.DiscountAmount,
			NetAmount:        row.NetAmount,
			Origin:           row.Origin,
			OfflineFlag:      row.OfflineFlag,
			CreatedAtDevice:  timestampValue(row.CreatedAtDevice),
			ReceivedAtServer: timestampValue(row.ReceivedAtServer),
		})
	}
	nextCursor := ""
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextCursor = encodeCursor(timestampValue(last.CreatedAtDevice), last.ID)
	}
	return TransactionListResponse{Items: items, NextCursor: nextCursor}, nil
}

func (s *service) Get(ctx context.Context, actor middleware.AuthContext, id uuid.UUID) (Transaction, error) {
	if actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return Transaction{}, ErrForbidden
	}
	if actor.Role != platform.RoleCashier && actor.Role != platform.RoleOwner {
		return Transaction{}, ErrForbidden
	}
	if actor.Role == platform.RoleCashier && actor.UserID == uuid.Nil {
		return Transaction{}, ErrUnauthorized
	}
	if id == uuid.Nil {
		return Transaction{}, validationError("transaction id is invalid")
	}
	if s.queries == nil {
		return Transaction{}, errors.New("database is not configured")
	}
	detail, err := s.loadTransaction(ctx, s.queries, *actor.TenantID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Transaction{}, ErrNotFound
		}
		return Transaction{}, err
	}
	if actor.Role == platform.RoleCashier && detail.CashierID != actor.UserID {
		return Transaction{}, ErrNotFound
	}
	return detail, nil
}



func (s *service) resolveExisting(
	ctx context.Context,
	actor middleware.AuthContext,
	intent checkoutIntent,
) (CheckoutResult, error) {
	if s.queries == nil {
		return CheckoutResult{}, errors.New("database is not configured")
	}
	existing, err := s.loadTransaction(ctx, s.queries, *actor.TenantID, intent.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CheckoutResult{}, ErrIdempotencyConflict
		}
		return CheckoutResult{}, err
	}
	if conflict := compareIntent(actor, intent, existing); conflict != nil {
		return CheckoutResult{}, conflict
	}
	return CheckoutResult{Transaction: existing, Replayed: true}, nil
}

func (s *service) loadTransaction(
	ctx context.Context,
	q *sqlcgen.Queries,
	tenantID uuid.UUID,
	id uuid.UUID,
) (Transaction, error) {
	row, err := q.GetTransactionDetail(ctx, sqlcgen.GetTransactionDetailParams{ID: id, TenantID: tenantID})
	if err != nil {
		return Transaction{}, fmt.Errorf("get transaction detail: %w", err)
	}
	itemRows, err := q.ListTransactionItemsByTransactionID(ctx, sqlcgen.ListTransactionItemsByTransactionIDParams{
		TransactionID: id,
		TenantID:      tenantID,
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("list transaction items: %w", err)
	}
	paymentRows, err := q.ListPaymentsByTransactionID(ctx, sqlcgen.ListPaymentsByTransactionIDParams{
		TransactionID: id,
		TenantID:      tenantID,
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("list transaction payments: %w", err)
	}
	voidRows, err := q.ListVoidRequestsByTransactionID(ctx, sqlcgen.ListVoidRequestsByTransactionIDParams{
		TransactionID: id,
		TenantID:      tenantID,
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("list transaction void requests: %w", err)
	}

	items := make([]TransactionItem, 0, len(itemRows))
	for _, item := range itemRows {
		items = append(items, TransactionItem{
			ID:           item.ID,
			ProductID:    nullUUIDPointer(item.ProductID),
			ProductName:  item.ProductName,
			CategoryName: item.CategoryName,
			UnitPrice:    item.UnitPrice,
			Quantity:     item.Quantity,
			LineTotal:    item.LineTotal,
		})
	}
	payments := make([]Payment, 0, len(paymentRows))
	for _, payment := range paymentRows {
		payments = append(payments, Payment{
			ID:             payment.ID,
			Method:         payment.Method,
			Amount:         payment.Amount,
			ReceivedAmount: payment.ReceivedAmount,
			ChangeAmount:   payment.ChangeAmount,
			Status:         payment.Status,
			PaidAt:         timePointerUTC(payment.PaidAt),
		})
	}
	voidRequests := make([]VoidRequest, 0, len(voidRows))
	for _, request := range voidRows {
		voidRequests = append(voidRequests, VoidRequest{
			ID:          request.ID,
			Status:      request.Status,
			Reason:      request.Reason,
			RequestedAt: timestampValue(request.RequestedAt),
			ReviewNote:  request.ReviewNote,
			ReviewedAt:  timePointerUTC(request.ReviewedAt),
		})
	}

	return Transaction{
		ID:               row.ID,
		OutletID:         row.OutletID,
		CashierID:        row.CashierID,
		DeviceID:         row.DeviceID,
		ReceiptNumber:    row.ReceiptNumber,
		OrderType:        row.OrderType,
		Status:           row.Status,
		GrossAmount:      row.GrossAmount,
		DiscountPresetID: nullUUIDPointer(row.DiscountPresetID),
		DiscountName:     row.DiscountName,
		DiscountAmount:   row.DiscountAmount,
		NetAmount:        row.NetAmount,
		Origin:           row.Origin,
		OfflineFlag:      row.OfflineFlag,
		CreatedAtDevice:  timestampValue(row.CreatedAtDevice),
		ReceivedAtServer: timestampValue(row.ReceivedAtServer),
		DeviceName:       row.DeviceName,
		CreatedIPDevice:  row.CreatedIpDevice,
		SyncRequestIP:    row.SyncRequestIp,
		WifiSSID:         row.WifiSsid,
		Latitude:         floatPointer(row.Latitude),
		Longitude:        floatPointer(row.Longitude),
		LocationStatus:   row.LocationStatus,
		CreatedAt:        timestampValue(row.CreatedAt),
		UpdatedAt:        timestampValue(row.UpdatedAt),
		Items:            items,
		Payments:         payments,
		VoidRequests:     voidRequests,
	}, nil
}

func compareIntent(actor middleware.AuthContext, intent checkoutIntent, existing Transaction) error {
	if existing.CashierID != actor.UserID ||
		existing.OutletID != *actor.OutletID ||
		existing.DeviceID != *actor.DeviceID ||
		existing.OrderType != intent.OrderType ||
		!sameUUIDPointer(existing.DiscountPresetID, intent.DiscountPresetID) {
		return ErrIdempotencyConflict
	}
	if len(existing.Items) != len(intent.Items) {
		return ErrIdempotencyConflict
	}
	storedQuantities := make(map[uuid.UUID]int32, len(existing.Items))
	for _, item := range existing.Items {
		if item.ProductID == nil || *item.ProductID == uuid.Nil {
			return ErrIdempotencyConflict
		}
		if _, duplicate := storedQuantities[*item.ProductID]; duplicate {
			return ErrIdempotencyConflict
		}
		storedQuantities[*item.ProductID] = item.Quantity
	}
	for _, item := range intent.Items {
		quantity, ok := storedQuantities[item.ProductID]
		if !ok || quantity != item.Quantity {
			return ErrIdempotencyConflict
		}
	}
	if len(existing.Payments) != 1 {
		return ErrIdempotencyConflict
	}
	payment := existing.Payments[0]
	if payment.Method != intent.PaymentMethod ||
		payment.ReceivedAmount != intent.ReceivedAmount ||
		payment.Status != "PAID" {
		return ErrIdempotencyConflict
	}
	return nil
}

func parseCheckoutRequest(req CheckoutRequest) (checkoutIntent, error) {
	txID, err := uuid.Parse(strings.TrimSpace(req.ID))
	if err != nil || txID == uuid.Nil {
		return checkoutIntent{}, validationError("id must be a valid UUIDv7")
	}
	if txID.Version() != 7 {
		return checkoutIntent{}, validationError("id must be a UUIDv7")
	}
	orderType := strings.ToUpper(strings.TrimSpace(req.OrderType))
	if orderType != "DINE_IN" && orderType != "TAKEAWAY" {
		return checkoutIntent{}, validationError("order_type must be DINE_IN or TAKEAWAY")
	}
	if len(req.Items) == 0 {
		return checkoutIntent{}, validationError("items must contain at least one item")
	}
	if len(req.Items) > maxCheckoutItems {
		return checkoutIntent{}, validationError(fmt.Sprintf("items must not contain more than %d entries", maxCheckoutItems))
	}

	items := make([]checkoutItemIntent, 0, len(req.Items))
	seen := make(map[uuid.UUID]struct{}, len(req.Items))
	for _, rawItem := range req.Items {
		productID, err := uuid.Parse(strings.TrimSpace(rawItem.ProductID))
		if err != nil || productID == uuid.Nil {
			return checkoutIntent{}, validationError("items.product_id must be a valid UUID")
		}
		if _, duplicate := seen[productID]; duplicate {
			return checkoutIntent{}, validationError("items must not contain duplicate product_id")
		}
		seen[productID] = struct{}{}
		if rawItem.Quantity < 1 || rawItem.Quantity > maxItemQuantity {
			return checkoutIntent{}, validationError(fmt.Sprintf("items.quantity must be between 1 and %d", maxItemQuantity))
		}
		items = append(items, checkoutItemIntent{
			ProductID: productID,
			Quantity:  int32(rawItem.Quantity),
		})
	}

	var discountPresetID *uuid.UUID
	if req.DiscountPresetID != nil {
		id, err := uuid.Parse(strings.TrimSpace(*req.DiscountPresetID))
		if err != nil || id == uuid.Nil {
			return checkoutIntent{}, validationError("discount_preset_id must be a valid UUID")
		}
		discountPresetID = &id
	}

	method := strings.ToUpper(strings.TrimSpace(req.Payment.Method))
	if method != "CASH" {
		return checkoutIntent{}, validationError("payment.method must be CASH")
	}
	if req.Payment.ReceivedAmount == nil {
		return checkoutIntent{}, validationError("payment.received_amount is required")
	}
	if *req.Payment.ReceivedAmount < 0 {
		return checkoutIntent{}, validationError("payment.received_amount must not be negative")
	}

	intent := checkoutIntent{
		ID:               txID,
		OrderType:        orderType,
		Items:            items,
		DiscountPresetID: discountPresetID,
		PaymentMethod:    method,
		ReceivedAmount:   *req.Payment.ReceivedAmount,
		LocationStatus:   "UNAVAILABLE",
	}
	if req.Context != nil {
		wifiSSID := req.Context.WifiSSID
		if len(wifiSSID) > 128 {
			return checkoutIntent{}, validationError("context.wifi_ssid must not exceed 128 characters")
		}
		if (req.Context.Latitude == nil) != (req.Context.Longitude == nil) {
			return checkoutIntent{}, validationError("context latitude and longitude must be provided together")
		}
		status := strings.ToUpper(strings.TrimSpace(req.Context.LocationStatus))
		if status != "" && status != "AVAILABLE" && status != "DENIED" && status != "UNAVAILABLE" {
			return checkoutIntent{}, validationError("context.location_status is invalid")
		}
		if req.Context.Latitude != nil {
			lat, lng := *req.Context.Latitude, *req.Context.Longitude
			if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lng) || math.IsInf(lng, 0) {
				return checkoutIntent{}, validationError("context latitude and longitude must be finite numbers")
			}
			if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
				return checkoutIntent{}, validationError("context latitude or longitude is out of range")
			}
			if status == "" {
				status = "AVAILABLE"
			}
			if status != "AVAILABLE" {
				return checkoutIntent{}, validationError("context.location_status must be AVAILABLE when coordinates are provided")
			}
		}
		if status == "" {
			status = "UNAVAILABLE"
		}
		intent.WifiSSID = wifiSSID
		intent.Latitude = req.Context.Latitude
		intent.Longitude = req.Context.Longitude
		intent.LocationStatus = status
	}
	return intent, nil
}

func multiplyAmount(price, quantity int64) (int64, error) {
	if price < 0 || quantity < 1 {
		return 0, errors.New("invalid money operands")
	}
	if price > math.MaxInt64/quantity {
		return 0, errors.New("money overflow")
	}
	return price * quantity, nil
}

func addAmount(a, b int64) (int64, error) {
	if a < 0 || b < 0 || a > math.MaxInt64-b {
		return 0, errors.New("money overflow")
	}
	return a + b, nil
}

func computeDiscount(gross int64, discountType string, value int64) (int64, error) {
	if gross < 0 || value <= 0 {
		return 0, errors.New("invalid discount preset")
	}
	var discount int64
	switch strings.ToUpper(strings.TrimSpace(discountType)) {
	case "PERCENT":
		if value > 100 {
			return 0, errors.New("invalid discount preset")
		}
		discount = (gross/100)*value + ((gross%100)*value)/100
	case "FIXED":
		if value > gross {
			discount = gross
		} else {
			discount = value
		}
	default:
		return 0, errors.New("invalid discount preset")
	}
	if discount < 0 {
		return 0, errors.New("invalid discount preset")
	}
	if discount > gross {
		discount = gross
	}
	return discount, nil
}

func receiptNumber(id uuid.UUID) string {
	return "TRX-" + strings.ToUpper(strings.ReplaceAll(id.String(), "-", ""))
}

func encodeCursor(createdAt time.Time, id uuid.UUID) string {
	payload := strconv.FormatInt(createdAt.UTC().UnixMicro(), 10) + ":" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func decodeCursor(raw string) (*Cursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, errors.New("invalid cursor")
	}
	parts := strings.Split(string(decoded), ":")
	if len(parts) != 2 {
		return nil, errors.New("invalid cursor")
	}
	micros, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return nil, errors.New("invalid cursor")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil || id == uuid.Nil {
		return nil, errors.New("invalid cursor")
	}
	return &Cursor{Time: time.UnixMicro(micros).UTC(), ID: id}, nil
}

func newUUIDv7() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate uuid v7: %w", err)
	}
	return id, nil
}

func textValue(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func ipText(raw string) pgtype.Text {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: addr.Unmap().String(), Valid: true}
}

func floatValue(value *float64) pgtype.Float8 {
	if value == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *value, Valid: true}
}

func floatPointer(value pgtype.Float8) *float64 {
	if !value.Valid {
		return nil
	}
	copied := value.Float64
	return &copied
}

func nullUUIDPointer(value uuid.NullUUID) *uuid.UUID {
	if !value.Valid || value.UUID == uuid.Nil {
		return nil
	}
	copied := value.UUID
	return &copied
}

func sameUUIDPointer(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func timestampValue(value pgtype.Timestamptz) time.Time {
	if !value.Valid {
		return time.Time{}
	}
	return value.Time.UTC()
}

func timePointerUTC(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := value.UTC()
	return &copied
}

func utcTimePointer(value *time.Time) *time.Time {
	return timePointerUTC(value)
}
