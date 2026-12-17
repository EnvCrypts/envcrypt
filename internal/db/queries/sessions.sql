
-- name: CreateCISession :one
INSERT INTO sessions (
    id,
    identity_type,
    service_role_id,
    project_id,
    env,
    github_repo
)
VALUES ($1, 'ci', $2, $3, $4, $5)
RETURNING id, created_at, expires_at;

-- name: CreateUserSession :one
INSERT INTO sessions (
    id,
    identity_type,
    user_id
)
VALUES ($1, 'user', $2)
RETURNING id, created_at, expires_at;

-- name: GetSession :one
SELECT * FROM sessions
WHERE id = $1 AND expires_at > CURRENT_TIMESTAMP;


-- name: LockRefreshToken :execrows
UPDATE refresh_tokens
SET expires_at = expires_at
WHERE id = $1 AND user_id = $2 AND expires_at > CURRENT_TIMESTAMP;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (id, user_id)
VALUES ($1, $2)
    RETURNING id, created_at, expires_at;

-- name: DeleteRefreshTokens :exec
DELETE FROM refresh_tokens
WHERE user_id = $1;

-- name: DeleteUserAccessTokens :exec
DELETE FROM sessions
WHERE identity_type = 'user'
  AND user_id = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at <= CURRENT_TIMESTAMP;

-- name: DeleteExpiredRefreshTokens :exec
DELETE FROM refresh_tokens
WHERE expires_at <= CURRENT_TIMESTAMP;
