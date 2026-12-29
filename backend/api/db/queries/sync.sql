-- SotoPOS Fase 3 — SQLC Queries for Offline-First Sync Engine
-- Simpan di: backend/api/db/queries/sync.sql
-- Lalu jalankan: sqlc generate
--
-- Seluruh query mengikuti konvensi transactions.sql:
-- - Wajib filter tenant_id pada setiap akses data tenant
-- - Cast enum via ::text::<enum_name> dan inet via NULLIF($x::text, '')::inet
-- - Idempotent offline push via ON CONFLICT (id) DO NOTHING

-- name: InsertOfflineTransactionIfAbsent :execrows
INSERT INTO transactions (
    id,
    tenant_id,
    outlet_id,
    cashier_id,
    device_id,
    receipt_number,
    order_type,
    status,
    gross_amount,
    discount_preset_id,
    discount_name,
    discount_amount,
    net_amount,
    origin,
    offline_flag,
    created_at_device,
    received_at_server,
    device_name,
    created_ip_device,
    sync_request_ip,
    wifi_ssid,
    latitude,
    longitude,
    location_status
)
VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7::text::order_type,
    'COMPLETED',
    $8,
    $9,
    $10,
    $11,
    $12,
    'OFFLINE',
    $13::text::offline_flag,
    $14,
    $15,
    $16,
    NULLIF($17::text, '')::inet,
    NULLIF($18::text, '')::inet,
    $19,
    $20,
    $21,
    $22::text::location_status
)
ON CONFLICT (id) DO NOTHING;

-- name: InsertVoidRequestIfAbsent :execrows
INSERT INTO void_requests (
    id,
    tenant_id,
    outlet_id,
    transaction_id,
    requested_by,
    reason,
    status,
    requested_at
)
SELECT
    $1,
    $2,
    $3,
    t.id,
    $5,
    $6,
    'PENDING',
    $7
FROM transactions t
WHERE t.id = $4
  AND t.tenant_id = $2
ON CONFLICT DO NOTHING;

-- name: InsertOfflineAuditLogIfAbsent :execrows
INSERT INTO audit_logs (
    id,
    tenant_id,
    outlet_id,
    actor_user_id,
    device_id,
    device_name,
    action,
    entity_type,
    entity_id,
    before_data,
    after_data,
    reason,
    client_ip,
    device_ip,
    wifi_ssid,
    latitude,
    longitude,
    location_status,
    origin,
    correlation_id,
    created_at_device,
    received_at_server
)
VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8,
    $9,
    $10,
    $11,
    $12,
    NULLIF($13::text, '')::inet,
    NULLIF($14::text, '')::inet,
    $15,
    $16,
    $17,
    $18::text::location_status,
    'OFFLINE',
    $19,
    $20,
    $21
)
ON CONFLICT (id) DO NOTHING;

-- name: InsertSyncBatchIfAbsent :exec
INSERT INTO sync_batches (
    id,
    tenant_id,
    outlet_id,
    device_id,
    record_count,
    accepted_count,
    flagged_count,
    failed_count,
    sync_request_ip,
    wifi_ssid,
    received_at_server
)
VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8,
    NULLIF($9::text, '')::inet,
    $10,
    $11
)
ON CONFLICT (id) DO NOTHING;

-- name: UpdateDeviceSyncMeta :exec
UPDATE devices
SET last_ip        = COALESCE(NULLIF($3::text, '')::inet, last_ip),
    last_wifi_ssid = COALESCE(NULLIF($4::text, ''), last_wifi_ssid),
    last_seen_at   = $5,
    last_synced_at = $5
WHERE id = $1
  AND tenant_id = $2;

-- name: NotifyOwnersFlaggedTx :exec
INSERT INTO notifications (
    tenant_id,
    user_id,
    title,
    body,
    type,
    entity_type,
    entity_id
)
SELECT
    $1,
    u.id,
    'Transaksi Offline Setelah Akun Nonaktif',
    'Transaksi ' || $3::text || ' diterima saat sinkronisasi setelah akun kasir dinonaktifkan. Mohon ditinjau.',
    'OFFLINE_AFTER_DEACTIVATION',
    'transaction',
    $2
FROM users u
WHERE u.tenant_id = $1
  AND u.role = 'OWNER'
  AND u.is_active = TRUE;

-- name: ListCategoriesSince :many
SELECT
    id,
    name,
    sort_order,
    is_active,
    updated_at
FROM categories
WHERE tenant_id = $1
  AND (sqlc.narg('since')::timestamptz IS NULL OR updated_at > sqlc.narg('since')::timestamptz)
ORDER BY sort_order, name, id;

-- name: ListProductsSince :many
SELECT
    id,
    category_id,
    sku,
    name,
    price,
    image_url,
    is_active,
    version,
    updated_at
FROM products
WHERE tenant_id = $1
  AND (sqlc.narg('since')::timestamptz IS NULL OR updated_at > sqlc.narg('since')::timestamptz)
ORDER BY name, id;

-- name: ListDiscountPresetsSince :many
SELECT
    id,
    name,
    discount_type::text AS discount_type,
    value,
    is_active,
    updated_at
FROM discount_presets
WHERE tenant_id = $1
  AND (sqlc.narg('since')::timestamptz IS NULL OR updated_at > sqlc.narg('since')::timestamptz)
ORDER BY name, id;

-- name: ListVoidUpdatesSince :many
SELECT
    id,
    transaction_id,
    status::text AS status,
    COALESCE(review_note, '')::text AS review_note,
    reviewed_at
FROM void_requests
WHERE tenant_id = $1
  AND requested_by = $2
  AND (sqlc.narg('since')::timestamptz IS NULL OR updated_at > sqlc.narg('since')::timestamptz)
ORDER BY updated_at ASC, id ASC;

-- name: GetLastSyncBatch :one
SELECT
    id,
    record_count,
    accepted_count,
    flagged_count,
    failed_count,
    received_at_server
FROM sync_batches
WHERE tenant_id = $1
  AND device_id = $2
ORDER BY received_at_server DESC, id DESC
LIMIT 1;