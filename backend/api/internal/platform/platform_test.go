package platform

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	sqlcgen "sotopos/db/generated"
)

func testTokenManager() *TokenManager {
	return NewTokenManager(
		"test-jwt-secret-0123456789abcdef0123456789",
		"sotopos",
		"sotopos-api",
		time.Hour,
	)
}

func TestIssueAndParseClaims(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	m := testTokenManager()
	m.now = func() time.Time { return now }

	userID := uuid.MustParse("01941000-0000-7000-8000-000000000100")
	sessionID := uuid.MustParse("01941000-0000-7000-8000-000000000200")
	tenantID := uuid.MustParse("01941000-0000-7000-8000-000000000001")
	outletID := uuid.MustParse("01941000-0000-7000-8000-000000000010")
	deviceID := uuid.MustParse("01941000-0000-7000-8000-000000000201")

	cases := []struct {
		name                   string
		role                   string
		tenant, outlet, device *uuid.UUID
		expectedTenant         *uuid.UUID
		expectedOutlet         *uuid.UUID
		expectedDevice         *uuid.UUID
	}{
		{name: "platform admin", role: RolePlatformAdmin},
		{name: "owner", role: RoleOwner, tenant: &tenantID, expectedTenant: &tenantID},
		{name: "cashier", role: RoleCashier, tenant: &tenantID, outlet: &outletID, device: &deviceID, expectedTenant: &tenantID, expectedOutlet: &outletID, expectedDevice: &deviceID},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token, expiresAt, err := m.Issue(userID, sessionID, tc.role, tc.tenant, tc.outlet, tc.device)
			require.NoError(t, err)
			require.Equal(t, now.Add(time.Hour), expiresAt)

			claims, err := m.Parse(token)
			require.NoError(t, err)
			require.Equal(t, userID.String(), claims.Subject)
			require.Equal(t, sessionID, claims.SessionID)
			require.Equal(t, tc.role, claims.Role)
			require.Equal(t, tc.expectedTenant, claims.TenantID)
			require.Equal(t, tc.expectedOutlet, claims.OutletID)
			require.Equal(t, tc.expectedDevice, claims.DeviceID)
			require.Equal(t, "sotopos", claims.Issuer)
			require.Equal(t, jwt.ClaimStrings{"sotopos-api"}, claims.Audience)
			require.NotNil(t, claims.IssuedAt)
			require.NotNil(t, claims.ExpiresAt)
			require.True(t, claims.ExpiresAt.After(claims.IssuedAt.Time))
		})
	}
}

func TestIssueRejectsInvalidClaims(t *testing.T) {
	m := testTokenManager()
	userID := uuid.New()
	sessionID := uuid.New()
	tenantID := uuid.New()
	outletID := uuid.New()
	deviceID := uuid.New()
	nilID := uuid.Nil

	cases := []struct {
		name                   string
		userID, sessionID      uuid.UUID
		role                   string
		tenant, outlet, device *uuid.UUID
	}{
		{name: "nil user", userID: uuid.Nil, sessionID: sessionID, role: RolePlatformAdmin},
		{name: "nil session", userID: userID, sessionID: uuid.Nil, role: RolePlatformAdmin},
		{name: "unknown role", userID: userID, sessionID: sessionID, role: "MANAGER"},
		{name: "admin with tenant", userID: userID, sessionID: sessionID, role: RolePlatformAdmin, tenant: &tenantID},
		{name: "owner without tenant", userID: userID, sessionID: sessionID, role: RoleOwner},
		{name: "owner with nil tenant", userID: userID, sessionID: sessionID, role: RoleOwner, tenant: &nilID},
		{name: "owner with outlet", userID: userID, sessionID: sessionID, role: RoleOwner, tenant: &tenantID, outlet: &outletID},
		{name: "owner with device", userID: userID, sessionID: sessionID, role: RoleOwner, tenant: &tenantID, device: &deviceID},
		{name: "cashier without tenant", userID: userID, sessionID: sessionID, role: RoleCashier, outlet: &outletID, device: &deviceID},
		{name: "cashier without outlet", userID: userID, sessionID: sessionID, role: RoleCashier, tenant: &tenantID, device: &deviceID},
		{name: "cashier without device", userID: userID, sessionID: sessionID, role: RoleCashier, tenant: &tenantID, outlet: &outletID},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := m.Issue(tc.userID, tc.sessionID, tc.role, tc.tenant, tc.outlet, tc.device)
			require.ErrorIs(t, err, ErrInvalidToken)
		})
	}
}

func TestParseRejectsInvalidTokens(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	m := testTokenManager()
	m.now = func() time.Time { return now }
	userID := uuid.New()
	sessionID := uuid.New()
	tenantID := uuid.New()
	validToken, _, err := m.Issue(userID, sessionID, RoleOwner, &tenantID, nil, nil)
	require.NoError(t, err)

	t.Run("garbage", func(t *testing.T) {
		_, err := m.Parse("not-a-token")
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("wrong secret", func(t *testing.T) {
		other := NewTokenManager("another-secret-0123456789abcdef0123456789", "sotopos", "sotopos-api", time.Hour)
		otherToken, _, err := other.Issue(userID, sessionID, RoleOwner, &tenantID, nil, nil)
		require.NoError(t, err)
		_, err = m.Parse(otherToken)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("wrong issuer", func(t *testing.T) {
		other := NewTokenManager("test-jwt-secret-0123456789abcdef0123456789", "other-issuer", "sotopos-api", time.Hour)
		otherToken, _, err := other.Issue(userID, sessionID, RoleOwner, &tenantID, nil, nil)
		require.NoError(t, err)
		_, err = m.Parse(otherToken)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("wrong audience", func(t *testing.T) {
		other := NewTokenManager("test-jwt-secret-0123456789abcdef0123456789", "sotopos", "other-audience", time.Hour)
		otherToken, _, err := other.Issue(userID, sessionID, RoleOwner, &tenantID, nil, nil)
		require.NoError(t, err)
		_, err = m.Parse(otherToken)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("expired", func(t *testing.T) {
		expired := testTokenManager()
		expired.now = func() time.Time { return now.Add(-2 * time.Hour) }
		expiredToken, _, err := expired.Issue(userID, sessionID, RoleOwner, &tenantID, nil, nil)
		require.NoError(t, err)
		_, err = m.Parse(expiredToken)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("missing expiration", func(t *testing.T) {
		claims := jwt.MapClaims{
			"sub":       userID.String(),
			"sid":       sessionID.String(),
			"role":      RoleOwner,
			"tenant_id": tenantID.String(),
			"iss":       "sotopos",
			"aud":       "sotopos-api",
			"iat":       now.Unix(),
		}
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		signed, err := token.SignedString([]byte("test-jwt-secret-0123456789abcdef0123456789"))
		require.NoError(t, err)
		_, err = m.Parse(signed)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("unsupported algorithm", func(t *testing.T) {
		claims := jwt.MapClaims{"sub": userID.String()}
		token := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
		signed, err := token.SignedString(jwt.UnsafeAllowNoneSignatureType)
		require.NoError(t, err)
		_, err = m.Parse(signed)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("valid token", func(t *testing.T) {
		claims, err := m.Parse(validToken)
		require.NoError(t, err)
		require.Equal(t, userID.String(), claims.Subject)
	})
}

func TestParseDoesNotPanicForMalformedClaims(t *testing.T) {
	m := testTokenManager()
	now := time.Now().UTC()
	secret := []byte("test-jwt-secret-0123456789abcdef0123456789")

	cases := []jwt.MapClaims{
		{"sub": "not-a-uuid", "sid": uuid.NewString(), "role": RolePlatformAdmin, "iss": "sotopos", "aud": "sotopos-api", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()},
		{"sub": uuid.NewString(), "sid": "not-a-uuid", "role": RolePlatformAdmin, "iss": "sotopos", "aud": "sotopos-api", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()},
		{"sub": uuid.NewString(), "sid": uuid.NewString(), "role": "OWNER", "iss": "sotopos", "aud": "sotopos-api", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()},
	}

	for _, claims := range cases {
		signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
		require.NoError(t, err)
		_, err = m.Parse(signed)
		require.ErrorIs(t, err, ErrInvalidToken)
	}
}

func TestAuditInsertNormalizesAndDefaults(t *testing.T) {
	fake := &fakeAuditInserter{}
	tenantID := uuid.New()
	deviceID := uuid.New()
	createdAt := time.Date(2026, 12, 29, 8, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	lat, lng := -6.2, 106.8

	err := InsertAudit(t.Context(), fake, AuditEvent{
		TenantID:        &tenantID,
		DeviceID:        &deviceID,
		DeviceName:      "Tablet Kasir",
		Action:          " TRANSACTION_CREATED ",
		EntityType:      " transaction ",
		ClientIP:        "::ffff:192.0.2.10",
		DeviceIP:        "not-an-ip",
		WifiSSID:        "Warung-WiFi",
		Latitude:        &lat,
		Longitude:       &lng,
		CreatedAtDevice: &createdAt,
	})
	require.NoError(t, err)
	require.NotNil(t, fake.got)
	require.Equal(t, "TRANSACTION_CREATED", fake.got.Action)
	require.Equal(t, "transaction", fake.got.EntityType)
	require.Equal(t, "ONLINE", fake.got.Origin)
	require.Equal(t, "UNAVAILABLE", fake.got.LocationStatus)
	require.Equal(t, "192.0.2.10", fake.got.ClientIp.String)
	require.True(t, fake.got.ClientIp.Valid)
	require.False(t, fake.got.DeviceIp.Valid)
	require.Equal(t, "Warung-WiFi", fake.got.WifiSsid.String)
	require.True(t, fake.got.Latitude.Valid)
	require.Equal(t, lat, fake.got.Latitude.Float64)
	require.NotNil(t, fake.got.CreatedAtDevice)
	require.Equal(t, time.UTC, fake.got.CreatedAtDevice.Location())
	require.Equal(t, createdAt.UTC(), *fake.got.CreatedAtDevice)
	require.True(t, fake.got.TenantID.Valid)
	require.Equal(t, tenantID, fake.got.TenantID.UUID)
	require.True(t, fake.got.DeviceID.Valid)
	require.Equal(t, deviceID, fake.got.DeviceID.UUID)
	require.False(t, fake.got.OutletID.Valid)
}

func TestAuditInsertAppliesLocationAndOrigin(t *testing.T) {
	fake := &fakeAuditInserter{}
	lat := 1.5
	lng := 2.5
	err := InsertAudit(t.Context(), fake, AuditEvent{
		Action:         "SYNC_RECEIVED",
		EntityType:     "transaction",
		LocationStatus: "AVAILABLE",
		Origin:         "OFFLINE",
		Latitude:       &lat,
		Longitude:      &lng,
	})
	require.NoError(t, err)
	require.Equal(t, "AVAILABLE", fake.got.LocationStatus)
	require.Equal(t, "OFFLINE", fake.got.Origin)
	require.True(t, fake.got.Latitude.Valid)
	require.True(t, fake.got.Longitude.Valid)
}

func TestAuditInsertValidation(t *testing.T) {
	fake := &fakeAuditInserter{}
	require.Error(t, InsertAudit(t.Context(), nil, AuditEvent{Action: "X", EntityType: "y"}))
	require.Error(t, InsertAudit(t.Context(), fake, AuditEvent{EntityType: "y"}))
	require.Error(t, InsertAudit(t.Context(), fake, AuditEvent{Action: "x"}))
	require.Error(t, InsertAudit(t.Context(), fake, AuditEvent{Action: "x", EntityType: "y", Origin: "LOCAL"}))
	require.Error(t, InsertAudit(t.Context(), fake, AuditEvent{Action: "x", EntityType: "y", LocationStatus: "UNKNOWN"}))
	require.Nil(t, fake.got)
}

func TestAuditInsertWrapsStoreError(t *testing.T) {
	storeErr := errors.New("database unavailable")
	fake := &fakeAuditInserter{err: storeErr}
	err := InsertAudit(t.Context(), fake, AuditEvent{Action: "X", EntityType: "y"})
	require.ErrorIs(t, err, storeErr)
}

func TestAuditNullHelpersIgnoreInvalidValues(t *testing.T) {
	require.False(t, nullFloat(nil).Valid)
	nan := math.NaN()
	require.False(t, nullFloat(&nan).Valid)
	require.Equal(t, "", normalizeIP(""))
	require.Equal(t, "", normalizeIP("1.2.3.4:80"))
	require.Equal(t, "2001:db8::1", normalizeIP("2001:db8::1"))
	require.Equal(t, "192.0.2.1", normalizeIP("::ffff:192.0.2.1"))
}

type fakeAuditInserter struct {
	got *sqlcgen.InsertAuditLogParams
	err error
}

func (f *fakeAuditInserter) InsertAuditLog(_ context.Context, arg sqlcgen.InsertAuditLogParams) error {
	f.got = &arg
	return f.err
}
