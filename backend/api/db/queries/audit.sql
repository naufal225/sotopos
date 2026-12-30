-- name: InsertAuditLog :exec
INSERT INTO audit_logs (
    tenant_id,
    outlet_id,
    actor_user_id,
    device_id,
    device_name,
    action,
    entity_type,
    entity_id,
    reason,
    client_ip,
    device_ip,
    wifi_ssid,
    latitude,
    longitude,
    location_status,
    origin,
    created_at_device
)
VALUES (
    sqlc.narg(tenant_id),
    sqlc.narg(outlet_id),
    sqlc.narg(actor_user_id),
    sqlc.narg(device_id),
    sqlc.narg(device_name),
    sqlc.arg(action),
    sqlc.arg(entity_type),
    sqlc.narg(entity_id),
    sqlc.narg(reason),
    NULLIF(sqlc.narg(client_ip)::text, '')::inet,
    NULLIF(sqlc.narg(device_ip)::text, '')::inet,
    sqlc.narg(wifi_ssid),
    sqlc.narg(latitude),
    sqlc.narg(longitude),
    sqlc.arg(location_status)::text::location_status,
    sqlc.arg(origin)::text::audit_origin,
    sqlc.narg(created_at_device)
);

-- name: ListTenantAuditLogs :many
SELECT
    id,
    tenant_id,
    outlet_id,
    actor_user_id,
    device_id,
    COALESCE(device_name, '')::text AS device_name,
    action,
    entity_type,
    entity_id,
    COALESCE(reason, '')::text AS reason,
    COALESCE(host(client_ip), '')::text AS client_ip,
    origin::text AS origin,
    created_at_device,
    received_at_server
FROM audit_logs
WHERE tenant_id = sqlc.arg(tenant_id)
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
  AND (sqlc.narg(actor_user_id)::uuid IS NULL OR actor_user_id = sqlc.narg(actor_user_id)::uuid)
  AND (sqlc.narg(device_id)::uuid IS NULL OR device_id = sqlc.narg(device_id)::uuid)
  AND (sqlc.narg(entity_type)::text IS NULL OR entity_type = sqlc.narg(entity_type)::text)
  AND (sqlc.narg(origin)::text IS NULL OR origin = sqlc.narg(origin)::text::audit_origin)
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR received_at_server >= sqlc.narg(from_time)::timestamptz)
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR received_at_server <= sqlc.narg(to_time)::timestamptz)
ORDER BY received_at_server DESC, id DESC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: GetTenantAuditLogByID :one
SELECT
    id,
    tenant_id,
    outlet_id,
    actor_user_id,
    device_id,
    COALESCE(device_name, '')::text AS device_name,
    action,
    entity_type,
    entity_id,
    before_data,
    after_data,
    COALESCE(reason, '')::text AS reason,
    COALESCE(host(client_ip), '')::text AS client_ip,
    COALESCE(host(device_ip), '')::text AS device_ip,
    COALESCE(wifi_ssid, '')::text AS wifi_ssid,
    latitude,
    longitude,
    location_status::text AS location_status,
    origin::text AS origin,
    correlation_id,
    created_at_device,
    received_at_server
FROM audit_logs
WHERE id = sqlc.arg(id)
  AND tenant_id = sqlc.arg(tenant_id)
LIMIT 1;