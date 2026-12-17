-- name: CreateAuditLog :exec
INSERT INTO audit_logs (
    id,
    timestamp,
    request_id,
    actor_type,
    actor_id,
    actor_email,
    action,
    project_id,
    environment,
    target_id,
    ip_address,
    user_agent,
    status,
    error_message,
    metadata
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
);

-- name: GetProjectAuditLogsPaginated :many
SELECT *
FROM audit_logs
WHERE project_id = $1
  AND (actor_email = sqlc.narg('actor_email') OR sqlc.narg('actor_email') IS NULL)
  AND (action = sqlc.narg('action') OR sqlc.narg('action') IS NULL)
  AND (status = sqlc.narg('status') OR sqlc.narg('status') IS NULL)
  AND (timestamp >= sqlc.narg('from_time') OR sqlc.narg('from_time') IS NULL)
  AND (timestamp <= sqlc.narg('to_time') OR sqlc.narg('to_time') IS NULL)
ORDER BY timestamp DESC
LIMIT sqlc.arg('limit_val') OFFSET sqlc.arg('offset_val');

-- name: CountProjectAuditLogs :one
SELECT COUNT(*)
FROM audit_logs
WHERE project_id = $1
  AND (actor_email = sqlc.narg('actor_email') OR sqlc.narg('actor_email') IS NULL)
  AND (action = sqlc.narg('action') OR sqlc.narg('action') IS NULL)
  AND (status = sqlc.narg('status') OR sqlc.narg('status') IS NULL)
  AND (timestamp >= sqlc.narg('from_time') OR sqlc.narg('from_time') IS NULL)
  AND (timestamp <= sqlc.narg('to_time') OR sqlc.narg('to_time') IS NULL);
