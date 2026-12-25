-- Kairso's own sign-in: passwords, one-time tokens, linking to Firebase.

-- name: GetUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower(sqlc.arg(email)::text) AND deleted_at IS NULL LIMIT 1;

-- name: InsertPasswordUser :one
INSERT INTO users (name, alias, email, email_verified, firebase_provider, locale)
VALUES (sqlc.arg(name), sqlc.arg(alias), sqlc.arg(email), sqlc.arg(email_verified), 'kairso', sqlc.arg(locale))
RETURNING *;

-- name: GetUserCredentials :one
SELECT * FROM user_credentials WHERE user_id = $1;

-- name: UpsertUserPassword :exec
-- A NULL hash removes the password. Either way older sessions end.
INSERT INTO user_credentials (user_id, password_hash, sessions_valid_after)
VALUES (sqlc.arg(user_id), sqlc.narg(password_hash), sqlc.arg(sessions_valid_after))
ON CONFLICT (user_id) DO UPDATE
SET password_hash = EXCLUDED.password_hash, sessions_valid_after = EXCLUDED.sessions_valid_after, updated_at = now();

-- name: TouchUserSignIn :exec
UPDATE users SET last_sign_in_at = now() WHERE id = $1;

-- name: MarkUserEmailVerified :exec
UPDATE users SET email_verified = true WHERE id = sqlc.arg(id) AND lower(email) = lower(sqlc.arg(email)::text);

-- name: LinkFirebaseUser :one
-- Attaches a Firebase identity to an account that has none.
UPDATE users
SET firebase_uid = sqlc.arg(firebase_uid), firebase_provider = sqlc.arg(provider), email_verified = true,
    avatar = COALESCE(avatar, NULLIF(sqlc.arg(avatar)::text, '')), last_sign_in_at = now()
WHERE id = sqlc.arg(id) AND firebase_uid IS NULL AND deleted_at IS NULL
RETURNING *;

-- name: InsertAuthToken :exec
INSERT INTO auth_tokens (token_hash, purpose, user_id, email, name, expires_at) VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetAuthToken :one
SELECT * FROM auth_tokens WHERE token_hash = $1 AND expires_at > now();

-- name: ConsumeAuthToken :one
DELETE FROM auth_tokens WHERE token_hash = $1 AND expires_at > now() RETURNING *;

-- name: DeleteUserPasswordTokens :exec
DELETE FROM auth_tokens WHERE user_id = $1 AND purpose IN ('setup', 'reset');

-- name: DeleteExpiredAuthTokens :exec
DELETE FROM auth_tokens WHERE expires_at <= now();
