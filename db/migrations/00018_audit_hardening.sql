-- +goose Up
-- Audit hardening: OAuth token families for replay containment and paired revocation,
-- persisted mail OAuth PKCE verifiers, missing FK/list indexes, and drop redundant indexes.

ALTER TABLE oauth_access_tokens ADD COLUMN family_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_oauth_tokens_family ON oauth_access_tokens(family_id);

ALTER TABLE mail_oauth_states ADD COLUMN code_verifier_sealed TEXT NOT NULL DEFAULT '';

-- Missing FK and list indexes
CREATE INDEX IF NOT EXISTS idx_api_keys_agent ON api_keys(agent_id);
CREATE INDEX IF NOT EXISTS idx_api_keys_workspace ON api_keys(workspace_id);
CREATE INDEX IF NOT EXISTS idx_agents_workspace ON agents(workspace_id);
CREATE INDEX IF NOT EXISTS idx_pipelines_workspace_archived ON pipelines(workspace_id, archived_at);
CREATE INDEX IF NOT EXISTS idx_mail_connections_integration ON mail_connections(integration_id);
CREATE INDEX IF NOT EXISTS idx_inbound_workspace_received ON inbound_messages(workspace_id, received_at DESC);
CREATE INDEX IF NOT EXISTS idx_deals_primary_contact ON deals(primary_contact_id);
CREATE INDEX IF NOT EXISTS idx_leads_company_id ON leads(company_id);
CREATE INDEX IF NOT EXISTS idx_deals_company_id ON deals(company_id);
CREATE INDEX IF NOT EXISTS idx_projects_company_id ON projects(company_id);

-- Drop redundant single-column indexes already covered by UNIQUE or composite left-prefix indexes
DROP INDEX IF EXISTS idx_inbound_connection;
DROP INDEX IF EXISTS idx_settings_workspace;
DROP INDEX IF EXISTS idx_emails_workspace;
DROP INDEX IF EXISTS idx_workflow_executions_workspace;
DROP INDEX IF EXISTS idx_workflows_workspace;
DROP INDEX IF EXISTS idx_webhooks_workspace;
DROP INDEX IF EXISTS idx_integrations_workspace;
DROP INDEX IF EXISTS idx_calendar_events_workspace;
DROP INDEX IF EXISTS idx_audit_logs_workspace;

-- +goose Down
CREATE INDEX IF NOT EXISTS idx_audit_logs_workspace ON audit_logs(workspace_id);
CREATE INDEX IF NOT EXISTS idx_calendar_events_workspace ON calendar_events(workspace_id);
CREATE INDEX IF NOT EXISTS idx_integrations_workspace ON integrations(workspace_id);
CREATE INDEX IF NOT EXISTS idx_webhooks_workspace ON webhooks(workspace_id);
CREATE INDEX IF NOT EXISTS idx_workflows_workspace ON workflows(workspace_id);
CREATE INDEX IF NOT EXISTS idx_workflow_executions_workspace ON workflow_executions(workspace_id);
CREATE INDEX IF NOT EXISTS idx_emails_workspace ON emails(workspace_id);
CREATE INDEX IF NOT EXISTS idx_settings_workspace ON settings(workspace_id);
CREATE INDEX IF NOT EXISTS idx_inbound_connection ON inbound_messages(connection_id);

DROP INDEX IF EXISTS idx_projects_company_id;
DROP INDEX IF EXISTS idx_deals_company_id;
DROP INDEX IF EXISTS idx_leads_company_id;
DROP INDEX IF EXISTS idx_deals_primary_contact;
DROP INDEX IF EXISTS idx_inbound_workspace_received;
DROP INDEX IF EXISTS idx_mail_connections_integration;
DROP INDEX IF EXISTS idx_pipelines_workspace_archived;
DROP INDEX IF EXISTS idx_agents_workspace;
DROP INDEX IF EXISTS idx_api_keys_workspace;
DROP INDEX IF EXISTS idx_api_keys_agent;
DROP INDEX IF EXISTS idx_oauth_tokens_family;
ALTER TABLE mail_oauth_states DROP COLUMN code_verifier_sealed;
ALTER TABLE oauth_access_tokens DROP COLUMN family_id;
