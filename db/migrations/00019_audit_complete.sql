-- +goose Up
-- Complete audit hardening:
-- 1. OAuth authorization-code family_id for replay containment (SEC-02).
-- 2. Drop unused emails_fts and workflows_fts virtual tables + triggers (DB-05).
-- 3. Drop redundant left-prefix indexes (DB-09).
-- 4. Clean up orphaned ws_default pipeline if unreferenced by any deal (DB-06).
ALTER TABLE oauth_authorization_codes ADD COLUMN family_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_oauth_auth_codes_family ON oauth_authorization_codes(family_id);

DROP TRIGGER IF EXISTS workflows_fts_au;
DROP TRIGGER IF EXISTS workflows_fts_ad;
DROP TRIGGER IF EXISTS workflows_fts_ai;
DROP TRIGGER IF EXISTS emails_fts_au;
DROP TRIGGER IF EXISTS emails_fts_ad;
DROP TRIGGER IF EXISTS emails_fts_ai;
DROP TABLE IF EXISTS workflows_fts;
DROP TABLE IF EXISTS emails_fts;

DROP INDEX IF EXISTS idx_activities_ws;
DROP INDEX IF EXISTS idx_activities_related;
DROP INDEX IF EXISTS idx_calendar_events_time;
DROP INDEX IF EXISTS idx_deals_ws;
DROP INDEX IF EXISTS idx_emails_related;
DROP INDEX IF EXISTS idx_inbound_workspace;
DROP INDEX IF EXISTS idx_projects_ws;
DROP INDEX IF EXISTS idx_tasks_ws;
DROP INDEX IF EXISTS idx_workflow_executions_workflow;

DELETE FROM pipeline_stages WHERE pipeline_id IN (
  SELECT id FROM pipelines WHERE workspace_id = 'ws_default'
    AND NOT EXISTS (SELECT 1 FROM workspaces WHERE id = 'ws_default')
    AND NOT EXISTS (SELECT 1 FROM deals WHERE deals.pipeline_id = pipelines.id)
);
DELETE FROM pipelines WHERE workspace_id = 'ws_default'
  AND NOT EXISTS (SELECT 1 FROM workspaces WHERE id = 'ws_default')
  AND NOT EXISTS (SELECT 1 FROM deals WHERE deals.pipeline_id = pipelines.id);

-- +goose Down
CREATE INDEX IF NOT EXISTS idx_workflow_executions_workflow ON workflow_executions(workflow_id);
CREATE INDEX IF NOT EXISTS idx_tasks_ws ON tasks(workspace_id);
CREATE INDEX IF NOT EXISTS idx_projects_ws ON projects(workspace_id);
CREATE INDEX IF NOT EXISTS idx_inbound_workspace ON inbound_messages(workspace_id);
CREATE INDEX IF NOT EXISTS idx_emails_related ON emails(related_type, related_id);
CREATE INDEX IF NOT EXISTS idx_deals_ws ON deals(workspace_id);
CREATE INDEX IF NOT EXISTS idx_calendar_events_time ON calendar_events(start_time);
CREATE INDEX IF NOT EXISTS idx_activities_related ON activities(related_type, related_id);
CREATE INDEX IF NOT EXISTS idx_activities_ws ON activities(workspace_id);

CREATE VIRTUAL TABLE IF NOT EXISTS emails_fts USING fts5(
    id UNINDEXED, workspace_id UNINDEXED,
    to_addr, cc, bcc, subject, body,
    related_type UNINDEXED, related_id UNINDEXED,
    content='emails', content_rowid='rowid'
);
CREATE VIRTUAL TABLE IF NOT EXISTS workflows_fts USING fts5(
    id UNINDEXED, workspace_id UNINDEXED,
    name, description,
    content='workflows', content_rowid='rowid'
);
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS emails_fts_ai AFTER INSERT ON emails BEGIN
    INSERT INTO emails_fts(rowid, id, workspace_id, to_addr, cc, bcc, subject, body, related_type, related_id) VALUES (new.rowid, new.id, new.workspace_id, new.to_addr, new.cc, new.bcc, new.subject, new.body, new.related_type, new.related_id);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS emails_fts_ad AFTER DELETE ON emails BEGIN
    INSERT INTO emails_fts(emails_fts, rowid, id, workspace_id, to_addr, cc, bcc, subject, body, related_type, related_id) VALUES ('delete', old.rowid, old.id, old.workspace_id, old.to_addr, old.cc, old.bcc, old.subject, old.body, old.related_type, old.related_id);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS emails_fts_au AFTER UPDATE ON emails BEGIN
    INSERT INTO emails_fts(emails_fts, rowid, id, workspace_id, to_addr, cc, bcc, subject, body, related_type, related_id) VALUES ('delete', old.rowid, old.id, old.workspace_id, old.to_addr, old.cc, old.bcc, old.subject, old.body, old.related_type, old.related_id);
    INSERT INTO emails_fts(rowid, id, workspace_id, to_addr, cc, bcc, subject, body, related_type, related_id) VALUES (new.rowid, new.id, new.workspace_id, new.to_addr, new.cc, new.bcc, new.subject, new.body, new.related_type, new.related_id);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS workflows_fts_ai AFTER INSERT ON workflows BEGIN
    INSERT INTO workflows_fts(rowid, id, workspace_id, name, description) VALUES (new.rowid, new.id, new.workspace_id, new.name, new.description);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS workflows_fts_ad AFTER DELETE ON workflows BEGIN
    INSERT INTO workflows_fts(workflows_fts, rowid, id, workspace_id, name, description) VALUES ('delete', old.rowid, old.id, old.workspace_id, old.name, old.description);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS workflows_fts_au AFTER UPDATE ON workflows BEGIN
    INSERT INTO workflows_fts(workflows_fts, rowid, id, workspace_id, name, description) VALUES ('delete', old.rowid, old.id, old.workspace_id, old.name, old.description);
    INSERT INTO workflows_fts(rowid, id, workspace_id, name, description) VALUES (new.rowid, new.id, new.workspace_id, new.name, new.description);
END;
-- +goose StatementEnd

DROP INDEX IF EXISTS idx_oauth_auth_codes_family;
ALTER TABLE oauth_authorization_codes DROP COLUMN family_id;
