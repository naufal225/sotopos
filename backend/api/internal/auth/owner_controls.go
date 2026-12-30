package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func (s *service) DeactivateStaff(
	ctx context.Context,
	actor middleware.AuthContext,
	staffID uuid.UUID,
	clientIP string,
) (DeactivateStaffResponse, error) {
	if actor.Role != platform.RoleOwner {
		return DeactivateStaffResponse{}, ErrForbidden
	}
	if actor.UserID == uuid.Nil || actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return DeactivateStaffResponse{}, ErrUnauthorized
	}
	if s.pool == nil || s.queries == nil {
		return DeactivateStaffResponse{}, errors.New("database is not configured")
	}

	tenantID := *actor.TenantID
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return DeactivateStaffResponse{}, fmt.Errorf("begin deactivate staff tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	staff, err := qtx.DeactivateCashier(ctx, sqlcgen.DeactivateCashierParams{
		ID:       staffID,
		TenantID: uuid.NullUUID{UUID: tenantID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DeactivateStaffResponse{}, ErrNotFound
		}
		return DeactivateStaffResponse{}, fmt.Errorf("deactivate cashier: %w", err)
	}

	sessionsRevoked, err := qtx.RevokeUserRefreshSessions(ctx, staff.ID)
	if err != nil {
		return DeactivateStaffResponse{}, fmt.Errorf("revoke user sessions: %w", err)
	}
	devicesRevoked, err := qtx.RevokeActiveDevicesForCashier(ctx, staff.ID)
	if err != nil {
		return DeactivateStaffResponse{}, fmt.Errorf("revoke active devices: %w", err)
	}
	if _, err := qtx.RevokeDeviceSessionsForCashier(ctx, staff.ID); err != nil {
		return DeactivateStaffResponse{}, fmt.Errorf("revoke device sessions: %w", err)
	}

	if err := platform.InsertAudit(ctx, qtx, platform.AuditEvent{
		TenantID:    &tenantID,
		ActorUserID: &actor.UserID,
		Action:      "STAFF_DEACTIVATED",
		EntityType:  "user",
		EntityID:    &staff.ID,
		ClientIP:    clientIP,
		Origin:      "ONLINE",
	}); err != nil {
		return DeactivateStaffResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return DeactivateStaffResponse{}, fmt.Errorf("commit deactivate staff: %w", err)
	}

	return DeactivateStaffResponse{
		ID:              staff.ID,
		FullName:        staff.FullName,
		Role:            staff.Role,
		IsActive:        staff.IsActive,
		DeactivatedAt:   staff.DeactivatedAt,
		SessionsRevoked: sessionsRevoked,
		DevicesRevoked:  devicesRevoked,
	}, nil
}

func (s *service) RevokeDevice(
	ctx context.Context,
	actor middleware.AuthContext,
	deviceID uuid.UUID,
	clientIP string,
) (RevokeDeviceResponse, error) {
	if actor.Role != platform.RoleOwner {
		return RevokeDeviceResponse{}, ErrForbidden
	}
	if actor.UserID == uuid.Nil || actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return RevokeDeviceResponse{}, ErrUnauthorized
	}
	if s.pool == nil || s.queries == nil {
		return RevokeDeviceResponse{}, errors.New("database is not configured")
	}

	tenantID := *actor.TenantID
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return RevokeDeviceResponse{}, fmt.Errorf("begin revoke device tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	device, err := qtx.RevokeDevice(ctx, sqlcgen.RevokeDeviceParams{
		ID:       deviceID,
		TenantID: tenantID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RevokeDeviceResponse{}, ErrNotFound
		}
		return RevokeDeviceResponse{}, fmt.Errorf("revoke device: %w", err)
	}

	sessionsRevoked, err := qtx.RevokeDeviceRefreshSessions(ctx, uuid.NullUUID{UUID: device.ID, Valid: true})
	if err != nil {
		return RevokeDeviceResponse{}, fmt.Errorf("revoke device sessions: %w", err)
	}

	if err := platform.InsertAudit(ctx, qtx, platform.AuditEvent{
		TenantID:    &tenantID,
		OutletID:    &device.OutletID,
		ActorUserID: &actor.UserID,
		DeviceID:    &device.ID,
		DeviceName:  device.DeviceName,
		Action:      "DEVICE_REVOKED",
		EntityType:  "device",
		EntityID:    &device.ID,
		ClientIP:    clientIP,
		Origin:      "ONLINE",
	}); err != nil {
		return RevokeDeviceResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return RevokeDeviceResponse{}, fmt.Errorf("commit revoke device: %w", err)
	}

	return RevokeDeviceResponse{
		ID:              device.ID,
		DeviceCode:      device.DeviceCode,
		DeviceName:      device.DeviceName,
		IsActive:        device.IsActive,
		RevokedAt:       device.RevokedAt,
		SessionsRevoked: sessionsRevoked,
	}, nil
}