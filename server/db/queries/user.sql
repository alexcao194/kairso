-- name: GetUserByID :one
SELECT id, created_at, updated_at, deleted_at, name, alias, avatar,
       firebase_uid, email, email_verified, firebase_provider, last_sign_in_at,
       birthday, bio, phone, nickname, locale, is_instance_admin, disabled_at
FROM users
WHERE id = $1 AND deleted_at IS NULL
LIMIT 1;

-- name: GetUserByAlias :one
SELECT id, created_at, updated_at, deleted_at, name, alias, avatar,
       firebase_uid, email, email_verified, firebase_provider, last_sign_in_at,
       birthday, bio, phone, nickname, locale, is_instance_admin, disabled_at
FROM users
WHERE alias = $1 AND deleted_at IS NULL
LIMIT 1;

-- name: UpdateUserProfile :one
UPDATE users
SET
    name = COALESCE(sqlc.narg(name), name),
    alias = COALESCE(sqlc.narg(alias), alias),
    avatar = CASE
        WHEN sqlc.narg(avatar)::text IS NULL THEN avatar
        ELSE NULLIF(sqlc.narg(avatar), '')
    END,
    birthday = CASE
        WHEN sqlc.arg(birthday_present)::boolean THEN sqlc.narg(birthday)
        ELSE birthday
    END,
    bio = CASE
        WHEN sqlc.arg(bio_present)::boolean THEN sqlc.narg(bio)
        ELSE bio
    END,
    phone = CASE
        WHEN sqlc.arg(phone_present)::boolean THEN sqlc.narg(phone)
        ELSE phone
    END,
    nickname = CASE
        WHEN sqlc.arg(nickname_present)::boolean THEN sqlc.narg(nickname)
        ELSE nickname
    END,
    locale = COALESCE(sqlc.narg(locale), locale)
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, created_at, updated_at, deleted_at, name, alias, avatar,
          firebase_uid, email, email_verified, firebase_provider, last_sign_in_at,
          birthday, bio, phone, nickname, locale, is_instance_admin, disabled_at;

-- name: UpdateFirebaseUser :one
-- Name and email belong to Kairso once the account exists: people and admins edit them here, so a
-- later Google sign-in must not put the old ones back.
UPDATE users
SET
    name = CASE WHEN name = '' THEN sqlc.arg(name)::text ELSE name END,
    avatar = CASE
        WHEN avatar IS NULL THEN NULLIF(sqlc.arg(avatar)::text, '')
        ELSE avatar
    END,
    email_verified = CASE
        WHEN email IS NULL THEN sqlc.arg(email_verified)::boolean
        WHEN lower(email) = lower(sqlc.arg(email)::text) THEN email_verified OR sqlc.arg(email_verified)::boolean
        ELSE email_verified
    END,
    email = COALESCE(email, NULLIF(sqlc.arg(email)::text, '')),
    firebase_provider = sqlc.arg(provider),
    last_sign_in_at = NOW(),
    deleted_at = NULL
WHERE firebase_uid = sqlc.arg(firebase_uid)
RETURNING id, created_at, updated_at, deleted_at, name, alias, avatar,
          firebase_uid, email, email_verified, firebase_provider, last_sign_in_at,
          birthday, bio, phone, nickname, locale, is_instance_admin, disabled_at;

-- name: InsertFirebaseUser :one
INSERT INTO users (name, alias, avatar, firebase_uid, email, email_verified, firebase_provider, last_sign_in_at, locale)
VALUES ($1, $2, NULLIF($3, ''), $4, NULLIF($5, ''), $6, $7, NOW(), $8)
RETURNING id, created_at, updated_at, deleted_at, name, alias, avatar,
          firebase_uid, email, email_verified, firebase_provider, last_sign_in_at,
          birthday, bio, phone, nickname, locale, is_instance_admin, disabled_at;
