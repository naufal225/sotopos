-- name: InsertTransactionIfAbsent :execrows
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
    sqlc.arg(id),
    sqlc.arg(tenant_id),
    sqlc.arg(outlet_id),
    sqlc.arg(cashier_id),
    sqlc.arg(device_id),
    sqlc.arg(receipt_number),
    sqlc.arg(order_type)::text::order_type,
    'COMPLETED',
    sqlc.arg(gross_amount),
    sqlc.narg(discount_preset_id),
    sqlc.narg(discount_name),
    sqlc.arg(discount_amount),
    sqlc.arg(net_amount),
    'ONLINE',
    'NONE',
    sqlc.arg(created_at_device),
    NOW(),
    sqlc.narg(device_name),
    NULLIF(sqlc.narg(created_ip_device)::text, '')::inet,
    NULLIF(sqlc.narg(sync_request_ip)::text, '')::inet,
    sqlc.narg(wifi_ssid),
    sqlc.narg(latitude),
    sqlc.narg(longitude),
    sqlc.arg(location_status)::text::location_status
)
ON CONFLICT (id) DO NOTHING;

-- name: GetTransactionDetail :one
SELECT
    id,
    tenant_id,
    outlet_id,
    cashier_id,
    device_id,
    receipt_number,
    order_type::text AS order_type,
    status::text AS status,
    gross_amount,
    discount_preset_id,
    COALESCE(discount_name, '')::text AS discount_name,
    discount_amount,
    net_amount,
    origin::text AS origin,
    offline_flag::text AS offline_flag,
    created_at_device,
    received_at_server,
    COALESCE(device_name, '')::text AS device_name,
    COALESCE(host(created_ip_device), '')::text AS created_ip_device,
    COALESCE(host(sync_request_ip), '')::text AS sync_request_ip,
    COALESCE(wifi_ssid, '')::text AS wifi_ssid,
    latitude,
    longitude,
    location_status::text AS location_status,
    created_at,
    updated_at
FROM transactions
WHERE id = sqlc.arg(id)
  AND tenant_id = sqlc.arg(tenant_id)
LIMIT 1;

-- name: InsertTransactionItem :exec
INSERT INTO transaction_items (
    id,
    transaction_id,
    product_id,
    product_name,
    category_name,
    unit_price,
    quantity,
    line_total
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(transaction_id),
    sqlc.narg(product_id),
    sqlc.arg(product_name),
    sqlc.arg(category_name),
    sqlc.arg(unit_price),
    sqlc.arg(quantity),
    sqlc.arg(line_total)
);

-- name: ListTransactionItemsByTransactionID :many
SELECT
    id,
    product_id,
    product_name,
    category_name,
    unit_price,
    quantity,
    line_total
FROM transaction_items ti
WHERE ti.transaction_id = sqlc.arg(transaction_id)
  AND EXISTS (
      SELECT 1 FROM transactions t
      WHERE t.id = ti.transaction_id
        AND t.tenant_id = sqlc.arg(tenant_id)
  )
ORDER BY ti.product_name, ti.id;

-- name: InsertPayment :exec
INSERT INTO payments (
    id,
    tenant_id,
    transaction_id,
    method,
    amount,
    received_amount,
    change_amount,
    status,
    paid_at
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(tenant_id),
    sqlc.arg(transaction_id),
    sqlc.arg(method)::text::payment_method,
    sqlc.arg(amount),
    sqlc.arg(received_amount),
    sqlc.arg(change_amount),
    'PAID',
    NOW()
);

-- name: ListPaymentsByTransactionID :many
SELECT
    id,
    method::text AS method,
    amount,
    received_amount,
    change_amount,
    status::text AS status,
    paid_at
FROM payments pm
WHERE pm.transaction_id = sqlc.arg(transaction_id)
  AND EXISTS (
      SELECT 1 FROM transactions t
      WHERE t.id = pm.transaction_id
        AND t.tenant_id = sqlc.arg(tenant_id)
  )
ORDER BY pm.created_at, pm.id;

-- name: ListTransactions :many
SELECT
    t.id,
    t.tenant_id,
    t.outlet_id,
    t.cashier_id,
    t.device_id,
    t.receipt_number,
    t.order_type::text AS order_type,
    t.status::text AS status,
    t.gross_amount,
    t.discount_amount,
    t.net_amount,
    t.origin::text AS origin,
    t.offline_flag::text AS offline_flag,
    t.created_at_device,
    t.received_at_server
FROM transactions t
WHERE t.tenant_id = sqlc.arg(tenant_id)
  AND (sqlc.narg(cashier_id)::uuid IS NULL OR t.cashier_id = sqlc.narg(cashier_id))
  AND (sqlc.narg(outlet_id)::uuid IS NULL OR t.outlet_id = sqlc.narg(outlet_id))
  AND (sqlc.narg(status)::text IS NULL OR t.status = sqlc.narg(status)::text::transaction_status)
  AND (sqlc.narg(offline_flag)::text IS NULL OR t.offline_flag = sqlc.narg(offline_flag)::text::offline_flag)
  AND (
      sqlc.narg(method)::text IS NULL
      OR EXISTS (
          SELECT 1
          FROM payments pm
          WHERE pm.transaction_id = t.id
            AND pm.method = sqlc.narg(method)::text::payment_method
      )
  )
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR t.created_at_device >= sqlc.narg(from_time)::timestamptz)
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR t.created_at_device <= sqlc.narg(to_time)::timestamptz)
  AND (
      sqlc.narg(q)::text IS NULL
      OR t.receipt_number ILIKE '%' || sqlc.narg(q)::text || '%'
  )
  AND (
      sqlc.narg(cursor_time)::timestamptz IS NULL
      OR (t.created_at_device, t.id) < (
          sqlc.narg(cursor_time)::timestamptz,
          sqlc.narg(cursor_id)::uuid
      )
  )
ORDER BY t.created_at_device DESC, t.id DESC
LIMIT sqlc.arg(limit_count);

-- name: ListVoidRequestsByTransactionID :many
SELECT
    id,
    status::text AS status,
    reason,
    requested_at,
    COALESCE(review_note, '')::text AS review_note,
    reviewed_at
FROM void_requests
WHERE transaction_id = sqlc.arg(transaction_id)
  AND tenant_id = sqlc.arg(tenant_id)
ORDER BY requested_at DESC, id DESC;
