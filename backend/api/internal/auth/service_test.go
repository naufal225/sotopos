package auth

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"sotopos/internal/config"
	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func TestNormalizeEmailAndValidation(t *testing.T) {
	valid := []string{
		"owner@example.com",
		"  Owner@Example.COM  ",
		"cashier.1+tag@warung-soto.local",
		"a@b.co",
		"a@b.c",
	}
	for _, raw := range valid {
		normalized := normalizeEmail(raw)
		require.Truef(t, validEmail(normalized), "expected valid: %q", raw)
		require.Equal(t, strings.ToLower(strings.TrimSpace(raw)), normalized)
	}

	invalid := []string{
		"",
		"not-an-email",
		"a@b",
		"@example.com",
		"user@",
		"user@@example.com",
		"user name@example.com",
		".user@example.com",
		"user.@example.com",
		"user..name@example.com",
		"user@-example.com",
		"user@example..com",
		"user@exam_ple.com",
		strings.Repeat("a", 65) + "@example.com",
	}
	for _, raw := range invalid {
		require.Falsef(t, validEmail(normalizeEmail(raw)), "expected invalid: %q", raw)
	}
}

func TestValidPIN(t *testing.T) {
	require.True(t, validPIN("1234"))
	require.True(t, validPIN("12345678"))
	require.False(t, validPIN("123"))
	require.False(t, validPIN("123456789"))
	require.False(t, validPIN("12a4"))
	require.False(t, validPIN(" 1234"))
	require.False(t, validPIN("１２３４"))
}

func TestNormalizePairingCode(t *testing.T) {
	code, ok := normalizePairingCode(" o0il-0000-0000 ")
	require.True(t, ok)
	require.Equal(t, "001100000000", code)

	code, ok = normalizePairingCode("abc0def1ghj2")
	require.True(t, ok)
	require.Equal(t, "ABC0DEF1GHJ2", code)

	for _, raw := range []string{"", "SHORT", "TOO-LONG-CODE-123", "uuuu-uuuu-uuuu", "abcd-efgh-jkm_", "éééé-éééé-éééé"} {
		_, ok := normalizePairingCode(raw)
		require.Falsef(t, ok, "expected invalid: %q", raw)
	}
}

func TestGeneratePairingCode(t *testing.T) {
	seen := make(map[string]struct{})
	for i := 0; i < 100; i++ {
		code, err := generatePairingCode()
		require.NoError(t, err)
		require.Len(t, code, pairingCodeLength)
		for _, r := range code {
			require.Contains(t, crockfordAlphabet, string(r))
		}
		normalized, ok := normalizePairingCode(code)
		require.True(t, ok)
		require.Equal(t, code, normalized)
		seen[code] = struct{}{}
	}
	require.Greater(t, len(seen), 90)
}

func TestHashPairingCodeUsesPepper(t *testing.T) {
	svcA := NewService(nil, nil, config.AuthConfig{PairingCodePepper: "pepper-a-0123456789abcdef012345"}, nil)
	svcB := NewService(nil, nil, config.AuthConfig{PairingCodePepper: "pepper-b-0123456789abcdef012345"}, nil)

	hashA1 := svcA.(*service).hashPairingCode("ABC0DEF1GHJ2")
	hashA2 := svcA.(*service).hashPairingCode("ABC0DEF1GHJ2")
	hashB := svcB.(*service).hashPairingCode("ABC0DEF1GHJ2")
	require.Equal(t, hashA1, hashA2)
	require.NotEqual(t, hashA1, hashB)
	require.Len(t, hashA1, 64)
	_, err := hex.DecodeString(hashA1)
	require.NoError(t, err)
	require.NotContains(t, hashA1, "ABC0DEF1GHJ2")
}

func TestGenerateOpaqueToken(t *testing.T) {
	plain, hash, err := generateOpaqueToken()
	require.NoError(t, err)
	require.NotEmpty(t, plain)
	require.NotContains(t, plain, "=")
	require.Equal(t, hashOpaqueToken(plain), hash)
	require.Len(t, hash, 64)
	_, err = hex.DecodeString(hash)
	require.NoError(t, err)

	otherPlain, otherHash, err := generateOpaqueToken()
	require.NoError(t, err)
	require.NotEqual(t, plain, otherPlain)
	require.NotEqual(t, hash, otherHash)
}

func TestGenerateDeviceCode(t *testing.T) {
	code, err := generateDeviceCode()
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(code, "DEV-"))
	require.Len(t, code, len("DEV-")+16)
	_, err = hex.DecodeString(strings.TrimPrefix(code, "DEV-"))
	require.NoError(t, err)
}

func TestParseUUIDField(t *testing.T) {
	id := uuid.New()
	parsed, err := parseUUIDField("cashier_user_id", "  "+id.String()+"  ")
	require.NoError(t, err)
	require.Equal(t, id, parsed)

	for _, raw := range []string{"", "not-a-uuid", uuid.Nil.String()} {
		_, err := parseUUIDField("cashier_user_id", raw)
		require.ErrorIs(t, err, ErrValidation)
		require.Equal(t, http.StatusBadRequest, HTTPStatus(err))
	}
}

func TestInputValidationBeforeDatabase(t *testing.T) {
	svc := NewService(nil, platform.NewTokenManager("secret-0123456789abcdef0123456789ab", "sotopos", "sotopos-api", time.Hour), config.AuthConfig{}, nil)

	_, err := svc.Login(t.Context(), LoginRequest{Email: "invalid", Password: "x"}, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)
	_, err = svc.Login(t.Context(), LoginRequest{Email: "owner@example.com", Password: ""}, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)
	_, err = svc.Login(t.Context(), LoginRequest{Email: "owner@example.com", Password: strings.Repeat("x", 1025)}, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)

	_, err = svc.Refresh(t.Context(), RefreshRequest{RefreshToken: ""}, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)
	_, err = svc.Refresh(t.Context(), RefreshRequest{RefreshToken: strings.Repeat("x", 513)}, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)

	_, err = svc.Pair(t.Context(), PairRequest{Code: "bad", DeviceName: "Tablet"}, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)
	_, err = svc.Pair(t.Context(), PairRequest{Code: "ABC0DEF1GHJ2", DeviceName: ""}, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)
	_, err = svc.Pair(t.Context(), PairRequest{Code: "ABC0DEF1GHJ2", DeviceName: strings.Repeat("x", 151)}, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)

	tenantID, deviceID := uuid.New(), uuid.New()
	actor := middleware.AuthContext{
		UserID: uuid.New(), Role: platform.RoleCashier, TenantID: &tenantID, DeviceID: &deviceID,
	}
	_, err = svc.VerifyPIN(t.Context(), actor, VerifyPINRequest{PIN: "12"})
	require.ErrorIs(t, err, ErrValidation)
}

func TestAuthErrorMappings(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "validation", err: validationError("email is invalid"), status: http.StatusBadRequest, message: "email is invalid"},
		{name: "validation empty", err: ErrValidation, status: http.StatusBadRequest, message: "Invalid request"},
		{name: "invalid credentials", err: ErrInvalidCredentials, status: http.StatusUnauthorized, message: "Invalid email or password"},
		{name: "invalid refresh", err: ErrInvalidRefreshToken, status: http.StatusUnauthorized, message: "Invalid refresh token"},
		{name: "unauthorized", err: ErrUnauthorized, status: http.StatusUnauthorized, message: "Unauthorized"},
		{name: "invalid pin", err: ErrInvalidPIN, status: http.StatusUnauthorized, message: "Invalid PIN"},
		{name: "forbidden", err: ErrForbidden, status: http.StatusForbidden, message: "Forbidden"},
		{name: "not found", err: ErrNotFound, status: http.StatusNotFound, message: "Not Found"},
		{name: "pairing unavailable", err: ErrPairingCodeUnavailable, status: http.StatusGone, message: "Pairing code is invalid, expired, or already used"},
		{name: "pairing target", err: ErrPairingTargetUnavailable, status: http.StatusConflict, message: "Pairing target is not eligible"},
		{name: "too many codes", err: ErrTooManyPairingCodes, status: http.StatusConflict, message: "Too many active pairing codes for this cashier"},
		{name: "pin not configured", err: ErrPINNotConfigured, status: http.StatusConflict, message: "PIN is not configured for this account"},
		{name: "cancelled", err: context.Canceled, status: http.StatusServiceUnavailable, message: "Service Unavailable"},
		{name: "deadline", err: context.DeadlineExceeded, status: http.StatusServiceUnavailable, message: "Service Unavailable"},
		{name: "internal", err: errors.New("database error: secret sql"), status: http.StatusInternalServerError, message: "Internal Server Error"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.status, HTTPStatus(tc.err))
			require.Equal(t, tc.message, publicMessage(tc.err))
		})
	}
}

func TestWrappedErrorsAreClassified(t *testing.T) {
	err := errors.Join(errors.New("outer"), ErrInvalidPIN)
	require.Equal(t, http.StatusUnauthorized, HTTPStatus(err))
	require.Equal(t, "Invalid PIN", publicMessage(err))
}
