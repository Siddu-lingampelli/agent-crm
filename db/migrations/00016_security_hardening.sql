-- goose dialect: sqlite3
-- +goose Up

-- Normalize existing account emails and enforce case-insensitive global uniqueness
-- so duplicate registrations cannot spoof admin allowlist emails across workspaces.
UPDATE users SET email = LOWER(TRIM(email));
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_lower ON users(LOWER(email));

-- Distinguish access tokens (JWT) from opaque refresh tokens.
ALTER TABLE oauth_access_tokens ADD COLUMN token_type TEXT NOT NULL DEFAULT 'access';

-- +goose Down

ALTER TABLE oauth_access_tokens DROP COLUMN token_type;
DROP INDEX IF EXISTS idx_users_email_lower;
