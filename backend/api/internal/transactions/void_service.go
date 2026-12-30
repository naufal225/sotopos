package transactions

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func (s *service) RequestVoid(
	ctx context.Context,
	actor middleware.AuthContext,
	txID uuid.UUID,
	req CreateVoidRequest,
	clientIP string,
) (VoidActionResponse, error) {
	if actor.Role != platform.RoleCashier {
		return VoidActionResponse{}, ErrForbidden
	}
	if actor.UserID == uuid.Nil || actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return VoidActionResponse{}, ErrUnauthorized
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return VoidActionResponse{}, validationError("reason is required")
	}
	if len(reason) > 500 {
		return VoidActionResponse{}, validationError("reason is too long")
	}
	if s.pool == nil || s.queries == nil {
		return VoidActionResponse{}, errors.New("database is not configured")
	}

	tenantID := *actor.TenantID
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return VoidActionResponse{}, fmt.Errorf("begin void request tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	row, err := qtx.GetTransactionForVoid(ctx, sqlcgen.GetTransactionForVoidParams{
		ID:       txID,
		TenantID: tenantID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return VoidActionResponse{}, ErrNotFound
		}
		return VoidActionResponse{}, fmt.Errorf("get transaction for void: %w", err)
	}
	if row.CashierID != actor.UserID {
		return VoidActionResponse{}, ErrForbidden
	}
	if row.Status != "COMPLETED" {
		return VoidActionResponse{}, ErrInvalidTransition
	}

	voidID, err := uuid.NewV7()
	if err != nil {
		return VoidActionResponse{}, fmt.Errorf("generate void request id: %w", err)
	}
	now := s.now().UTC()
	created, err := qtx.CreateVoidRequest(ctx, sqlcgen.CreateVoidRequestParams{
		ID:            voidID,
		TenantID:      tenantID,
		OutletID:      row.OutletID,
		TransactionID: row.ID,
		RequestedBy:   actor.UserID,
		Reason:        reason,
		RequestedAt:   pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return VoidActionResponse{}, ErrInvalidTransition
		}
		return VoidActionResponse{}, fmt.Errorf("create void request: %w", err)
	}

	if _, err := qtx.UpdateTransactionStatus(ctx, sqlcgen.UpdateTransactionStatusParams{
		ID:       row.ID,
		TenantID: tenantID,
		Status:   "VOID_PENDING",
	}); err != nil {
		return VoidActionResponse{}, fmt.Errorf("mark transaction void pending: %w", err)
	}

	if err := platform.InsertAudit(ctx, qtx, platform.AuditEvent{
		TenantID:        &tenantID,
		OutletID:        &row.OutletID,
		ActorUserID:     &actor.UserID,
		DeviceID:        actor.DeviceID,
		Action:          "VOID_REQUESTED",
		EntityType:      "void_request",
		EntityID:        &created.ID,
		Reason:          reason,
		ClientIP:        clientIP,
		Origin:          "ONLINE",
		CreatedAtDevice: &now,
	}); err != nil {
		return VoidActionResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return VoidActionResponse{}, fmt.Errorf("commit void request: %w", err)
	}

	return VoidActionResponse{
		ID:                created.ID,
		TransactionID:     created.TransactionID,
		Status:            created.Status,
		TransactionStatus: "VOID_PENDING",
	}, nil
}

func (s *service) ListVoidRequests(
	ctx context.Context,
	actor middleware.AuthContext,
	filter VoidListFilter,
) (VoidRequestListResponse, error) {
	if actor.Role != platform.RoleOwner {
		return VoidRequestListResponse{}, ErrForbidden
	}
	if actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return VoidRequestListResponse{}, ErrUnauthorized
	}
	if s.queries == nil {
		return VoidRequestListResponse{}, errors.New("database is not configured")
	}

	status := strings.ToUpper(strings.TrimSpace(filter.Status))
	if status != "" && status != "PENDING" && status != "APPROVED" && status != "REJECTED" {
		return VoidRequestListResponse{}, validationError("status must be PENDING, APPROVED, or REJECTED")
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	if filter.Offset < 0 {
		return VoidRequestListResponse{}, validationError("offset must be >= 0")
	}

	rows, err := s.queries.ListVoidRequests(ctx, sqlcgen.ListVoidRequestsParams{
		TenantID:    *actor.TenantID,
		Status:      pgtype.Text{String: status, Valid: status != ""},
		LimitCount:  int32(limit),
		OffsetCount: int32(filter.Offset),
	})
	if err != nil {
		return VoidRequestListResponse{}, fmt.Errorf("list void requests: %w", err)
	}

	items := make([]VoidRequestListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, VoidRequestListItem{
			ID:                r.ID,
			OutletID:          r.OutletID,
			TransactionID:     r.TransactionID,
			ReceiptNumber:     r.ReceiptNumber,
			NetAmount:         r.NetAmount,
			TransactionStatus: r.TransactionStatus,
			RequestedBy:       r.RequestedBy,
			RequestedByName:   r.RequestedByName,
			Reason:            r.Reason,
			Status:            r.Status,
			ReviewedBy:        nullUUIDPointer(r.ReviewedBy),
			ReviewNote:        r.ReviewNote,
			RequestedAt:       timestampValue(r.RequestedAt),
			ReviewedAt:        timePointerUTC(r.ReviewedAt),
		})
	}

	return VoidRequestListResponse{
		Items:  items,
		Limit:  limit,
		Offset: filter.Offset,
	}, nil
}

func (s *service) GetVoidRequest(
	ctx context.Context,
	actor middleware.AuthContext,
	id uuid.UUID,
) (VoidRequestDetail, error) {
	if actor.Role != platform.RoleOwner {
		return VoidRequestDetail{}, ErrForbidden
	}
	if actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return VoidRequestDetail{}, ErrUnauthorized
	}
	if s.queries == nil {
		return VoidRequestDetail{}, errors.New("database is not configured")
	}

	r, err := s.queries.GetVoidRequestByID(ctx, sqlcgen.GetVoidRequestByIDParams{
		ID:       id,
		TenantID: *actor.TenantID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return VoidRequestDetail{}, ErrNotFound
		}
		return VoidRequestDetail{}, fmt.Errorf("get void request: %w", err)
	}

	return VoidRequestDetail{
		ID:                r.ID,
		OutletID:          r.OutletID,
		TransactionID:     r.TransactionID,
		ReceiptNumber:     r.ReceiptNumber,
		OrderType:         r.OrderType,
		GrossAmount:       r.GrossAmount,
		DiscountAmount:    r.DiscountAmount,
		NetAmount:         r.NetAmount,
		TransactionStatus: r.TransactionStatus,
		CreatedAtDevice:   timestampValue(r.CreatedAtDevice),
		DeviceName:        r.DeviceName,
		RequestedBy:       r.RequestedBy,
		RequestedByName:   r.RequestedByName,
		Reason:            r.Reason,
		Status:            r.Status,
		ReviewedBy:        nullUUIDPointer(r.ReviewedBy),
		ReviewNote:        r.ReviewNote,
		RequestedAt:       timestampValue(r.RequestedAt),
		ReviewedAt:        timePointerUTC(r.ReviewedAt),
	}, nil
}

func (s *service) ApproveVoidRequest(
	ctx context.Context,
	actor middleware.AuthContext,
	id uuid.UUID,
	req ReviewVoidRequest,
	clientIP string,
) (VoidActionResponse, error) {
	return s.reviewVoidRequest(ctx, actor, id, req, clientIP, "APPROVED", "VOID", "VOID_APPROVED")
}

func (s *service) RejectVoidRequest(
	ctx context.Context,
	actor middleware.AuthContext,
	id uuid.UUID,
	req ReviewVoidRequest,
	clientIP string,
) (VoidActionResponse, error) {
	return s.reviewVoidRequest(ctx, actor, id, req, clientIP, "REJECTED", "COMPLETED", "VOID_REJECTED")
}

func (s *service) reviewVoidRequest(
	ctx context.Context,
	actor middleware.AuthContext,
	id uuid.UUID,
	req ReviewVoidRequest,
	clientIP string,
	targetVoidStatus string,
	targetTxStatus string,
	auditAction string,
) (VoidActionResponse, error) {
	if actor.Role != platform.RoleOwner {
		return VoidActionResponse{}, ErrForbidden
	}
	if actor.UserID == uuid.Nil || actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return VoidActionResponse{}, ErrUnauthorized
	}
	note := strings.TrimSpace(req.ReviewNote)
	if len(note) > 500 {
		return VoidActionResponse{}, validationError("review_note is too long")
	}
	if s.pool == nil || s.queries == nil {
		return VoidActionResponse{}, errors.New("database is not configured")
	}

	tenantID := *actor.TenantID
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return VoidActionResponse{}, fmt.Errorf("begin review void tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	locked, err := qtx.GetVoidRequestForUpdate(ctx, sqlcgen.GetVoidRequestForUpdateParams{
		ID:       id,
		TenantID: tenantID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return VoidActionResponse{}, ErrNotFound
		}
		return VoidActionResponse{}, fmt.Errorf("lock void request: %w", err)
	}
	if locked.Status != "PENDING" {
		return VoidActionResponse{}, ErrInvalidTransition
	}

	updated, err := qtx.ReviewVoidRequest(ctx, sqlcgen.ReviewVoidRequestParams{
		ID:         id,
		TenantID:   tenantID,
		Status:     targetVoidStatus,
		ReviewedBy: uuid.NullUUID{UUID: actor.UserID, Valid: true},
		ReviewNote: pgtype.Text{String: note, Valid: note != ""},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return VoidActionResponse{}, ErrInvalidTransition
		}
		return VoidActionResponse{}, fmt.Errorf("review void request: %w", err)
	}

	if _, err := qtx.UpdateTransactionStatus(ctx, sqlcgen.UpdateTransactionStatusParams{
		ID:       locked.TransactionID,
		TenantID: tenantID,
		Status:   targetTxStatus,
	}); err != nil {
		return VoidActionResponse{}, fmt.Errorf("update transaction status: %w", err)
	}

	if err := platform.InsertAudit(ctx, qtx, platform.AuditEvent{
		TenantID:    &tenantID,
		OutletID:    &locked.OutletID,
		ActorUserID: &actor.UserID,
		Action:      auditAction,
		EntityType:  "void_request",
		EntityID:    &updated.ID,
		Reason:      note,
		ClientIP:    clientIP,
		Origin:      "ONLINE",
	}); err != nil {
		return VoidActionResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return VoidActionResponse{}, fmt.Errorf("commit review void: %w", err)
	}

	return VoidActionResponse{
		ID:                updated.ID,
		TransactionID:     updated.TransactionID,
		Status:            updated.Status,
		TransactionStatus: targetTxStatus,
		ReviewedBy:        nullUUIDPointer(updated.ReviewedBy),
		ReviewNote:        updated.ReviewNote,
		ReviewedAt:        timePointerUTC(updated.ReviewedAt),
	}, nil
}