-- +goose Up
-- Kairso's own email + password sign-in, so Firebase is optional. An account may have a Firebase
-- identity (Google, Apple), a password, or both.
ALTER TABLE users ALTER COLUMN firebase_uid DROP NOT NULL;

-- password_hash is argon2id (PHC string); NULL when the account has no password.
-- Refresh tokens issued before sessions_valid_after are refused (password changed or reset).
CREATE TABLE user_credentials (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    password_hash text,
    sessions_valid_after timestamp with time zone,
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

-- One-time links and tokens, stored hashed (SHA-256, hex). purpose:
--   setup   a Firebase email account must choose a Kairso password before it gets a session
--   reset   forgot password, or a link made by an instance admin
--   verify  confirm the email address
--   signup  create an account for a verified email (user_id is NULL until then)
CREATE TABLE auth_tokens (
    token_hash character varying(64) PRIMARY KEY,
    purpose character varying(16) NOT NULL CHECK (purpose IN ('setup', 'reset', 'verify', 'signup')),
    user_id uuid REFERENCES users(id) ON DELETE CASCADE,
    email character varying(320) NOT NULL DEFAULT '',
    name character varying(255) NOT NULL DEFAULT '',
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);
CREATE INDEX idx_auth_tokens_user_id ON auth_tokens USING btree (user_id);
CREATE INDEX idx_auth_tokens_expires_at ON auth_tokens USING btree (expires_at);

-- +goose Down
DROP TABLE auth_tokens;
DROP TABLE user_credentials;
UPDATE users SET firebase_uid = 'local:' || id::text WHERE firebase_uid IS NULL;
ALTER TABLE users ALTER COLUMN firebase_uid SET NOT NULL;
