-- name: ListNotificationsByUser :many
SELECT
    id,
    tenant_id,
    user_id,
    title,
    body,
    type,
    COALESCE(entity_type, '')::text AS entity_type,
    entity_id,
    read_at,
    created_at
FROM notifications
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.arg(unread_only)::bool = FALSE OR read_at IS NULL)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: CountUnreadNotificationsByUser :one
SELECT COUNT(*)::bigint AS count
FROM notifications
WHERE user_id = sqlc.arg(user_id)
  AND read_at IS NULL;

-- name: MarkNotificationRead :one
UPDATE notifications
SET read_at = COALESCE(read_at, NOW())
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
RETURNING id, read_at;

-- name: MarkAllNotificationsRead :execrows
UPDATE notifications
SET read_at = NOW()
WHERE user_id = sqlc.arg(user_id)
  AND read_at IS NULL;