-- name: GetUserByEmail :one
SELECT
    id,
    tenant_id,
    role::text AS role,
    full_name,
    COALESCE(email, '')::text AS email,
    COALESCE(password_hash, '')::text AS password_hash,
    COALESCE(pin_hash, '')::text AS pin_hash,
    is_active,
    deactivated_at
FROM users
WHERE email = sqlc.arg(email)::text
LIMIT 1;

-- name: GetUserByID :one
SELECT
    id,
    tenant_id,
    role::text AS role,
    full_name,
    COALESCE(email, '')::text AS email,
    is_active,
    deactivated_at
FROM users
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: GetTenantByID :one
SELECT id, name, is_active
FROM tenants
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: GetUserPinHashByID :one
SELECT COALESCE(pin_hash, '')::text AS pin_hash
FROM users
WHERE id = sqlc.arg(id)
  AND tenant_id = sqlc.arg(tenant_id)::uuid
  AND role = 'CASHIER'
  AND is_active = TRUE
  AND deactivated_at IS NULL
LIMIT 1;

-- name: CreateRefreshSession :exec
INSERT INTO refresh_sessions (id, user_id, device_id, token_hash, expires_at, client_ip)
VALUES (
    sqlc.arg(id),
    sqlc.arg(user_id),
    sqlc.narg(device_id),
    sqlc.arg(token_hash),
    sqlc.arg(expires_at),
    NULLIF(sqlc.narg(client_ip)::text, '')::inet
);

-- name: RotateRefreshSession :one
UPDATE refresh_sessions
SET token_hash = sqlc.arg(new_token_hash),
    expires_at = sqlc.arg(new_expires_at)
WHERE token_hash = sqlc.arg(old_token_hash)
  AND revoked_at IS NULL
  AND expires_at > NOW()
  AND EXISTS (
      SELECT 1 FROM users u
      WHERE u.id = refresh_sessions.user_id
        AND u.is_active = TRUE
        AND u.deactivated_at IS NULL
        AND (
            u.tenant_id IS NULL
            OR EXISTS (
                SELECT 1 FROM tenants t
                WHERE t.id = u.tenant_id
                  AND t.is_active = TRUE
            )
        )
  )
  AND (
      refresh_sessions.device_id IS NULL
      OR EXISTS (
          SELECT 1 FROM devices d
          WHERE d.id = refresh_sessions.device_id
            AND d.is_active = TRUE
            AND d.revoked_at IS NULL
            AND d.cashier_user_id = refresh_sessions.user_id
      )
  )
RETURNING id, user_id, device_id;

-- name: RevokeRefreshSessionBySID :execrows
UPDATE refresh_sessions
SET revoked_at = NOW()
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: GetDeviceByID :one
SELECT
    id,
    tenant_id,
    outlet_id,
    cashier_user_id,
    device_code,
    device_name,
    device_model,
    android_version,
    is_active,
    revoked_at
FROM devices
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: ClaimPairingCode :one
UPDATE device_pairing_codes
SET used_at = NOW()
WHERE code_hash = sqlc.arg(code_hash)
  AND used_at IS NULL
  AND expires_at > NOW()
RETURNING id, tenant_id, outlet_id, cashier_user_id;

-- name: LockCashierForPairing :one
SELECT
    u.id,
    u.tenant_id,
    u.role::text AS role,
    u.full_name,
    u.is_active,
    o.id AS outlet_id,
    o.is_active AS outlet_is_active
FROM users u
JOIN tenants t
  ON t.id = u.tenant_id
 AND t.is_active = TRUE
JOIN outlets o
  ON o.id = sqlc.arg(outlet_id)
 AND o.tenant_id = sqlc.arg(tenant_id)
 AND o.is_active = TRUE
WHERE u.id = sqlc.arg(cashier_user_id)
  AND u.tenant_id = sqlc.arg(tenant_id)
  AND u.role = 'CASHIER'
  AND u.is_active = TRUE
  AND u.deactivated_at IS NULL
  AND EXISTS (
      SELECT 1
      FROM user_outlets uo
      WHERE uo.user_id = u.id
        AND uo.outlet_id = o.id
  )
FOR UPDATE OF u;

-- name: RevokeActiveDevicesForCashier :execrows
UPDATE devices
SET is_active = FALSE,
    revoked_at = NOW()
WHERE cashier_user_id = sqlc.arg(cashier_user_id)
  AND is_active = TRUE
  AND revoked_at IS NULL;

-- name: RevokeDeviceSessionsForCashier :execrows
UPDATE refresh_sessions
SET revoked_at = NOW()
WHERE device_id IN (
    SELECT id FROM devices WHERE cashier_user_id = sqlc.arg(cashier_user_id)
)
  AND revoked_at IS NULL;

-- name: CreateDevice :one
INSERT INTO devices (
    id,
    tenant_id,
    outlet_id,
    cashier_user_id,
    device_code,
    device_name,
    device_model,
    android_version,
    device_token_hash,
    last_ip
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(tenant_id),
    sqlc.arg(outlet_id),
    sqlc.arg(cashier_user_id),
    sqlc.arg(device_code),
    sqlc.arg(device_name),
    sqlc.narg(device_model),
    sqlc.narg(android_version),
    sqlc.arg(device_token_hash),
    NULLIF(sqlc.narg(last_ip)::text, '')::inet
)
RETURNING id;

-- name: SetPairingCodeDevice :execrows
UPDATE device_pairing_codes
SET used_by_device_id = sqlc.arg(device_id)::uuid
WHERE id = sqlc.arg(id)
  AND used_by_device_id IS NULL;

-- name: InvalidateOtherPairingCodesForCashier :exec
UPDATE device_pairing_codes
SET used_at = NOW()
WHERE cashier_user_id = sqlc.arg(cashier_user_id)
  AND id <> sqlc.arg(keep_code_id)
  AND used_at IS NULL;

-- name: GetPairingTarget :one
SELECT
    u.id,
    u.tenant_id,
    u.role::text AS role,
    u.is_active,
    u.deactivated_at,
    o.id AS outlet_id,
    o.is_active AS outlet_is_active
FROM users u
JOIN tenants t
  ON t.id = u.tenant_id
 AND t.is_active = TRUE
JOIN outlets o
  ON o.id = sqlc.arg(outlet_id)
 AND o.tenant_id = u.tenant_id
 AND o.is_active = TRUE
WHERE u.id = sqlc.arg(cashier_user_id)
  AND u.role = 'CASHIER'
  AND u.is_active = TRUE
  AND u.deactivated_at IS NULL
  AND EXISTS (
      SELECT 1
      FROM user_outlets uo
      WHERE uo.user_id = u.id
        AND uo.outlet_id = o.id
  )
LIMIT 1;

-- name: CountActivePairingCodesForCashier :one
SELECT COUNT(*)::bigint AS count
FROM device_pairing_codes
WHERE cashier_user_id = sqlc.arg(cashier_user_id)
  AND used_at IS NULL
  AND expires_at > NOW();

-- name: CreatePairingCode :one
INSERT INTO device_pairing_codes (
    id,
    tenant_id,
    outlet_id,
    cashier_user_id,
    code_hash,
    created_by_user_id,
    expires_at
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(tenant_id),
    sqlc.arg(outlet_id),
    sqlc.arg(cashier_user_id),
    sqlc.arg(code_hash),
    sqlc.arg(created_by_user_id),
    sqlc.arg(expires_at)
)
RETURNING id, expires_at;

-- name: DeactivateCashier :one
UPDATE users
SET
    is_active      = FALSE,
    deactivated_at = NOW()
WHERE id = sqlc.arg(id)
  AND tenant_id = sqlc.arg(tenant_id)
  AND role = 'CASHIER'
  AND is_active = TRUE
RETURNING id, tenant_id, full_name, role::text AS role, is_active, deactivated_at;

-- name: RevokeUserRefreshSessions :execrows
UPDATE refresh_sessions
SET revoked_at = NOW()
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: RevokeDevice :one
UPDATE devices
SET
    is_active  = FALSE,
    revoked_at = NOW()
WHERE id = sqlc.arg(id)
  AND tenant_id = sqlc.arg(tenant_id)
  AND is_active = TRUE
RETURNING id, tenant_id, outlet_id, cashier_user_id, device_code, device_name, is_active, revoked_at;

-- name: RevokeDeviceRefreshSessions :execrows
UPDATE refresh_sessions
SET revoked_at = NOW()
WHERE device_id = sqlc.arg(device_id)
  AND revoked_at IS NULL;