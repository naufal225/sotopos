package catalog

import "github.com/google/uuid"

type Category struct {
	ID        uuid.UUID `json:"id" validate:"required,uuid"`
	Name      string    `json:"name"`
	SortOrder int32     `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
}

type Product struct {
	ID           uuid.UUID `json:"id" validate:"required,uuid"`
	CategoryID   uuid.UUID `json:"category_id" validate:"required,uuid"`
	CategoryName string    `json:"category_name"`
	SKU          string    `json:"sku"`
	Name         string    `json:"name"`
	Price        int64     `json:"price"`
	ImageURL     string    `json:"image_url"`
	IsActive     bool      `json:"is_active"`
	Version      int32     `json:"version"`
}

type DiscountPreset struct {
	ID           uuid.UUID `json:"id" validate:"required,uuid"`
	Name         string    `json:"name"`
	DiscountType string    `json:"discount_type"`
	Value        int64     `json:"value"`
	IsActive     bool      `json:"is_active"`
}

type CatalogResponse struct {
	Categories      []Category       `json:"categories"`
	Products        []Product        `json:"products"`
	DiscountPresets []DiscountPreset `json:"discount_presets"`
}

type CategoriesResponse struct {
	Categories []Category `json:"categories"`
}

type ProductsResponse struct {
	Products []Product `json:"products"`
}

type DiscountPresetsResponse struct {
	DiscountPresets []DiscountPreset `json:"discount_presets"`
}

type ProductFilter struct {
	CategoryID *uuid.UUID
	Query      string
	IsActive   *bool
}

type ErrorResponse struct {
	Error string `json:"error"`
}
