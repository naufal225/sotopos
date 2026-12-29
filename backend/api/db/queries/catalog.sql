-- name: ListActiveCategories :many
SELECT id, name, sort_order, is_active
FROM categories
WHERE tenant_id = sqlc.arg(tenant_id)
  AND is_active = TRUE
ORDER BY sort_order, name;

-- name: ListActiveCatalogProducts :many
SELECT
    p.id,
    p.category_id,
    c.name AS category_name,
    COALESCE(p.sku, '')::text AS sku,
    p.name,
    p.price,
    COALESCE(p.image_url, '')::text AS image_url,
    p.is_active,
    p.version
FROM products p
JOIN categories c
  ON c.id = p.category_id
 AND c.tenant_id = p.tenant_id
 AND c.is_active = TRUE
WHERE p.tenant_id = sqlc.arg(tenant_id)
  AND p.is_active = TRUE
ORDER BY c.sort_order, p.name;

-- name: ListProducts :many
SELECT
    p.id,
    p.category_id,
    c.name AS category_name,
    COALESCE(p.sku, '')::text AS sku,
    p.name,
    p.price,
    COALESCE(p.image_url, '')::text AS image_url,
    p.is_active,
    p.version
FROM products p
JOIN categories c
  ON c.id = p.category_id
 AND c.tenant_id = p.tenant_id
WHERE p.tenant_id = sqlc.arg(tenant_id)
  AND p.is_active = sqlc.arg(is_active)
  AND (sqlc.narg(category_id)::uuid IS NULL OR p.category_id = sqlc.narg(category_id))
  AND (
      sqlc.narg(q)::text IS NULL
      OR p.name ILIKE '%' || sqlc.narg(q)::text || '%'
      OR COALESCE(p.sku, '') ILIKE '%' || sqlc.narg(q)::text || '%'
  )
ORDER BY c.sort_order, p.name;

-- name: GetProductByID :one
SELECT
    p.id,
    p.category_id,
    c.name AS category_name,
    COALESCE(p.sku, '')::text AS sku,
    p.name,
    p.price,
    COALESCE(p.image_url, '')::text AS image_url,
    p.is_active,
    p.version
FROM products p
JOIN categories c
  ON c.id = p.category_id
 AND c.tenant_id = p.tenant_id
WHERE p.id = sqlc.arg(id)
  AND p.tenant_id = sqlc.arg(tenant_id)
LIMIT 1;

-- name: ListActiveDiscountPresets :many
SELECT
    id,
    name,
    discount_type::text AS discount_type,
    value,
    is_active
FROM discount_presets
WHERE tenant_id = sqlc.arg(tenant_id)
  AND is_active = TRUE
ORDER BY name;

-- name: ListProductsForCheckout :many
SELECT
    p.id,
    p.category_id,
    c.name AS category_name,
    p.name,
    p.price
FROM products p
JOIN categories c
  ON c.id = p.category_id
 AND c.tenant_id = p.tenant_id
 AND c.is_active = TRUE
WHERE p.tenant_id = sqlc.arg(tenant_id)
  AND p.id = ANY(sqlc.arg(product_ids)::uuid[])
  AND p.is_active = TRUE;

-- name: GetDiscountPresetForCheckout :one
SELECT
    id,
    name,
    discount_type::text AS discount_type,
    value
FROM discount_presets
WHERE id = sqlc.arg(id)
  AND tenant_id = sqlc.arg(tenant_id)
  AND is_active = TRUE
LIMIT 1;
