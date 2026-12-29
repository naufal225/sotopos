package platform

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var ErrInvalidToken = errors.New("invalid token")

const (
	RolePlatformAdmin = "PLATFORM_ADMIN"
	RoleOwner         = "OWNER"
	RoleCashier       = "CASHIER"
)

type Claims struct {
	SessionID uuid.UUID  `json:"sid"`
	Role      string     `json:"role"`
	TenantID  *uuid.UUID `json:"tenant_id,omitempty"`
	OutletID  *uuid.UUID `json:"outlet_id,omitempty"`
	DeviceID  *uuid.UUID `json:"device_id,omitempty"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	secret    []byte
	issuer    string
	audience  string
	accessTTL time.Duration
	now       func() time.Time
}

func NewTokenManager(secret, issuer, audience string, accessTTL time.Duration) *TokenManager {
	return &TokenManager{
		secret:    []byte(secret),
		issuer:    issuer,
		audience:  audience,
		accessTTL: accessTTL,
		now:       time.Now,
	}
}

func (m *TokenManager) Issue(
	userID, sessionID uuid.UUID,
	role string,
	tenantID, outletID, deviceID *uuid.UUID,
) (string, time.Time, error) {
	claims := Claims{
		SessionID: sessionID,
		Role:      role,
		TenantID:  copyUUIDPtr(tenantID),
		OutletID:  copyUUIDPtr(outletID),
		DeviceID:  copyUUIDPtr(deviceID),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: userID.String(),
		},
	}
	if err := validateClaims(&claims); err != nil {
		return "", time.Time{}, err
	}

	now := m.now().UTC()
	expiresAt := now.Add(m.accessTTL)
	claims.Issuer = m.issuer
	claims.Audience = jwt.ClaimStrings{m.audience}
	claims.IssuedAt = jwt.NewNumericDate(now)
	claims.ExpiresAt = jwt.NewNumericDate(expiresAt)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, expiresAt, nil
}

func (m *TokenManager) Parse(raw string) (Claims, error) {
	claims := Claims{}
	token, err := jwt.ParseWithClaims(
		raw,
		&claims,
		func(t *jwt.Token) (any, error) {
			if t.Method != jwt.SigningMethodHS256 {
				return nil, ErrInvalidToken
			}
			return m.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithAudience(m.audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
	if err != nil || !token.Valid {
		return Claims{}, ErrInvalidToken
	}
	if err := validateClaims(&claims); err != nil {
		return Claims{}, err
	}
	return claims, nil
}

func validateClaims(claims *Claims) error {
	if claims.ExpiresAt != nil || claims.IssuedAt != nil {
		if claims.ExpiresAt == nil || claims.IssuedAt == nil || !claims.ExpiresAt.After(claims.IssuedAt.Time) {
			return ErrInvalidToken
		}
	}
	if claims.SessionID == uuid.Nil {
		return ErrInvalidToken
	}
	userID, err := uuid.Parse(strings.TrimSpace(claims.Subject))
	if err != nil || userID == uuid.Nil {
		return ErrInvalidToken
	}

	switch claims.Role {
	case RolePlatformAdmin:
		if claims.TenantID != nil || claims.OutletID != nil || claims.DeviceID != nil {
			return ErrInvalidToken
		}
	case RoleOwner:
		if claims.TenantID == nil || *claims.TenantID == uuid.Nil || claims.OutletID != nil || claims.DeviceID != nil {
			return ErrInvalidToken
		}
	case RoleCashier:
		if claims.TenantID == nil || *claims.TenantID == uuid.Nil ||
			claims.OutletID == nil || *claims.OutletID == uuid.Nil ||
			claims.DeviceID == nil || *claims.DeviceID == uuid.Nil {
			return ErrInvalidToken
		}
	default:
		return ErrInvalidToken
	}
	return nil
}

func copyUUIDPtr(id *uuid.UUID) *uuid.UUID {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	copied := *id
	return &copied
}
