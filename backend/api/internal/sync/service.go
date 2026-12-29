package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/netip"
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
	OfflineLimitDays     = 7
	MaxBatchTransactions = 100
	MaxBatchVoidRequests = 100
	MaxBatchAuditLogs    = 200
	maxItemQuantity      = 1000

	ACKStatusSynced        = "SYNCED"
	ACKStatusAlreadySynced = "ALREADY_SYNCED"
	ACKStatusFlagged       = "FLAGGED"
	ACKStatusFailed        = "FAILED"

	OfflineFlagNone              = "NONE"
	OfflineFlagAfterDeactivation = "AFTER_DEACTIVATION"
)

type Service interface {
	Push(ctx context.Context, actor middleware.AuthContext, req SyncPushRequest, clientIP string) (SyncPushResponse, error)
	Pull(ctx context.Context, actor middleware.AuthContext, req SyncPullRequest) (SyncPullResponse, error)
	Status(ctx context.Context, actor middleware.AuthContext) (SyncStatusResponse, error)
}

type service struct {
	pool    *pgxpool.Pool
	queries *sqlcgen.Queries
	logger  *slog.Logger
	now     func() time.Time
}

func NewService(pool *pgxpool.Pool, logger *slog.Logger) Service {
	var queries *sqlcgen.Queries
	if pool != nil {
		queries = sqlcgen.New(pool)
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &service{
		pool:    pool,
		queries: queries,
		logger:  logger,
		now:     time.Now,
	}
}

func (s *service) Push(
	ctx context.Context,
	actor middleware.AuthContext,
	req SyncPushRequest,
	clientIP string,
) (SyncPushResponse, error) {
	if err := requireCashierContext(actor); err != nil {
		return SyncPushResponse{}, err
	}
	if s.pool == nil || s.queries == nil {
		return SyncPushResponse{}, errors.New("database is not configured")
	}
	if req.BatchID == uuid.Nil || req.BatchID.Version() != 7 {
		return SyncPushResponse{}, validationError("batch_id must be a valid UUIDv7")
	}
	if len(req.Transactions) > MaxBatchTransactions ||
		len(req.VoidRequests) > MaxBatchVoidRequests ||
		len(req.AuditLogs) > MaxBatchAuditLogs {
		return SyncPushResponse{}, ErrBatchTooLarge
	}

	tenantID := *actor.TenantID
	outletID := *actor.OutletID
	deviceID := *actor.DeviceID
	receivedAt := s.now().UTC()
	syncIP := normalizeIP(clientIP)

	cashier, err := s.queries.GetUserByID(ctx, actor.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SyncPushResponse{}, ErrUnauthorized
		}
		return SyncPushResponse{}, fmt.Errorf("get cashier by id: %w", err)
	}
	if !cashier.TenantID.Valid || cashier.TenantID.UUID != tenantID {
		return SyncPushResponse{}, ErrForbidden
	}

	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SyncPushResponse{}, ErrForbidden
		}
		return SyncPushResponse{}, fmt.Errorf("get device by id: %w", err)
	}
	if device.TenantID != tenantID || device.OutletID != outletID || device.CashierUserID != actor.UserID {
		return SyncPushResponse{}, ErrForbidden
	}

	sessionRevoked := !cashier.IsActive ||
		cashier.DeactivatedAt != nil ||
		!device.IsActive ||
		device.RevokedAt != nil

	resp := SyncPushResponse{
		BatchID:          req.BatchID,
		ReceivedAtServer: receivedAt,
		SessionRevoked:   sessionRevoked,
		Transactions:     make([]SyncItemAck, 0, len(req.Transactions)),
		VoidRequests:     make([]SyncItemAck, 0, len(req.VoidRequests)),
		AuditLogs:        make([]SyncItemAck, 0, len(req.AuditLogs)),
	}

	var acceptedCount, flaggedCount, failedCount int32

	// 1. Proses transaksi satu per satu dalam tx terpisah agar 1 item gagal tidak membatalkan item lain.
	for _, txInput := range req.Transactions {
		ack := s.processTransaction(ctx, actor, device, cashier.DeactivatedAt, txInput, syncIP, receivedAt)
		resp.Transactions = append(resp.Transactions, ack)
		switch ack.Status {
		case ACKStatusSynced, ACKStatusAlreadySynced:
			acceptedCount++
		case ACKStatusFlagged:
			acceptedCount++
			flaggedCount++
		case ACKStatusFailed:
			failedCount++
		}
	}

	// 2. Proses pengajuan void offline.
	for _, vrInput := range req.VoidRequests {
		ack := s.processVoidRequest(ctx, actor, vrInput)
		resp.VoidRequests = append(resp.VoidRequests, ack)
		if ack.Status == ACKStatusFailed {
			failedCount++
		} else {
			acceptedCount++
		}
	}

	// 3. Proses audit log lokal (append-only).
	for _, logInput := range req.AuditLogs {
		ack := s.processAuditLog(ctx, actor, device.DeviceName, logInput, syncIP, receivedAt)
		resp.AuditLogs = append(resp.AuditLogs, ack)
		if ack.Status == ACKStatusFailed {
			failedCount++
		} else {
			acceptedCount++
		}
	}

	totalRecords := int32(len(req.Transactions) + len(req.VoidRequests) + len(req.AuditLogs))
	var wifiSSID string
	if req.WifiSSID != nil {
		wifiSSID = *req.WifiSSID
	}

	if err := s.queries.InsertSyncBatchIfAbsent(ctx, sqlcgen.InsertSyncBatchIfAbsentParams{
		ID:               req.BatchID,
		TenantID:         tenantID,
		OutletID:         outletID,
		DeviceID:         deviceID,
		RecordCount:      totalRecords,
		AcceptedCount:    acceptedCount,
		FlaggedCount:     flaggedCount,
		FailedCount:      failedCount,
		Column9:          syncIP,
		WifiSsid:         textValue(wifiSSID),
		ReceivedAtServer: pgtype.Timestamptz{Time: receivedAt, Valid: true},
	}); err != nil {
		s.logger.Error("gagal menyimpan metadata sync batch",
			"batch_id", req.BatchID,
			"device_id", deviceID,
			"error", err,
		)
	}

	if err := s.queries.UpdateDeviceSyncMeta(ctx, sqlcgen.UpdateDeviceSyncMetaParams{
		ID:         deviceID,
		TenantID:   tenantID,
		Column3:    syncIP,
		Column4:    wifiSSID,
		LastSeenAt: &receivedAt,
	}); err != nil {
		s.logger.Error("gagal memperbarui metadata sync device",
			"device_id", deviceID,
			"error", err,
		)
	}

	return resp, nil
}

func (s *service) processTransaction(
	ctx context.Context,
	actor middleware.AuthContext,
	device sqlcgen.GetDeviceByIDRow,
	deactivatedAt *time.Time,
	in SyncTransactionInput,
	syncIP string,
	receivedAt time.Time,
) SyncItemAck {
	if err := validateSyncTransaction(in); err != nil {
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: err.Error()}
	}

	tenantID := *actor.TenantID
	outletID := *actor.OutletID
	deviceID := *actor.DeviceID

	// Accept & Flag: transaksi offline setelah akun kasir dinonaktifkan tetap diterima
	// agar uang fisik tercatat, lalu diberi flag AFTER_DEACTIVATION dan notifikasi ke Owner.
	offlineFlag := OfflineFlagNone
	if deactivatedAt != nil && in.CreatedAtDevice.UTC().After(deactivatedAt.UTC()) {
		offlineFlag = OfflineFlagAfterDeactivation
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		s.logger.Error("begin sync transaction tx failed", "tx_id", in.ID, "error", err)
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to process transaction"}
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	discountPresetNull := uuid.NullUUID{}
	if in.DiscountPresetID != nil && *in.DiscountPresetID != uuid.Nil {
		discountPresetNull = uuid.NullUUID{UUID: *in.DiscountPresetID, Valid: true}
	}
	var discountName, deviceName, createdIP, wifiSSID string
	if in.DiscountName != nil {
		discountName = *in.DiscountName
	}
	if in.DeviceName != nil && *in.DeviceName != "" {
		deviceName = *in.DeviceName
	} else {
		deviceName = device.DeviceName
	}
	if in.CreatedIPDevice != nil {
		createdIP = normalizeIP(*in.CreatedIPDevice)
	}
	if in.WifiSSID != nil {
		wifiSSID = *in.WifiSSID
	}

	createdAt := in.CreatedAtDevice.UTC()
	locStatus := strings.ToUpper(strings.TrimSpace(in.LocationStatus))
	orderType := strings.ToUpper(strings.TrimSpace(in.OrderType))

	inserted, err := qtx.InsertOfflineTransactionIfAbsent(ctx, sqlcgen.InsertOfflineTransactionIfAbsentParams{
		ID:               in.ID,
		TenantID:         tenantID,
		OutletID:         outletID,
		CashierID:        actor.UserID,
		DeviceID:         deviceID,
		ReceiptNumber:    strings.TrimSpace(in.ReceiptNumber),
		Column7:          orderType,
		GrossAmount:      in.GrossAmount,
		DiscountPresetID: discountPresetNull,
		DiscountName:     textValue(discountName),
		DiscountAmount:   in.DiscountAmount,
		NetAmount:        in.NetAmount,
		Column13:         offlineFlag,
		CreatedAtDevice:  pgtype.Timestamptz{Time: createdAt, Valid: true},
		ReceivedAtServer: pgtype.Timestamptz{Time: receivedAt, Valid: true},
		DeviceName:       textValue(deviceName),
		Column17:         createdIP,
		Column18:         syncIP,
		WifiSsid:         textValue(wifiSSID),
		Latitude:         floatValue(in.Latitude),
		Longitude:        floatValue(in.Longitude),
		Column22:         locStatus,
	})
	if err != nil {
		s.logger.Error("insert offline transaction failed", "tx_id", in.ID, "tenant_id", tenantID, "error", err)
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to save transaction"}
	}

	// Idempotent: jika ID sudah pernah diterima server, verifikasi tenant lalu ACK ALREADY_SYNCED.
	if inserted == 0 {
		_, checkErr := qtx.GetTransactionDetail(ctx, sqlcgen.GetTransactionDetailParams{
			ID:       in.ID,
			TenantID: tenantID,
		})
		if checkErr != nil {
			if errors.Is(checkErr, pgx.ErrNoRows) {
				// ID bentrok dengan tenant lain: jangan bocorkan keberadaan data.
				return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "idempotency conflict"}
			}
			s.logger.Error("check existing synced transaction failed", "tx_id", in.ID, "error", checkErr)
			return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to verify transaction"}
		}
		if err := tx.Commit(ctx); err != nil {
			return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to commit transaction"}
		}
		return SyncItemAck{ID: in.ID, Status: ACKStatusAlreadySynced}
	}

	for _, item := range in.Items {
		productNull := uuid.NullUUID{}
		if item.ProductID != nil && *item.ProductID != uuid.Nil {
			productNull = uuid.NullUUID{UUID: *item.ProductID, Valid: true}
		}
		if err := qtx.InsertTransactionItem(ctx, sqlcgen.InsertTransactionItemParams{
			ID:            item.ID,
			TransactionID: in.ID,
			ProductID:     productNull,
			ProductName:   item.ProductName,
			CategoryName:  item.CategoryName,
			UnitPrice:     item.UnitPrice,
			Quantity:      item.Quantity,
			LineTotal:     item.LineTotal,
		}); err != nil {
			s.logger.Error("insert synced transaction item failed", "tx_id", in.ID, "item_id", item.ID, "error", err)
			return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to save transaction item"}
		}
	}

	for _, p := range in.Payments {
		if err := qtx.InsertPayment(ctx, sqlcgen.InsertPaymentParams{
			ID:             p.ID,
			TenantID:       tenantID,
			TransactionID:  in.ID,
			Method:         strings.ToUpper(strings.TrimSpace(p.Method)),
			Amount:         p.Amount,
			ReceivedAmount: p.ReceivedAmount,
			ChangeAmount:   p.ChangeAmount,
		}); err != nil {
			s.logger.Error("insert synced payment failed", "tx_id", in.ID, "payment_id", p.ID, "error", err)
			return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to save payment"}
		}
	}

	if err := platform.InsertAudit(ctx, qtx, platform.AuditEvent{
		TenantID:        &tenantID,
		OutletID:        &outletID,
		ActorUserID:     &actor.UserID,
		DeviceID:        &deviceID,
		DeviceName:      deviceName,
		Action:          "TRANSACTION_SYNCED",
		EntityType:      "transaction",
		EntityID:        &in.ID,
		ClientIP:        syncIP,
		DeviceIP:        createdIP,
		WifiSSID:        wifiSSID,
		Latitude:        in.Latitude,
		Longitude:       in.Longitude,
		LocationStatus:  locStatus,
		CreatedAtDevice: &createdAt,
	}); err != nil {
		s.logger.Error("insert audit for synced transaction failed", "tx_id", in.ID, "error", err)
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to write audit log"}
	}

	if offlineFlag == OfflineFlagAfterDeactivation {
		if err := qtx.NotifyOwnersFlaggedTx(ctx, sqlcgen.NotifyOwnersFlaggedTxParams{
			TenantID: uuid.NullUUID{UUID: tenantID, Valid: true},
			EntityID: uuid.NullUUID{UUID: in.ID, Valid: true},
			Column3:  strings.TrimSpace(in.ReceiptNumber),
		}); err != nil {
			s.logger.Warn("gagal membuat notifikasi AFTER_DEACTIVATION", "tx_id", in.ID, "error", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		s.logger.Error("commit sync transaction failed", "tx_id", in.ID, "error", err)
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to commit transaction"}
	}

	if offlineFlag == OfflineFlagAfterDeactivation {
		return SyncItemAck{
			ID:     in.ID,
			Status: ACKStatusFlagged,
			Flag:   OfflineFlagAfterDeactivation,
		}
	}
	return SyncItemAck{ID: in.ID, Status: ACKStatusSynced}
}

func (s *service) processVoidRequest(
	ctx context.Context,
	actor middleware.AuthContext,
	in SyncVoidRequestInput,
) SyncItemAck {
	if in.ID == uuid.Nil || in.ID.Version() != 7 || in.TransactionID == uuid.Nil || strings.TrimSpace(in.Reason) == "" {
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "invalid void request payload"}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		s.logger.Error("begin sync void request tx failed", "void_id", in.ID, "error", err)
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to process void request"}
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	inserted, err := qtx.InsertVoidRequestIfAbsent(ctx, sqlcgen.InsertVoidRequestIfAbsentParams{
		ID:          in.ID,
		TenantID:    *actor.TenantID,
		OutletID:    *actor.OutletID,
		ID_2:        in.TransactionID,
		RequestedBy: actor.UserID,
		Reason:      strings.TrimSpace(in.Reason),
		RequestedAt: pgtype.Timestamptz{Time: in.RequestedAt.UTC(), Valid: true},
	})
	if err != nil {
		s.logger.Error("insert synced void request failed", "void_id", in.ID, "tx_id", in.TransactionID, "error", err)
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to save void request"}
	}

	if err := tx.Commit(ctx); err != nil {
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to commit void request"}
	}
	if inserted == 0 {
		return SyncItemAck{ID: in.ID, Status: ACKStatusAlreadySynced}
	}
	return SyncItemAck{ID: in.ID, Status: ACKStatusSynced}
}

func (s *service) processAuditLog(
	ctx context.Context,
	actor middleware.AuthContext,
	fallbackDeviceName string,
	in SyncAuditLogInput,
	syncIP string,
	receivedAt time.Time,
) SyncItemAck {
	if in.ID == uuid.Nil || in.ID.Version() != 7 || strings.TrimSpace(in.Action) == "" || strings.TrimSpace(in.EntityType) == "" {
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "invalid audit log payload"}
	}

	deviceName := fallbackDeviceName
	if in.DeviceName != nil && *in.DeviceName != "" {
		deviceName = *in.DeviceName
	}
	var deviceIP, wifiSSID, reason string
	if in.DeviceIP != nil {
		deviceIP = normalizeIP(*in.DeviceIP)
	}
	if in.WifiSSID != nil {
		wifiSSID = *in.WifiSSID
	}
	if in.Reason != nil {
		reason = *in.Reason
	}
	entityID := uuid.NullUUID{}
	if in.EntityID != nil && *in.EntityID != uuid.Nil {
		entityID = uuid.NullUUID{UUID: *in.EntityID, Valid: true}
	}
	corrID := uuid.NullUUID{}
	if in.CorrelationID != nil && *in.CorrelationID != uuid.Nil {
		corrID = uuid.NullUUID{UUID: *in.CorrelationID, Valid: true}
	}

	createdAt := in.CreatedAtDevice.UTC()
	inserted, err := s.queries.InsertOfflineAuditLogIfAbsent(ctx, sqlcgen.InsertOfflineAuditLogIfAbsentParams{
		ID:               in.ID,
		TenantID:         uuid.NullUUID{UUID: *actor.TenantID, Valid: true},
		OutletID:         uuid.NullUUID{UUID: *actor.OutletID, Valid: true},
		ActorUserID:      uuid.NullUUID{UUID: actor.UserID, Valid: true},
		DeviceID:         uuid.NullUUID{UUID: *actor.DeviceID, Valid: true},
		DeviceName:       textValue(deviceName),
		Action:           strings.TrimSpace(in.Action),
		EntityType:       strings.TrimSpace(in.EntityType),
		EntityID:         entityID,
		BeforeData:       in.BeforeData,
		AfterData:        in.AfterData,
		Reason:           textValue(reason),
		Column13:         syncIP,
		Column14:         deviceIP,
		WifiSsid:         textValue(wifiSSID),
		Latitude:         floatValue(in.Latitude),
		Longitude:        floatValue(in.Longitude),
		Column18:         strings.ToUpper(strings.TrimSpace(in.LocationStatus)),
		CorrelationID:    corrID,
		CreatedAtDevice:  &createdAt,
		ReceivedAtServer: pgtype.Timestamptz{Time: receivedAt, Valid: true},
	})
	if err != nil {
		s.logger.Error("insert synced audit log failed", "audit_id", in.ID, "error", err)
		return SyncItemAck{ID: in.ID, Status: ACKStatusFailed, Error: "failed to save audit log"}
	}
	if inserted == 0 {
		return SyncItemAck{ID: in.ID, Status: ACKStatusAlreadySynced}
	}
	return SyncItemAck{ID: in.ID, Status: ACKStatusSynced}
}

func (s *service) Pull(
	ctx context.Context,
	actor middleware.AuthContext,
	req SyncPullRequest,
) (SyncPullResponse, error) {
	if err := requireCashierContext(actor); err != nil {
		return SyncPullResponse{}, err
	}
	if s.queries == nil {
		return SyncPullResponse{}, errors.New("database is not configured")
	}

	tenantID := *actor.TenantID
	deviceID := *actor.DeviceID
	serverTime := s.now().UTC()
	since := timePointerUTC(req.LastSyncedAt)

	cashier, err := s.queries.GetUserByID(ctx, actor.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SyncPullResponse{}, ErrUnauthorized
		}
		return SyncPullResponse{}, fmt.Errorf("get cashier by id: %w", err)
	}
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SyncPullResponse{}, ErrForbidden
		}
		return SyncPullResponse{}, fmt.Errorf("get device by id: %w", err)
	}
	sessionRevoked := !cashier.IsActive ||
		cashier.DeactivatedAt != nil ||
		!device.IsActive ||
		device.RevokedAt != nil

	catRows, err := s.queries.ListCategoriesSince(ctx, sqlcgen.ListCategoriesSinceParams{
		TenantID: tenantID,
		Since:    since,
	})
	if err != nil {
		return SyncPullResponse{}, fmt.Errorf("list categories since: %w", err)
	}
	prodRows, err := s.queries.ListProductsSince(ctx, sqlcgen.ListProductsSinceParams{
		TenantID: tenantID,
		Since:    since,
	})
	if err != nil {
		return SyncPullResponse{}, fmt.Errorf("list products since: %w", err)
	}
	discRows, err := s.queries.ListDiscountPresetsSince(ctx, sqlcgen.ListDiscountPresetsSinceParams{
		TenantID: tenantID,
		Since:    since,
	})
	if err != nil {
		return SyncPullResponse{}, fmt.Errorf("list discount presets since: %w", err)
	}
	voidRows, err := s.queries.ListVoidUpdatesSince(ctx, sqlcgen.ListVoidUpdatesSinceParams{
		TenantID:    tenantID,
		RequestedBy: actor.UserID,
		Since:       since,
	})
	if err != nil {
		return SyncPullResponse{}, fmt.Errorf("list void updates since: %w", err)
	}

	categories := make([]PullCategoryDTO, 0, len(catRows))
	for _, r := range catRows {
		categories = append(categories, PullCategoryDTO{
			ID:        r.ID,
			Name:      r.Name,
			SortOrder: r.SortOrder,
			IsActive:  r.IsActive,
			UpdatedAt: timestampValue(r.UpdatedAt),
		})
	}
	products := make([]PullProductDTO, 0, len(prodRows))
	for _, r := range prodRows {
		var sku, imgURL *string
		if r.Sku.Valid {
			v := r.Sku.String
			sku = &v
		}
		if r.ImageUrl.Valid {
			v := r.ImageUrl.String
			imgURL = &v
		}
		products = append(products, PullProductDTO{
			ID:         r.ID,
			CategoryID: r.CategoryID,
			SKU:        sku,
			Name:       r.Name,
			Price:      r.Price,
			ImageURL:   imgURL,
			IsActive:   r.IsActive,
			Version:    r.Version,
			UpdatedAt:  timestampValue(r.UpdatedAt),
		})
	}
	discounts := make([]PullDiscountDTO, 0, len(discRows))
	for _, r := range discRows {
		discounts = append(discounts, PullDiscountDTO{
			ID:           r.ID,
			Name:         r.Name,
			DiscountType: r.DiscountType,
			Value:        r.Value,
			IsActive:     r.IsActive,
			UpdatedAt:    timestampValue(r.UpdatedAt),
		})
	}
	voidUpdates := make([]PullVoidUpdateDTO, 0, len(voidRows))
	for _, r := range voidRows {
		var note *string
		if r.ReviewNote != "" {
			v := r.ReviewNote
			note = &v
		}
		voidUpdates = append(voidUpdates, PullVoidUpdateDTO{
			ID:            r.ID,
			TransactionID: r.TransactionID,
			Status:        r.Status,
			ReviewNote:    note,
			ReviewedAt:    timePointerUTC(r.ReviewedAt),
		})
	}

	return SyncPullResponse{
		ServerTime:      serverTime,
		SessionRevoked:  sessionRevoked,
		OfflineLimitDay: OfflineLimitDays,
		Categories:      categories,
		Products:        products,
		DiscountPresets: discounts,
		VoidUpdates:     voidUpdates,
	}, nil
}

func (s *service) Status(ctx context.Context, actor middleware.AuthContext) (SyncStatusResponse, error) {
	if err := ctx.Err(); err != nil {
		return SyncStatusResponse{}, err
	}
	if actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return SyncStatusResponse{}, ErrForbidden
	}
	if actor.Role != platform.RoleCashier && actor.Role != platform.RoleOwner {
		return SyncStatusResponse{}, ErrForbidden
	}
	if actor.DeviceID == nil || *actor.DeviceID == uuid.Nil {
		return SyncStatusResponse{}, ErrNotFound
	}
	if s.queries == nil {
		return SyncStatusResponse{}, errors.New("database is not configured")
	}

	tenantID := *actor.TenantID
	deviceID := *actor.DeviceID

	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SyncStatusResponse{}, ErrNotFound
		}
		return SyncStatusResponse{}, fmt.Errorf("get device by id: %w", err)
	}
	if device.TenantID != tenantID {
		return SyncStatusResponse{}, ErrNotFound
	}
	if actor.Role == platform.RoleCashier && device.CashierUserID != actor.UserID {
		return SyncStatusResponse{}, ErrNotFound
	}

	var summary *BatchInfo
	var lastSyncedAt *time.Time
	batch, err := s.queries.GetLastSyncBatch(ctx, sqlcgen.GetLastSyncBatchParams{
		TenantID: tenantID,
		DeviceID: deviceID,
	})
	if err == nil {
		receivedAt := timestampValue(batch.ReceivedAtServer)
		if batch.ReceivedAtServer.Valid {
			lastSyncedAt = &receivedAt
		}
		summary = &BatchInfo{
			BatchID:          batch.ID,
			RecordCount:      batch.RecordCount,
			AcceptedCount:    batch.AcceptedCount,
			FlaggedCount:     batch.FlaggedCount,
			FailedCount:      batch.FailedCount,
			ReceivedAtServer: receivedAt,
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return SyncStatusResponse{}, fmt.Errorf("get last sync batch: %w", err)
	}

	return SyncStatusResponse{
		DeviceID:         device.ID,
		DeviceName:       device.DeviceName,
		LastSyncedAt:     lastSyncedAt,
		ServerTime:       s.now().UTC(),
		IsActive:         device.IsActive && device.RevokedAt == nil,
		OfflineLimitDays: OfflineLimitDays,
		LastBatchSummary: summary,
	}, nil
}

func requireCashierContext(actor middleware.AuthContext) error {
	if actor.Role != platform.RoleCashier {
		return ErrForbidden
	}
	if actor.UserID == uuid.Nil ||
		actor.TenantID == nil || *actor.TenantID == uuid.Nil ||
		actor.OutletID == nil || *actor.OutletID == uuid.Nil ||
		actor.DeviceID == nil || *actor.DeviceID == uuid.Nil {
		return ErrUnauthorized
	}
	return nil
}

// validateSyncTransaction memverifikasi konsistensi matematis snapshot lokal
// tanpa menghitung ulang harga dari master products.
func validateSyncTransaction(in SyncTransactionInput) error {
	if in.ID == uuid.Nil || in.ID.Version() != 7 {
		return validationError("id must be a valid UUIDv7")
	}
	orderType := strings.ToUpper(strings.TrimSpace(in.OrderType))
	if orderType != "DINE_IN" && orderType != "TAKEAWAY" {
		return validationError("order_type must be DINE_IN or TAKEAWAY")
	}
	if strings.TrimSpace(in.ReceiptNumber) == "" {
		return validationError("receipt_number is required")
	}
	if len(in.Items) == 0 {
		return validationError("items must contain at least one item")
	}
	if len(in.Payments) == 0 {
		return validationError("payments must contain at least one payment")
	}
	if err := validateLocation(in.Latitude, in.Longitude, in.LocationStatus); err != nil {
		return err
	}

	var gross int64
	seenItems := make(map[uuid.UUID]struct{}, len(in.Items))
	for _, item := range in.Items {
		if item.ID == uuid.Nil || item.ID.Version() != 7 {
			return validationError("items.id must be a valid UUIDv7")
		}
		if _, dup := seenItems[item.ID]; dup {
			return validationError("duplicate item id in transaction")
		}
		seenItems[item.ID] = struct{}{}
		if item.Quantity < 1 || item.Quantity > maxItemQuantity {
			return validationError(fmt.Sprintf("items.quantity must be between 1 and %d", maxItemQuantity))
		}
		expectedLine, err := multiplyAmount(item.UnitPrice, int64(item.Quantity))
		if err != nil || item.LineTotal != expectedLine {
			return validationError("item line_total does not match unit_price * quantity")
		}
		gross, err = addAmount(gross, item.LineTotal)
		if err != nil {
			return validationError("transaction amount is too large")
		}
	}
	if gross != in.GrossAmount {
		return validationError("gross_amount does not match sum of item line_total")
	}

	expectedNet := in.GrossAmount - in.DiscountAmount
	if expectedNet < 0 {
		expectedNet = 0
	}
	if in.DiscountAmount < 0 || in.NetAmount != expectedNet {
		return validationError("net_amount does not match gross_amount - discount_amount")
	}

	var totalPaid int64
	for _, p := range in.Payments {
		if p.ID == uuid.Nil || p.ID.Version() != 7 {
			return validationError("payments.id must be a valid UUIDv7")
		}
		if strings.ToUpper(strings.TrimSpace(p.Method)) != "CASH" {
			return validationError("offline payment.method must be CASH")
		}
		if p.Amount < 0 || p.ReceivedAmount < p.Amount {
			return validationError("received_amount must be greater than or equal to amount")
		}
		if p.ChangeAmount != p.ReceivedAmount-p.Amount {
			return validationError("change_amount does not match received_amount - amount")
		}
		var err error
		totalPaid, err = addAmount(totalPaid, p.Amount)
		if err != nil {
			return validationError("payment amount is too large")
		}
	}
	if totalPaid != in.NetAmount {
		return validationError("sum of payments must equal net_amount")
	}
	return nil
}

func validateLocation(lat, lng *float64, status string) error {
	if (lat == nil) != (lng == nil) {
		return validationError("latitude and longitude must be provided together")
	}
	normalized := strings.ToUpper(strings.TrimSpace(status))
	if normalized != "AVAILABLE" && normalized != "DENIED" && normalized != "UNAVAILABLE" {
		return validationError("location_status is invalid")
	}
	if lat != nil {
		if math.IsNaN(*lat) || math.IsInf(*lat, 0) || math.IsNaN(*lng) || math.IsInf(*lng, 0) {
			return validationError("latitude and longitude must be finite numbers")
		}
		if *lat < -90 || *lat > 90 || *lng < -180 || *lng > 180 {
			return validationError("latitude or longitude is out of range")
		}
		if normalized != "AVAILABLE" {
			return validationError("location_status must be AVAILABLE when coordinates are provided")
		}
	}
	return nil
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

func textValue(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func normalizeIP(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return addr.Unmap().String()
}

func floatValue(value *float64) pgtype.Float8 {
	if value == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *value, Valid: true}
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