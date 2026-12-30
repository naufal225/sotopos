package auth

import (
	"time"

	"github.com/google/uuid"
)

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type PairRequest struct {
	Code           string `json:"code"`
	DeviceName     string `json:"device_name"`
	DeviceModel    string `json:"device_model"`
	AndroidVersion string `json:"android_version"`
}

type CreatePairingCodeRequest struct {
	CashierUserID    string `json:"cashier_user_id"`
	OutletID         string `json:"outlet_id"`
	ExpiresInMinutes *int   `json:"expires_in_minutes"`
}

type VerifyPINRequest struct {
	PIN string `json:"pin"`
}

type UserProfile struct {
	ID       uuid.UUID  `json:"id"`
	Role     string     `json:"role"`
	FullName string     `json:"full_name"`
	Email    string     `json:"email"`
	TenantID *uuid.UUID `json:"tenant_id"`
	OutletID *uuid.UUID `json:"outlet_id"`
	DeviceID *uuid.UUID `json:"device_id"`
}

type DeviceProfile struct {
	ID             uuid.UUID `json:"id"`
	DeviceCode     string    `json:"device_code"`
	DeviceName     string    `json:"device_name"`
	DeviceModel    *string   `json:"device_model"`
	AndroidVersion *string   `json:"android_version"`
	IsActive       bool      `json:"is_active"`
}

type PairedDevice struct {
	ID             uuid.UUID `json:"id"`
	DeviceCode     string    `json:"device_code"`
	DeviceName     string    `json:"device_name"`
	DeviceModel    string    `json:"device_model,omitempty"`
	AndroidVersion string    `json:"android_version,omitempty"`
	DeviceToken    string    `json:"device_token"`
}

type AuthResponse struct {
	AccessToken      string      `json:"access_token"`
	RefreshToken     string      `json:"refresh_token"`
	TokenType        string      `json:"token_type"`
	ExpiresIn        int64       `json:"expires_in"`
	RefreshExpiresIn int64       `json:"refresh_expires_in"`
	User             UserProfile `json:"user"`
}

type PairResponse struct {
	AuthResponse
	Device PairedDevice `json:"device"`
}

type MeResponse struct {
	UserProfile
	Device *DeviceProfile `json:"device"`
}

type CreatePairingCodeResponse struct {
	ID            uuid.UUID `json:"id"`
	TenantID      uuid.UUID `json:"tenant_id"`
	OutletID      uuid.UUID `json:"outlet_id"`
	CashierUserID uuid.UUID `json:"cashier_user_id"`
	Code          string    `json:"code"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type VerifyPINResponse struct {
	Valid bool `json:"valid"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type DeactivateStaffResponse struct {
	ID              uuid.UUID  `json:"id"`
	FullName        string     `json:"full_name"`
	Role            string     `json:"role"`
	IsActive        bool       `json:"is_active"`
	DeactivatedAt   *time.Time `json:"deactivated_at"`
	SessionsRevoked int64      `json:"sessions_revoked"`
	DevicesRevoked  int64      `json:"devices_revoked"`
}

type RevokeDeviceResponse struct {
	ID              uuid.UUID  `json:"id"`
	DeviceCode      string     `json:"device_code"`
	DeviceName      string     `json:"device_name"`
	IsActive        bool       `json:"is_active"`
	RevokedAt       *time.Time `json:"revoked_at"`
	SessionsRevoked int64      `json:"sessions_revoked"`
}