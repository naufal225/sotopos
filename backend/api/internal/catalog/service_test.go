package catalog

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/platform"
)

type fakeStore struct {
	categories      []sqlcgen.ListActiveCategoriesRow
	catalogProducts []sqlcgen.ListActiveCatalogProductsRow
	products        []sqlcgen.ListProductsRow
	product         sqlcgen.GetProductByIDRow
	presets         []sqlcgen.ListActiveDiscountPresetsRow
	err             error

	lastListProductsParams sqlcgen.ListProductsParams
	lastGetProductParams   sqlcgen.GetProductByIDParams
	lastTenantID           uuid.UUID
	listProductsCalled     bool
}

func (f *fakeStore) ListActiveCategories(_ context.Context, tenantID uuid.UUID) ([]sqlcgen.ListActiveCategoriesRow, error) {
	f.lastTenantID = tenantID
	return f.categories, f.err
}

func (f *fakeStore) ListActiveCatalogProducts(_ context.Context, tenantID uuid.UUID) ([]sqlcgen.ListActiveCatalogProductsRow, error) {
	f.lastTenantID = tenantID
	return f.catalogProducts, f.err
}

func (f *fakeStore) ListProducts(_ context.Context, arg sqlcgen.ListProductsParams) ([]sqlcgen.ListProductsRow, error) {
	f.lastListProductsParams = arg
	f.listProductsCalled = true
	return f.products, f.err
}

func (f *fakeStore) GetProductByID(_ context.Context, arg sqlcgen.GetProductByIDParams) (sqlcgen.GetProductByIDRow, error) {
	f.lastGetProductParams = arg
	return f.product, f.err
}

func (f *fakeStore) ListActiveDiscountPresets(_ context.Context, tenantID uuid.UUID) ([]sqlcgen.ListActiveDiscountPresetsRow, error) {
	f.lastTenantID = tenantID
	return f.presets, f.err
}

func TestGetCatalogCombinesActiveData(t *testing.T) {
	tenantID := uuid.New()
	categoryID := uuid.New()
	productID := uuid.New()
	presetID := uuid.New()
	store := &fakeStore{
		categories: []sqlcgen.ListActiveCategoriesRow{{ID: categoryID, Name: "Soto", SortOrder: 1, IsActive: true}},
		catalogProducts: []sqlcgen.ListActiveCatalogProductsRow{{
			ID: productID, CategoryID: categoryID, CategoryName: "Soto", Sku: "SOT-AYM",
			Name: "Soto Ayam", Price: 18000, ImageUrl: "/static/products/soto-ayam.jpg", IsActive: true, Version: 1,
		}},
		presets: []sqlcgen.ListActiveDiscountPresetsRow{{
			ID: presetID, Name: "Promo 5%", DiscountType: "PERCENT", Value: 5, IsActive: true,
		}},
	}
	svc := NewService(store)

	got, err := svc.GetCatalog(t.Context(), tenantID)
	require.NoError(t, err)
	require.Equal(t, tenantID, store.lastTenantID)
	require.Equal(t, []Category{{ID: categoryID, Name: "Soto", SortOrder: 1, IsActive: true}}, got.Categories)
	require.Equal(t, []Product{{
		ID: productID, CategoryID: categoryID, CategoryName: "Soto", SKU: "SOT-AYM",
		Name: "Soto Ayam", Price: 18000, ImageURL: "/static/products/soto-ayam.jpg", IsActive: true, Version: 1,
	}}, got.Products)
	require.Equal(t, []DiscountPreset{{
		ID: presetID, Name: "Promo 5%", DiscountType: "PERCENT", Value: 5, IsActive: true,
	}}, got.DiscountPresets)
}

func TestGetCatalogReturnsEmptySlicesNotNull(t *testing.T) {
	svc := NewService(&fakeStore{})
	got, err := svc.GetCatalog(t.Context(), uuid.New())
	require.NoError(t, err)
	require.NotNil(t, got.Categories)
	require.NotNil(t, got.Products)
	require.NotNil(t, got.DiscountPresets)
	require.Empty(t, got.Categories)
	require.Empty(t, got.Products)
	require.Empty(t, got.DiscountPresets)
}

func TestCatalogValidatesTenantAndContext(t *testing.T) {
	store := &fakeStore{}
	svc := NewService(store)

	_, err := svc.GetCatalog(t.Context(), uuid.Nil)
	require.ErrorIs(t, err, ErrForbidden)
	_, err = svc.ListCategories(t.Context(), uuid.Nil)
	require.ErrorIs(t, err, ErrForbidden)
	_, err = svc.ListProducts(t.Context(), uuid.Nil, platform.RoleOwner, ProductFilter{})
	require.ErrorIs(t, err, ErrForbidden)
	_, err = svc.GetProduct(t.Context(), uuid.Nil, platform.RoleOwner, uuid.New())
	require.ErrorIs(t, err, ErrForbidden)
	_, err = svc.ListDiscountPresets(t.Context(), uuid.Nil)
	require.ErrorIs(t, err, ErrForbidden)
	require.Zero(t, store.lastTenantID)

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = svc.GetCatalog(cancelled, uuid.New())
	require.ErrorIs(t, err, context.Canceled)
}

func TestCatalogFailsWithoutStore(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.GetCatalog(t.Context(), uuid.New())
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrValidation)
	_, err = svc.ListProducts(t.Context(), uuid.New(), platform.RoleOwner, ProductFilter{})
	require.Error(t, err)
}

func TestListProductsDefaultsAndRoleFiltering(t *testing.T) {
	tenantID := uuid.New()
	categoryID := uuid.New()
	store := &fakeStore{products: []sqlcgen.ListProductsRow{{
		ID: uuid.New(), CategoryID: categoryID, CategoryName: "Soto", Sku: "SOT-AYM",
		Name: "Soto Ayam", Price: 18000, ImageUrl: "", IsActive: true, Version: 2,
	}}}
	svc := NewService(store)

	got, err := svc.ListProducts(t.Context(), tenantID, platform.RoleCashier, ProductFilter{
		Query: "  soto  ", CategoryID: &categoryID,
	})
	require.NoError(t, err)
	require.True(t, store.listProductsCalled)
	require.Equal(t, tenantID, store.lastListProductsParams.TenantID)
	require.True(t, store.lastListProductsParams.IsActive)
	require.Equal(t, "soto", store.lastListProductsParams.Q.String)
	require.True(t, store.lastListProductsParams.Q.Valid)
	require.Equal(t, uuid.NullUUID{UUID: categoryID, Valid: true}, store.lastListProductsParams.CategoryID)
	require.Len(t, got.Products, 1)
	require.Equal(t, "SOT-AYM", got.Products[0].SKU)

	falseValue := false
	_, err = svc.ListProducts(t.Context(), tenantID, platform.RoleOwner, ProductFilter{IsActive: &falseValue})
	require.NoError(t, err)
	require.False(t, store.lastListProductsParams.IsActive)

	store.listProductsCalled = false
	_, err = svc.ListProducts(t.Context(), tenantID, platform.RoleCashier, ProductFilter{IsActive: &falseValue})
	require.ErrorIs(t, err, ErrForbidden)
	require.False(t, store.listProductsCalled)

	trueValue := true
	_, err = svc.ListProducts(t.Context(), tenantID, platform.RoleCashier, ProductFilter{IsActive: &trueValue})
	require.NoError(t, err)
	require.True(t, store.lastListProductsParams.IsActive)
}

func TestListProductsRejectsLongQuery(t *testing.T) {
	store := &fakeStore{}
	svc := NewService(store)
	_, err := svc.ListProducts(t.Context(), uuid.New(), platform.RoleOwner, ProductFilter{Query: "x"})
	require.NoError(t, err)
	require.True(t, store.listProductsCalled)

	store.listProductsCalled = false
	_, err = svc.ListProducts(t.Context(), uuid.New(), platform.RoleOwner, ProductFilter{
		Query: strings.Repeat("x", maxSearchQueryLength+1),
	})
	require.ErrorIs(t, err, ErrValidation)
	require.False(t, store.listProductsCalled)
}

func TestGetProductHidesInactiveFromCashier(t *testing.T) {
	tenantID := uuid.New()
	productID := uuid.New()
	store := &fakeStore{product: sqlcgen.GetProductByIDRow{
		ID: productID, CategoryID: uuid.New(), CategoryName: "Soto", Sku: "SOT-ARS",
		Name: "Soto Arsip", Price: 19000, ImageUrl: "", IsActive: false, Version: 1,
	}}
	svc := NewService(store)

	_, err := svc.GetProduct(t.Context(), tenantID, platform.RoleCashier, productID)
	require.ErrorIs(t, err, ErrNotFound)
	require.Equal(t, sqlcgen.GetProductByIDParams{ID: productID, TenantID: tenantID}, store.lastGetProductParams)

	got, err := svc.GetProduct(t.Context(), tenantID, platform.RoleOwner, productID)
	require.NoError(t, err)
	require.False(t, got.IsActive)
	require.Equal(t, "Soto Arsip", got.Name)

	_, err = svc.GetProduct(t.Context(), tenantID, platform.RoleOwner, uuid.Nil)
	require.ErrorIs(t, err, ErrValidation)
	require.Equal(t, productID, store.lastGetProductParams.ID)
}

func TestCatalogWrapsStoreErrorsAndMapsNoRows(t *testing.T) {
	storeErr := errors.New("connection lost")
	svc := NewService(&fakeStore{err: storeErr})
	_, err := svc.ListCategories(t.Context(), uuid.New())
	require.ErrorIs(t, err, storeErr)
	require.Equal(t, 500, HTTPStatus(err))
	require.Equal(t, "Internal Server Error", publicMessage(err))

	svc = NewService(&fakeStore{err: pgx.ErrNoRows})
	_, err = svc.GetProduct(t.Context(), uuid.New(), platform.RoleOwner, uuid.New())
	require.ErrorIs(t, err, ErrNotFound)
	require.Equal(t, 404, HTTPStatus(err))
}

func TestCatalogValidationErrorMessagesAreSafe(t *testing.T) {
	err := validationError("q is too long")
	require.ErrorIs(t, err, ErrValidation)
	require.Equal(t, "q is too long", publicMessage(err))
	require.Equal(t, 400, HTTPStatus(err))
}
