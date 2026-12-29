package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/platform"
)

const maxSearchQueryLength = 100

type Store interface {
	ListActiveCategories(ctx context.Context, tenantID uuid.UUID) ([]sqlcgen.ListActiveCategoriesRow, error)
	ListActiveCatalogProducts(ctx context.Context, tenantID uuid.UUID) ([]sqlcgen.ListActiveCatalogProductsRow, error)
	ListProducts(ctx context.Context, arg sqlcgen.ListProductsParams) ([]sqlcgen.ListProductsRow, error)
	GetProductByID(ctx context.Context, arg sqlcgen.GetProductByIDParams) (sqlcgen.GetProductByIDRow, error)
	ListActiveDiscountPresets(ctx context.Context, tenantID uuid.UUID) ([]sqlcgen.ListActiveDiscountPresetsRow, error)
}

type Service interface {
	GetCatalog(ctx context.Context, tenantID uuid.UUID) (CatalogResponse, error)
	ListCategories(ctx context.Context, tenantID uuid.UUID) (CategoriesResponse, error)
	ListProducts(ctx context.Context, tenantID uuid.UUID, role string, filter ProductFilter) (ProductsResponse, error)
	GetProduct(ctx context.Context, tenantID uuid.UUID, role string, id uuid.UUID) (Product, error)
	ListDiscountPresets(ctx context.Context, tenantID uuid.UUID) (DiscountPresetsResponse, error)
}

type service struct {
	store Store
}

func NewService(store Store) Service {
	return &service{store: store}
}

func (s *service) GetCatalog(ctx context.Context, tenantID uuid.UUID) (CatalogResponse, error) {
	if err := validateTenant(ctx, tenantID); err != nil {
		return CatalogResponse{}, err
	}
	if s.store == nil {
		return CatalogResponse{}, errors.New("catalog store is not configured")
	}

	categories, err := s.ListCategories(ctx, tenantID)
	if err != nil {
		return CatalogResponse{}, err
	}
	products, err := s.listActiveProducts(ctx, tenantID)
	if err != nil {
		return CatalogResponse{}, err
	}
	presets, err := s.ListDiscountPresets(ctx, tenantID)
	if err != nil {
		return CatalogResponse{}, err
	}
	return CatalogResponse{
		Categories:      categories.Categories,
		Products:        products.Products,
		DiscountPresets: presets.DiscountPresets,
	}, nil
}

func (s *service) ListCategories(ctx context.Context, tenantID uuid.UUID) (CategoriesResponse, error) {
	if err := validateTenant(ctx, tenantID); err != nil {
		return CategoriesResponse{}, err
	}
	if s.store == nil {
		return CategoriesResponse{}, errors.New("catalog store is not configured")
	}
	rows, err := s.store.ListActiveCategories(ctx, tenantID)
	if err != nil {
		return CategoriesResponse{}, fmt.Errorf("list active categories: %w", err)
	}
	categories := make([]Category, 0, len(rows))
	for _, row := range rows {
		categories = append(categories, Category{
			ID:        row.ID,
			Name:      row.Name,
			SortOrder: row.SortOrder,
			IsActive:  row.IsActive,
		})
	}
	return CategoriesResponse{Categories: categories}, nil
}

func (s *service) ListProducts(
	ctx context.Context,
	tenantID uuid.UUID,
	role string,
	filter ProductFilter,
) (ProductsResponse, error) {
	if err := validateTenant(ctx, tenantID); err != nil {
		return ProductsResponse{}, err
	}
	query := strings.TrimSpace(filter.Query)
	if len(query) > maxSearchQueryLength {
		return ProductsResponse{}, validationError(
			fmt.Sprintf("q must not exceed %d characters", maxSearchQueryLength),
		)
	}
	if s.store == nil {
		return ProductsResponse{}, errors.New("catalog store is not configured")
	}

	isActive := true
	if filter.IsActive != nil {
		if role == platform.RoleOwner {
			isActive = *filter.IsActive
		} else if !*filter.IsActive {
			return ProductsResponse{}, ErrForbidden
		}
	}

	params := sqlcgen.ListProductsParams{
		TenantID: tenantID,
		IsActive: isActive,
		Q:        textValue(query),
	}
	if filter.CategoryID != nil {
		params.CategoryID = uuid.NullUUID{UUID: *filter.CategoryID, Valid: true}
	}
	rows, err := s.store.ListProducts(ctx, params)
	if err != nil {
		return ProductsResponse{}, fmt.Errorf("list products: %w", err)
	}
	products := make([]Product, 0, len(rows))
	for _, row := range rows {
		products = append(products, Product{
			ID:           row.ID,
			CategoryID:   row.CategoryID,
			CategoryName: row.CategoryName,
			SKU:          row.Sku,
			Name:         row.Name,
			Price:        row.Price,
			ImageURL:     row.ImageUrl,
			IsActive:     row.IsActive,
			Version:      row.Version,
		})
	}
	return ProductsResponse{Products: products}, nil
}

func (s *service) GetProduct(ctx context.Context, tenantID uuid.UUID, role string, id uuid.UUID) (Product, error) {
	if err := validateTenant(ctx, tenantID); err != nil {
		return Product{}, err
	}
	if id == uuid.Nil {
		return Product{}, validationError("product id is invalid")
	}
	if s.store == nil {
		return Product{}, errors.New("catalog store is not configured")
	}
	row, err := s.store.GetProductByID(ctx, sqlcgen.GetProductByIDParams{
		ID:       id,
		TenantID: tenantID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Product{}, ErrNotFound
		}
		return Product{}, fmt.Errorf("get product by id: %w", err)
	}
	if role != platform.RoleOwner && !row.IsActive {
		return Product{}, ErrNotFound
	}
	return Product{
		ID:           row.ID,
		CategoryID:   row.CategoryID,
		CategoryName: row.CategoryName,
		SKU:          row.Sku,
		Name:         row.Name,
		Price:        row.Price,
		ImageURL:     row.ImageUrl,
		IsActive:     row.IsActive,
		Version:      row.Version,
	}, nil
}

func (s *service) ListDiscountPresets(ctx context.Context, tenantID uuid.UUID) (DiscountPresetsResponse, error) {
	if err := validateTenant(ctx, tenantID); err != nil {
		return DiscountPresetsResponse{}, err
	}
	if s.store == nil {
		return DiscountPresetsResponse{}, errors.New("catalog store is not configured")
	}
	rows, err := s.store.ListActiveDiscountPresets(ctx, tenantID)
	if err != nil {
		return DiscountPresetsResponse{}, fmt.Errorf("list active discount presets: %w", err)
	}
	presets := make([]DiscountPreset, 0, len(rows))
	for _, row := range rows {
		presets = append(presets, DiscountPreset{
			ID:           row.ID,
			Name:         row.Name,
			DiscountType: row.DiscountType,
			Value:        row.Value,
			IsActive:     row.IsActive,
		})
	}
	return DiscountPresetsResponse{DiscountPresets: presets}, nil
}

func (s *service) listActiveProducts(ctx context.Context, tenantID uuid.UUID) (ProductsResponse, error) {
	rows, err := s.store.ListActiveCatalogProducts(ctx, tenantID)
	if err != nil {
		return ProductsResponse{}, fmt.Errorf("list active catalog products: %w", err)
	}
	products := make([]Product, 0, len(rows))
	for _, row := range rows {
		products = append(products, Product{
			ID:           row.ID,
			CategoryID:   row.CategoryID,
			CategoryName: row.CategoryName,
			SKU:          row.Sku,
			Name:         row.Name,
			Price:        row.Price,
			ImageURL:     row.ImageUrl,
			IsActive:     row.IsActive,
			Version:      row.Version,
		})
	}
	return ProductsResponse{Products: products}, nil
}

func validateTenant(ctx context.Context, tenantID uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if tenantID == uuid.Nil {
		return ErrForbidden
	}
	return nil
}

func textValue(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}
