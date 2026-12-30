package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

type Store interface {
	ListTenantAuditLogs(ctx context.Context, arg sqlcgen.ListTenantAuditLogsParams) ([]sqlcgen.ListTenantAuditLogsRow, error)
	GetTenantAuditLogByID(ctx context.Context, arg sqlcgen.GetTenantAuditLogByIDParams) (sqlcgen.GetTenantAuditLogByIDRow, error)
}

type Service interface {
	List(ctx context.Context, actor middleware.AuthContext, filter ListFilter) (AuditLogListResponse, error)
	Get(ctx context.Context, actor middleware.AuthContext, id uuid.UUID) (AuditLogDetail, error)
}

type service struct {
	store Store
}

func NewService(store Store) Service {
	return &service{store: store}
}

func (s *service) List(ctx context.Context, actor middleware.AuthContext, filter ListFilter) (AuditLogListResponse, error) {
	tenantID, err := ownerTenantID(actor)
	if err != nil {
		return AuditLogListResponse{}, err
	}
	if s.store == nil {
		return AuditLogListResponse{}, errors.New("database is not configured")
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	offset := filter.Offset
	if offset < 0 {
		return AuditLogListResponse{}, validationError("offset must be >= 0")
	}

	origin := strings.ToUpper(strings.TrimSpace(filter.Origin))
	if origin != "" && origin != "ONLINE" && origin != "OFFLINE" {
		return AuditLogListResponse{}, validationError("origin must be ONLINE or OFFLINE")
	}

	rows, err := s.store.ListTenantAuditLogs(ctx, sqlcgen.ListTenantAuditLogsParams{
		TenantID:    uuid.NullUUID{UUID: tenantID, Valid: true},
		Action:      nullText(strings.TrimSpace(filter.Action)),
		ActorUserID: nullUUID(filter.ActorID),
		DeviceID:    nullUUID(filter.DeviceID),
		EntityType:  nullText(strings.TrimSpace(filter.EntityType)),
		Origin:      nullText(origin),
		FromTime:    filter.From,
		ToTime:      filter.To,
		LimitCount:  int32(limit),
		OffsetCount: int32(offset),
	})
	if err != nil {
		return AuditLogListResponse{}, fmt.Errorf("list tenant audit logs: %w", err)
	}

	items := make([]AuditLogListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, AuditLogListItem{
			ID:               r.ID,
			OutletID:         uuidPtr(r.OutletID),
			ActorUserID:      uuidPtr(r.ActorUserID),
			DeviceID:         uuidPtr(r.DeviceID),
			DeviceName:       r.DeviceName,
			Action:           r.Action,
			EntityType:       r.EntityType,
			EntityID:         uuidPtr(r.EntityID),
			Reason:           r.Reason,
			ClientIP:         r.ClientIp,
			Origin:           r.Origin,
			CreatedAtDevice:  r.CreatedAtDevice,
			ReceivedAtServer: r.ReceivedAtServer.Time.UTC(),
		})
	}

	return AuditLogListResponse{
		Items:  items,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (s *service) Get(ctx context.Context, actor middleware.AuthContext, id uuid.UUID) (AuditLogDetail, error) {
	tenantID, err := ownerTenantID(actor)
	if err != nil {
		return AuditLogDetail{}, err
	}
	if id == uuid.Nil {
		return AuditLogDetail{}, validationError("audit log id is required")
	}
	if s.store == nil {
		return AuditLogDetail{}, errors.New("database is not configured")
	}

	row, err := s.store.GetTenantAuditLogByID(ctx, sqlcgen.GetTenantAuditLogByIDParams{
		ID:       id,
		TenantID: uuid.NullUUID{UUID: tenantID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuditLogDetail{}, ErrNotFound
		}
		return AuditLogDetail{}, fmt.Errorf("get tenant audit log: %w", err)
	}

	var lat, lng *float64
	if row.Latitude.Valid {
		v := row.Latitude.Float64
		lat = &v
	}
	if row.Longitude.Valid {
		v := row.Longitude.Float64
		lng = &v
	}

	var beforeData, afterData json.RawMessage
	if len(row.BeforeData) > 0 {
		beforeData = json.RawMessage(row.BeforeData)
	}
	if len(row.AfterData) > 0 {
		afterData = json.RawMessage(row.AfterData)
	}

	return AuditLogDetail{
		ID:               row.ID,
		OutletID:         uuidPtr(row.OutletID),
		ActorUserID:      uuidPtr(row.ActorUserID),
		DeviceID:         uuidPtr(row.DeviceID),
		DeviceName:       row.DeviceName,
		Action:           row.Action,
		EntityType:       row.EntityType,
		EntityID:         uuidPtr(row.EntityID),
		BeforeData:       beforeData,
		AfterData:        afterData,
		Reason:           row.Reason,
		ClientIP:         row.ClientIp,
		DeviceIP:         row.DeviceIp,
		WifiSSID:         row.WifiSsid,
		Latitude:         lat,
		Longitude:        lng,
		LocationStatus:   row.LocationStatus,
		Origin:           row.Origin,
		CorrelationID:    uuidPtr(row.CorrelationID),
		CreatedAtDevice:  row.CreatedAtDevice,
		ReceivedAtServer: row.ReceivedAtServer.Time.UTC(),
	}, nil
}

func ownerTenantID(actor middleware.AuthContext) (uuid.UUID, error) {
	if actor.Role != platform.RoleOwner {
		return uuid.Nil, ErrForbidden
	}
	if actor.TenantID == nil || *actor.TenantID == uuid.Nil {
		return uuid.Nil, ErrUnauthorized
	}
	return *actor.TenantID, nil
}

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil || *id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

func uuidPtr(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	v := id.UUID
	return &v
}

func nullText(v string) pgtype.Text {
	if v == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: v, Valid: true}
}