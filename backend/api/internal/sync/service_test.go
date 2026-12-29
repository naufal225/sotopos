package sync

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

func mustV7(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	require.NoError(t, err)
	return id
}

func validSyncTransactionInput(t *testing.T) SyncTransactionInput {
	t.Helper()
	productID := uuid.New()
	lat := -6.2
	lng := 106.8
	wifi := "Warung-WiFi"
	return SyncTransactionInput{
		ID:              mustV7(t),
		OrderType:       "dine_in",
		ReceiptNumber:   "TRX-OFF-001",
		GrossAmount:     36000,
		DiscountAmount:  0,
		NetAmount:       36000,
		CreatedAtDevice: time.Now().UTC().Add(-10 * time.Minute),
		WifiSSID:        &wifi,
		Latitude:        &lat,
		Longitude:       &lng,
		LocationStatus:  "available",
		Items: []SyncTransactionItem{
			{
				ID:           mustV7(t),
				ProductID:    &productID,
				ProductName:  "Soto Ayam",
				CategoryName: "Makanan",
				UnitPrice:    18000,
				Quantity:     2,
				LineTotal:    36000,
			},
		},
		Payments: []SyncPaymentInput{
			{
				ID:             mustV7(t),
				Method:         "cash",
				Amount:         36000,
				ReceivedAmount: 50000,
				ChangeAmount:   14000,
			},
		},
	}
}

func TestValidateSyncTransactionValid(t *testing.T) {
	in := validSyncTransactionInput(t)
	require.NoError(t, validateSyncTransaction(in))

	// Diskon valid mengurangi net_amount dan pembayaran mengikuti net_amount.
	in.DiscountAmount = 6000
	in.NetAmount = 30000
	in.Payments[0].Amount = 30000
	in.Payments[0].ReceivedAmount = 50000
	in.Payments[0].ChangeAmount = 20000
	require.NoError(t, validateSyncTransaction(in))
}

func TestValidateSyncTransactionRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(t *testing.T, in *SyncTransactionInput)
	}{
		{name: "nil tx id", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.ID = uuid.Nil }},
		{name: "non-v7 tx id", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.ID = uuid.New() }},
		{name: "bad order type", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.OrderType = "DELIVERY" }},
		{name: "empty receipt number", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.ReceiptNumber = "   " }},
		{name: "no items", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Items = nil }},
		{name: "no payments", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Payments = nil }},
		{name: "non-v7 item id", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Items[0].ID = uuid.New() }},
		{name: "duplicate item id", mutate: func(_ *testing.T, in *SyncTransactionInput) {
			dup := in.Items[0]
			in.Items = append(in.Items, dup)
		}},
		{name: "zero quantity", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Items[0].Quantity = 0 }},
		{name: "oversized quantity", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Items[0].Quantity = maxItemQuantity + 1 }},
		{name: "wrong line total", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Items[0].LineTotal++ }},
		{name: "wrong gross amount", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.GrossAmount++ }},
		{name: "negative discount", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.DiscountAmount = -1 }},
		{name: "wrong net amount", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.NetAmount-- }},
		{name: "non-v7 payment id", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Payments[0].ID = uuid.New() }},
		{name: "non-cash offline payment", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Payments[0].Method = "QRIS" }},
		{name: "received less than amount", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Payments[0].ReceivedAmount = in.Payments[0].Amount - 1 }},
		{name: "wrong change amount", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Payments[0].ChangeAmount++ }},
		{name: "payment sum mismatch", mutate: func(_ *testing.T, in *SyncTransactionInput) {
			in.Payments[0].Amount -= 1000
			in.Payments[0].ChangeAmount += 1000
		}},
		{name: "only latitude", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.Longitude = nil }},
		{name: "latitude nan", mutate: func(_ *testing.T, in *SyncTransactionInput) { v := math.NaN(); in.Latitude = &v }},
		{name: "longitude out of range", mutate: func(_ *testing.T, in *SyncTransactionInput) { v := 180.5; in.Longitude = &v }},
		{name: "coordinates with denied status", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.LocationStatus = "DENIED" }},
		{name: "invalid location status", mutate: func(_ *testing.T, in *SyncTransactionInput) { in.LocationStatus = "UNKNOWN" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validSyncTransactionInput(t)
			tc.mutate(t, &in)
			err := validateSyncTransaction(in)
			require.Error(t, err)
			var valErr *ValidationError
			require.ErrorAs(t, err, &valErr)
		})
	}
}

func TestMoneyHelpersAndNormalizeIP(t *testing.T) {
	got, err := multiplyAmount(18000, 3)
	require.NoError(t, err)
	require.Equal(t, int64(54000), got)
	_, err = multiplyAmount(math.MaxInt64, 2)
	require.Error(t, err)
	_, err = multiplyAmount(-1, 2)
	require.Error(t, err)
	_, err = multiplyAmount(1000, 0)
	require.Error(t, err)

	got, err = addAmount(18000, 22000)
	require.NoError(t, err)
	require.Equal(t, int64(40000), got)
	_, err = addAmount(math.MaxInt64, 1)
	require.Error(t, err)
	_, err = addAmount(1, -1)
	require.Error(t, err)

	require.Equal(t, "192.168.1.10", normalizeIP(" 192.168.1.10 "))
	require.Equal(t, "127.0.0.1", normalizeIP("::ffff:127.0.0.1"))
	require.Equal(t, "", normalizeIP("not-an-ip"))
	require.Equal(t, "", normalizeIP(""))
}

func TestRequireCashierContext(t *testing.T) {
	tenantID, outletID, deviceID := uuid.New(), uuid.New(), uuid.New()
	validCashier := middleware.AuthContext{
		UserID:   uuid.New(),
		Role:     platform.RoleCashier,
		TenantID: &tenantID,
		OutletID: &outletID,
		DeviceID: &deviceID,
	}
	require.NoError(t, requireCashierContext(validCashier))

	require.ErrorIs(t, requireCashierContext(middleware.AuthContext{
		UserID:   uuid.New(),
		Role:     platform.RoleOwner,
		TenantID: &tenantID,
	}), ErrForbidden)

	noDevice := validCashier
	noDevice.DeviceID = nil
	require.ErrorIs(t, requireCashierContext(noDevice), ErrUnauthorized)

	noOutlet := validCashier
	noOutlet.OutletID = nil
	require.ErrorIs(t, requireCashierContext(noOutlet), ErrUnauthorized)

	noUser := validCashier
	noUser.UserID = uuid.Nil
	require.ErrorIs(t, requireCashierContext(noUser), ErrUnauthorized)
}

func TestPushPullStatusValidateBeforeDatabase(t *testing.T) {
	tenantID, outletID, deviceID := uuid.New(), uuid.New(), uuid.New()
	cashier := middleware.AuthContext{
		UserID:   uuid.New(),
		Role:     platform.RoleCashier,
		TenantID: &tenantID,
		OutletID: &outletID,
		DeviceID: &deviceID,
	}
	owner := middleware.AuthContext{
		UserID:   uuid.New(),
		Role:     platform.RoleOwner,
		TenantID: &tenantID,
	}
	admin := middleware.AuthContext{
		UserID: uuid.New(),
		Role:   platform.RolePlatformAdmin,
	}

	svc := NewService(nil, nil)

	// Push menolak role non-cashier dan DB nil.
	_, err := svc.Push(t.Context(), owner, SyncPushRequest{BatchID: mustV7(t)}, "127.0.0.1")
	require.ErrorIs(t, err, ErrForbidden)

	_, err = svc.Push(t.Context(), cashier, SyncPushRequest{BatchID: mustV7(t)}, "127.0.0.1")
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "database"))

	// Pull menolak role non-cashier dan DB nil.
	_, err = svc.Pull(t.Context(), owner, SyncPullRequest{})
	require.ErrorIs(t, err, ErrForbidden)

	_, err = svc.Pull(t.Context(), cashier, SyncPullRequest{})
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "database"))

	// Status menolak admin, tenant nil, atau device nil.
	_, err = svc.Status(t.Context(), admin)
	require.ErrorIs(t, err, ErrForbidden)

	noTenant := owner
	noTenant.TenantID = nil
	_, err = svc.Status(t.Context(), noTenant)
	require.ErrorIs(t, err, ErrForbidden)

	_, err = svc.Status(t.Context(), owner)
	require.ErrorIs(t, err, ErrNotFound)

	_, err = svc.Status(t.Context(), cashier)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "database"))
}

func TestSyncErrorMappings(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "validation", err: validationError("batch_id must be a valid UUIDv7"), status: http.StatusBadRequest, message: "batch_id must be a valid UUIDv7"},
		{name: "batch too large", err: ErrBatchTooLarge, status: http.StatusRequestEntityTooLarge, message: ErrBatchTooLarge.Error()},
		{name: "unauthorized", err: ErrUnauthorized, status: http.StatusUnauthorized, message: "Unauthorized"},
		{name: "forbidden", err: ErrForbidden, status: http.StatusForbidden, message: "Forbidden"},
		{name: "not found", err: ErrNotFound, status: http.StatusNotFound, message: "Not Found"},
		{name: "cancelled", err: context.Canceled, status: http.StatusRequestTimeout, message: "Request Timeout"},
		{name: "deadline", err: context.DeadlineExceeded, status: http.StatusGatewayTimeout, message: "Gateway Timeout"},
		{name: "internal", err: errors.New("postgres: connection refused"), status: http.StatusInternalServerError, message: "Internal Server Error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.status, HTTPStatus(tc.err))
			require.Equal(t, tc.message, publicMessage(tc.err))
		})
	}
}