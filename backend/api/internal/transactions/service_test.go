package transactions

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

func validCheckoutRequest(t *testing.T) CheckoutRequest {
	t.Helper()
	discountID := uuid.NewString()
	received := int64(100000)
	lat := -6.2
	lng := 106.8
	return CheckoutRequest{
		ID:               mustV7(t).String(),
		OrderType:        "dine_in",
		DiscountPresetID: &discountID,
		Items: []CheckoutItemRequest{
			{ProductID: uuid.NewString(), Quantity: 2},
			{ProductID: uuid.NewString(), Quantity: 1},
		},
		Payment: CheckoutPaymentRequest{Method: "cash", ReceivedAmount: &received},
		Context: &CheckoutContext{
			WifiSSID: "Warung-WiFi", Latitude: &lat, Longitude: &lng, LocationStatus: "available",
		},
	}
}

func TestParseCheckoutRequest(t *testing.T) {
	req := validCheckoutRequest(t)
	intent, err := parseCheckoutRequest(req)
	require.NoError(t, err)
	require.Equal(t, strings.ToLower(req.ID), intent.ID.String())
	require.Equal(t, 7, int(intent.ID.Version()))
	require.Equal(t, "DINE_IN", intent.OrderType)
	require.Len(t, intent.Items, 2)
	require.Equal(t, req.Items[0].ProductID, intent.Items[0].ProductID.String())
	require.NotNil(t, intent.DiscountPresetID)
	require.Equal(t, *req.DiscountPresetID, intent.DiscountPresetID.String())
	require.Equal(t, "CASH", intent.PaymentMethod)
	require.Equal(t, int64(100000), intent.ReceivedAmount)
	require.Equal(t, "Warung-WiFi", intent.WifiSSID)
	require.Equal(t, -6.2, *intent.Latitude)
	require.Equal(t, 106.8, *intent.Longitude)
	require.Equal(t, "AVAILABLE", intent.LocationStatus)
}

func TestParseCheckoutRequestContextDefaults(t *testing.T) {
	req := validCheckoutRequest(t)
	req.Context = nil
	intent, err := parseCheckoutRequest(req)
	require.NoError(t, err)
	require.Equal(t, "UNAVAILABLE", intent.LocationStatus)
	require.Empty(t, intent.WifiSSID)
	require.Nil(t, intent.Latitude)
	require.Nil(t, intent.Longitude)

	req = validCheckoutRequest(t)
	req.Context = &CheckoutContext{LocationStatus: "denied"}
	intent, err = parseCheckoutRequest(req)
	require.NoError(t, err)
	require.Equal(t, "DENIED", intent.LocationStatus)

	req = validCheckoutRequest(t)
	lat, lng := 0.0, 0.0
	req.Context = &CheckoutContext{Latitude: &lat, Longitude: &lng}
	intent, err = parseCheckoutRequest(req)
	require.NoError(t, err)
	require.Equal(t, "AVAILABLE", intent.LocationStatus)
}

func TestParseCheckoutRequestRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(t *testing.T, req *CheckoutRequest)
	}{
		{name: "invalid uuid", mutate: func(_ *testing.T, r *CheckoutRequest) { r.ID = "nope" }},
		{name: "nil-like uuid", mutate: func(_ *testing.T, r *CheckoutRequest) { r.ID = uuid.Nil.String() }},
		{name: "non-v7 uuid", mutate: func(_ *testing.T, r *CheckoutRequest) { r.ID = uuid.NewString() }},
		{name: "bad order type", mutate: func(_ *testing.T, r *CheckoutRequest) { r.OrderType = "DELIVERY" }},
		{name: "no items", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Items = nil }},
		{name: "too many items", mutate: func(t *testing.T, r *CheckoutRequest) {
			r.Items = make([]CheckoutItemRequest, maxCheckoutItems+1)
			for i := range r.Items {
				r.Items[i] = CheckoutItemRequest{ProductID: uuid.NewString(), Quantity: 1}
			}
		}},
		{name: "bad product uuid", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Items[0].ProductID = "bad" }},
		{name: "nil product uuid", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Items[0].ProductID = uuid.Nil.String() }},
		{name: "duplicate product", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Items[1].ProductID = r.Items[0].ProductID }},
		{name: "zero quantity", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Items[0].Quantity = 0 }},
		{name: "negative quantity", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Items[0].Quantity = -1 }},
		{name: "oversized quantity", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Items[0].Quantity = maxItemQuantity + 1 }},
		{name: "bad discount uuid", mutate: func(_ *testing.T, r *CheckoutRequest) { bad := "bad"; r.DiscountPresetID = &bad }},
		{name: "nil discount uuid", mutate: func(_ *testing.T, r *CheckoutRequest) { bad := uuid.Nil.String(); r.DiscountPresetID = &bad }},
		{name: "qris unsupported", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Payment.Method = "QRIS" }},
		{name: "missing received", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Payment.ReceivedAmount = nil }},
		{name: "negative received", mutate: func(_ *testing.T, r *CheckoutRequest) { v := int64(-1); r.Payment.ReceivedAmount = &v }},
		{name: "wifi too long", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Context.WifiSSID = strings.Repeat("x", 129) }},
		{name: "only latitude", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Context.Longitude = nil }},
		{name: "only longitude", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Context.Latitude = nil }},
		{name: "latitude nan", mutate: func(_ *testing.T, r *CheckoutRequest) { v := math.NaN(); r.Context.Latitude = &v }},
		{name: "longitude inf", mutate: func(_ *testing.T, r *CheckoutRequest) { v := math.Inf(1); r.Context.Longitude = &v }},
		{name: "latitude out of range", mutate: func(_ *testing.T, r *CheckoutRequest) { v := 90.1; r.Context.Latitude = &v }},
		{name: "longitude out of range", mutate: func(_ *testing.T, r *CheckoutRequest) { v := -180.1; r.Context.Longitude = &v }},
		{name: "invalid location status", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Context.LocationStatus = "UNKNOWN" }},
		{name: "coordinates with denied status", mutate: func(_ *testing.T, r *CheckoutRequest) { r.Context.LocationStatus = "DENIED" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validCheckoutRequest(t)
			tc.mutate(t, &req)
			_, err := parseCheckoutRequest(req)
			require.Error(t, err)
			require.ErrorIs(t, err, ErrValidation)
		})
	}
}

func TestMoneyArithmetic(t *testing.T) {
	cases := []struct {
		name        string
		gross       int64
		discountTyp string
		value       int64
		expected    int64
	}{
		{name: "five percent", gross: 18000, discountTyp: "PERCENT", value: 5, expected: 900},
		{name: "percent floors", gross: 333, discountTyp: "percent", value: 10, expected: 33},
		{name: "percent one hundred", gross: 5000, discountTyp: "PERCENT", value: 100, expected: 5000},
		{name: "fixed below gross", gross: 18000, discountTyp: "FIXED", value: 5000, expected: 5000},
		{name: "fixed equals gross", gross: 5000, discountTyp: "FIXED", value: 5000, expected: 5000},
		{name: "fixed capped at gross", gross: 5000, discountTyp: "FIXED", value: 9000, expected: 5000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := computeDiscount(tc.gross, tc.discountTyp, tc.value)
			require.NoError(t, err)
			require.Equal(t, tc.expected, got)
			require.GreaterOrEqual(t, got, int64(0))
			require.LessOrEqual(t, got, tc.gross)
		})
	}

	invalid := []struct {
		gross int64
		typ   string
		value int64
	}{
		{gross: -1, typ: "FIXED", value: 1},
		{gross: 100, typ: "FIXED", value: 0},
		{gross: 100, typ: "FIXED", value: -5},
		{gross: 100, typ: "PERCENT", value: 101},
		{gross: 100, typ: "PERCENT", value: 0},
		{gross: 100, typ: "BOGO", value: 10},
		{gross: 100, typ: "", value: 10},
	}
	for _, tc := range invalid {
		_, err := computeDiscount(tc.gross, tc.typ, tc.value)
		require.Error(t, err)
	}

	got, err := multiplyAmount(18000, 3)
	require.NoError(t, err)
	require.Equal(t, int64(54000), got)
	_, err = multiplyAmount(math.MaxInt64, 2)
	require.Error(t, err)
	_, err = multiplyAmount(-1, 2)
	require.Error(t, err)
	_, err = multiplyAmount(1, 0)
	require.Error(t, err)

	got, err = addAmount(18000, 22000)
	require.NoError(t, err)
	require.Equal(t, int64(40000), got)
	_, err = addAmount(math.MaxInt64, 1)
	require.Error(t, err)
	_, err = addAmount(1, -1)
	require.Error(t, err)
}

func TestReceiptNumber(t *testing.T) {
	id := uuid.MustParse("01941000-0000-7000-8000-000000000401")
	got := receiptNumber(id)
	require.Equal(t, "TRX-01941000000070008000000000000401", got)
	require.LessOrEqual(t, len(got), 64)
	require.NotEqual(t, got, receiptNumber(uuid.New()))
}

func TestCursorRoundTrip(t *testing.T) {
	createdAt := time.Date(2026, 12, 29, 13, 14, 15, 123456789, time.FixedZone("WIB", 7*3600))
	id := uuid.New()
	encoded := encodeCursor(createdAt, id)
	require.NotContains(t, encoded, "=")
	require.NotContains(t, encoded, ":")

	decoded, err := decodeCursor(encoded)
	require.NoError(t, err)
	require.Equal(t, createdAt.UTC().Truncate(time.Microsecond), decoded.Time)
	require.Equal(t, id, decoded.ID)

	invalid := []string{
		"",
		"not-base64!",
		encoded + "x",
		"bm90LWEtY3Vyc29y",
	}
	for _, raw := range invalid {
		_, err := decodeCursor(raw)
		require.Error(t, err)
	}
}

func comparableTransaction(actor middleware.AuthContext, intent checkoutIntent) Transaction {
	productA := intent.Items[0].ProductID
	productB := intent.Items[1].ProductID
	return Transaction{
		ID:               intent.ID,
		OutletID:         *actor.OutletID,
		CashierID:        actor.UserID,
		DeviceID:         *actor.DeviceID,
		OrderType:        intent.OrderType,
		DiscountPresetID: intent.DiscountPresetID,
		Items: []TransactionItem{
			{ProductID: &productA, Quantity: intent.Items[0].Quantity},
			{ProductID: &productB, Quantity: intent.Items[1].Quantity},
		},
		Payments: []Payment{{
			Method:         intent.PaymentMethod,
			ReceivedAmount: intent.ReceivedAmount,
			Status:         "PAID",
		}},
	}
}

func TestCompareIntentAllowsExactReplay(t *testing.T) {
	req := validCheckoutRequest(t)
	intent, err := parseCheckoutRequest(req)
	require.NoError(t, err)
	tenantID, outletID, deviceID := uuid.New(), uuid.New(), uuid.New()
	actor := middleware.AuthContext{
		UserID: uuid.New(), Role: platform.RoleCashier, TenantID: &tenantID, OutletID: &outletID, DeviceID: &deviceID,
	}
	existing := comparableTransaction(actor, intent)

	require.NoError(t, compareIntent(actor, intent, existing))

	// Stored item order is irrelevant.
	existing.Items[0], existing.Items[1] = existing.Items[1], existing.Items[0]
	require.NoError(t, compareIntent(actor, intent, existing))
}

func TestCompareIntentDetectsConflicts(t *testing.T) {
	req := validCheckoutRequest(t)
	intent, err := parseCheckoutRequest(req)
	require.NoError(t, err)
	tenantID, outletID, deviceID := uuid.New(), uuid.New(), uuid.New()
	actor := middleware.AuthContext{
		UserID: uuid.New(), Role: platform.RoleCashier, TenantID: &tenantID, OutletID: &outletID, DeviceID: &deviceID,
	}

	cases := []struct {
		name   string
		mutate func(*Transaction)
	}{
		{name: "different cashier", mutate: func(tx *Transaction) { tx.CashierID = uuid.New() }},
		{name: "different outlet", mutate: func(tx *Transaction) { tx.OutletID = uuid.New() }},
		{name: "different device", mutate: func(tx *Transaction) { tx.DeviceID = uuid.New() }},
		{name: "different order type", mutate: func(tx *Transaction) { tx.OrderType = "TAKEAWAY" }},
		{name: "missing discount", mutate: func(tx *Transaction) { tx.DiscountPresetID = nil }},
		{name: "different discount", mutate: func(tx *Transaction) { id := uuid.New(); tx.DiscountPresetID = &id }},
		{name: "different item count", mutate: func(tx *Transaction) { tx.Items = tx.Items[:1] }},
		{name: "nil stored product", mutate: func(tx *Transaction) { tx.Items[0].ProductID = nil }},
		{name: "duplicate stored product", mutate: func(tx *Transaction) { tx.Items[1].ProductID = tx.Items[0].ProductID }},
		{name: "different quantity", mutate: func(tx *Transaction) { tx.Items[0].Quantity++ }},
		{name: "different product", mutate: func(tx *Transaction) { id := uuid.New(); tx.Items[0].ProductID = &id }},
		{name: "no payment", mutate: func(tx *Transaction) { tx.Payments = nil }},
		{name: "two payments", mutate: func(tx *Transaction) { tx.Payments = append(tx.Payments, tx.Payments[0]) }},
		{name: "different method", mutate: func(tx *Transaction) { tx.Payments[0].Method = "QRIS" }},
		{name: "different received", mutate: func(tx *Transaction) { tx.Payments[0].ReceivedAmount++ }},
		{name: "not paid", mutate: func(tx *Transaction) { tx.Payments[0].Status = "PENDING" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			existing := comparableTransaction(actor, intent)
			tc.mutate(&existing)
			require.ErrorIs(t, compareIntent(actor, intent, existing), ErrIdempotencyConflict)
		})
	}
}

func TestListAndGetValidateBeforeDatabase(t *testing.T) {
	tenantID, outletID, deviceID := uuid.New(), uuid.New(), uuid.New()
	svc := NewService(nil)

	owner := middleware.AuthContext{UserID: uuid.New(), Role: platform.RoleOwner, TenantID: &tenantID}
	_, err := svc.List(t.Context(), owner, ListFilter{})
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrValidation)

	noTenant := owner
	noTenant.TenantID = nil
	_, err = svc.List(t.Context(), noTenant, ListFilter{})
	require.ErrorIs(t, err, ErrForbidden)
	_, err = svc.Get(t.Context(), noTenant, uuid.New())
	require.ErrorIs(t, err, ErrForbidden)

	admin := middleware.AuthContext{UserID: uuid.New(), Role: platform.RolePlatformAdmin}
	_, err = svc.List(t.Context(), admin, ListFilter{})
	require.ErrorIs(t, err, ErrForbidden)

	cashier := middleware.AuthContext{
		UserID: uuid.New(), Role: platform.RoleCashier, TenantID: &tenantID, OutletID: &outletID, DeviceID: &deviceID,
	}
	withCursorNilID := &Cursor{Time: time.Now(), ID: uuid.Nil}
	invalids := []ListFilter{
		{Limit: -1},
		{Limit: maxListLimit + 1},
		{Status: "UNKNOWN"},
		{Method: "TRANSFER"},
		{OfflineFlag: "YES"},
		{Query: strings.Repeat("x", maxQueryLength+1)},
		{From: ptrTime(time.Now()), To: ptrTime(time.Now().Add(-time.Hour))},
		{Cursor: withCursorNilID},
	}
	for _, filter := range invalids {
		_, err := svc.List(t.Context(), owner, filter)
		require.ErrorIs(t, err, ErrValidation)
	}

	noUser := cashier
	noUser.UserID = uuid.Nil
	_, err = svc.List(t.Context(), noUser, ListFilter{})
	require.ErrorIs(t, err, ErrUnauthorized)
	_, err = svc.Get(t.Context(), noUser, uuid.New())
	require.ErrorIs(t, err, ErrUnauthorized)

	_, err = svc.Get(t.Context(), cashier, uuid.Nil)
	require.ErrorIs(t, err, ErrValidation)

	validFilter := ListFilter{Status: "completed", Method: "cash", OfflineFlag: "none", Query: "TRX", Limit: 10}
	_, err = svc.List(t.Context(), cashier, validFilter)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrValidation)
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestCheckoutRejectsNonCashierAndMissingClaims(t *testing.T) {
	req := validCheckoutRequest(t)
	svc := NewService(nil)
	tenantID := uuid.New()
	_, err := svc.Checkout(t.Context(), middleware.AuthContext{
		UserID: uuid.New(), Role: platform.RoleOwner, TenantID: &tenantID,
	}, req, "127.0.0.1")
	require.ErrorIs(t, err, ErrForbidden)

	_, err = svc.Checkout(t.Context(), middleware.AuthContext{
		UserID: uuid.New(), Role: platform.RoleCashier,
	}, req, "127.0.0.1")
	require.ErrorIs(t, err, ErrUnauthorized)

	cashier := middleware.AuthContext{
		UserID: uuid.New(), Role: platform.RoleCashier, TenantID: &tenantID, OutletID: &tenantID, DeviceID: &tenantID,
	}
	req.Items = nil
	_, err = svc.Checkout(t.Context(), cashier, req, "127.0.0.1")
	require.ErrorIs(t, err, ErrValidation)
}

func TestTransactionErrorMappings(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "validation", err: validationError("items are empty"), status: http.StatusBadRequest, message: "items are empty"},
		{name: "validation plain", err: ErrValidation, status: http.StatusBadRequest, message: "Invalid request"},
		{name: "unauthorized", err: ErrUnauthorized, status: http.StatusUnauthorized, message: "Unauthorized"},
		{name: "forbidden", err: ErrForbidden, status: http.StatusForbidden, message: "Forbidden"},
		{name: "device inactive", err: ErrDeviceInactive, status: http.StatusForbidden, message: "Device is not active"},
		{name: "not found", err: ErrNotFound, status: http.StatusNotFound, message: "Not Found"},
		{name: "conflict", err: ErrIdempotencyConflict, status: http.StatusConflict, message: "Transaction ID already exists with different data"},
		{name: "cancelled", err: context.Canceled, status: http.StatusServiceUnavailable, message: "Service Unavailable"},
		{name: "deadline", err: context.DeadlineExceeded, status: http.StatusServiceUnavailable, message: "Service Unavailable"},
		{name: "internal", err: errors.New("postgres: relation does not exist"), status: http.StatusInternalServerError, message: "Internal Server Error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.status, HTTPStatus(tc.err))
			require.Equal(t, tc.message, publicMessage(tc.err))
		})
	}
}
