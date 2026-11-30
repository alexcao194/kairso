-- name: CreateApiKey :one
INSERT INTO api_keys (user_id, name, prefix, key_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ListApiKeysByUser :many
SELECT * FROM api_keys
WHERE user_id = $1 AND revoked_at IS NULL
  AND (client_id IS NULL OR refresh_expires_at > now())
ORDER BY created_at DESC;

-- name: GetActiveApiKeyByHash :one
-- Keys (and OAuth tokens) of disabled or deleted accounts never authenticate.
SELECT k.* FROM api_keys k
JOIN users u ON u.id = k.user_id AND u.deleted_at IS NULL AND u.disabled_at IS NULL
WHERE k.key_hash = $1
  AND k.revoked_at IS NULL
  AND (k.expires_at IS NULL OR k.expires_at > now());

-- name: TouchApiKey :exec
UPDATE api_keys SET last_used_at = now() WHERE id = $1;

-- name: RevokeApiKey :execrows
UPDATE api_keys SET revoked_at = now()
WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL;
