package platform

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	sqlcgen "sotopos/db/generated"
)

type AuditEvent struct {
	TenantID        *uuid.UUID
	OutletID        *uuid.UUID
	ActorUserID     *uuid.UUID
	DeviceID        *uuid.UUID
	DeviceName      string
	Action          string
	EntityType      string
	EntityID        *uuid.UUID
	Reason          string
	ClientIP        string
	DeviceIP        string
	WifiSSID        string
	Latitude        *float64
	Longitude       *float64
	LocationStatus  string
	Origin          string
	CreatedAtDevice *time.Time
}

type AuditInserter interface {
	InsertAuditLog(ctx context.Context, arg sqlcgen.InsertAuditLogParams) error
}

func InsertAudit(ctx context.Context, q AuditInserter, event AuditEvent) error {
	if q == nil {
		return errors.New("audit inserter is nil")
	}
	if strings.TrimSpace(event.Action) == "" || strings.TrimSpace(event.EntityType) == "" {
		return errors.New("audit action and entity_type are required")
	}

	origin := event.Origin
	if origin == "" {
		origin = string(sqlcgen.AuditOriginONLINE)
	}
	if origin != string(sqlcgen.AuditOriginONLINE) && origin != string(sqlcgen.AuditOriginOFFLINE) {
		return fmt.Errorf("invalid audit origin: %q", origin)
	}

	locationStatus := event.LocationStatus
	if locationStatus == "" {
		locationStatus = string(sqlcgen.LocationStatusUNAVAILABLE)
	}
	switch locationStatus {
	case string(sqlcgen.LocationStatusAVAILABLE),
		string(sqlcgen.LocationStatusDENIED),
		string(sqlcgen.LocationStatusUNAVAILABLE):
	default:
		return fmt.Errorf("invalid audit location_status: %q", locationStatus)
	}

	var createdAtDevice *time.Time
	if event.CreatedAtDevice != nil {
		utc := event.CreatedAtDevice.UTC()
		createdAtDevice = &utc
	}

	params := sqlcgen.InsertAuditLogParams{
		TenantID:        nullUUID(event.TenantID),
		OutletID:        nullUUID(event.OutletID),
		ActorUserID:     nullUUID(event.ActorUserID),
		DeviceID:        nullUUID(event.DeviceID),
		DeviceName:      nullText(event.DeviceName),
		Action:          strings.TrimSpace(event.Action),
		EntityType:      strings.TrimSpace(event.EntityType),
		EntityID:        nullUUID(event.EntityID),
		Reason:          nullText(event.Reason),
		ClientIp:        nullText(normalizeIP(event.ClientIP)),
		DeviceIp:        nullText(normalizeIP(event.DeviceIP)),
		WifiSsid:        nullText(event.WifiSSID),
		Latitude:        nullFloat(event.Latitude),
		Longitude:       nullFloat(event.Longitude),
		LocationStatus:  locationStatus,
		Origin:          origin,
		CreatedAtDevice: createdAtDevice,
	}
	if err := q.InsertAuditLog(ctx, params); err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil || *id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

func nullText(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func nullFloat(value *float64) pgtype.Float8 {
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *value, Valid: true}
}

func normalizeIP(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return addr.Unmap().String()
}
