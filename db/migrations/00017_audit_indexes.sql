-- goose dialect: sqlite3
-- +goose Up
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);

-- Drop redundant indexes covered by UNIQUE constraints or composite prefixes.
DROP INDEX IF EXISTS idx_email_tracking_token;
DROP INDEX IF EXISTS idx_companies_name;
DROP INDEX IF EXISTS idx_workflows_next_run_at;
DROP INDEX IF EXISTS idx_emails_status;

-- +goose Down
DROP INDEX IF EXISTS idx_sessions_user_id;
DROP INDEX IF EXISTS idx_sessions_expires_at;
CREATE INDEX IF NOT EXISTS idx_email_tracking_token ON email_tracking(token);
CREATE INDEX IF NOT EXISTS idx_companies_name ON companies(name);
CREATE INDEX IF NOT EXISTS idx_workflows_next_run_at ON workflows(next_run_at);
CREATE INDEX IF NOT EXISTS idx_emails_status ON emails(status);
