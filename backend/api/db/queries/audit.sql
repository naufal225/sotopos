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
