-- goose dialect: sqlite3
-- +goose Up

-- Allowlist of link targets that were actually present in the tracked email
-- when it was sent. The public /t/c/{token} endpoint redirects only to URLs
-- recorded here; anything else is refused, so the CRM domain can no longer be
-- used as an open redirector.
ALTER TABLE email_tracking ADD COLUMN allowed_targets TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE email_tracking DROP COLUMN allowed_targets;