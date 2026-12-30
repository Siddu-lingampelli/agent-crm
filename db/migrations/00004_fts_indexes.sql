-- +goose Up
-- FTS5 full-text search indexes (external content mode, compatible with UUID PKs).

CREATE VIRTUAL TABLE IF NOT EXISTS fts_companies USING fts5(
    name, domain, industry, notes
);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_contacts USING fts5(
    first_name, last_name, email, phone, job_title, notes
);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_leads USING fts5(
    display_name, first_name, last_name, email, phone, company_name, notes
);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_deals USING fts5(
    name, description
);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_tasks USING fts5(
    title, description
);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_projects USING fts5(
    name, description
);

-- +goose Down
DROP TRIGGER IF EXISTS trg_projects_ad;
DROP TRIGGER IF EXISTS trg_projects_au;
DROP TRIGGER IF EXISTS trg_projects_ai;
DROP TRIGGER IF EXISTS trg_tasks_ad;
DROP TRIGGER IF EXISTS trg_tasks_au;
DROP TRIGGER IF EXISTS trg_tasks_ai;
DROP TRIGGER IF EXISTS trg_deals_ad;
DROP TRIGGER IF EXISTS trg_deals_au;
DROP TRIGGER IF EXISTS trg_deals_ai;
DROP TRIGGER IF EXISTS trg_leads_ad;
DROP TRIGGER IF EXISTS trg_leads_au;
DROP TRIGGER IF EXISTS trg_leads_ai;
DROP TRIGGER IF EXISTS trg_contacts_ad;
DROP TRIGGER IF EXISTS trg_contacts_au;
DROP TRIGGER IF EXISTS trg_contacts_ai;
DROP TRIGGER IF EXISTS trg_companies_ad;
DROP TRIGGER IF EXISTS trg_companies_au;
DROP TRIGGER IF EXISTS trg_companies_ai;
DROP TABLE IF EXISTS fts_projects;
DROP TABLE IF EXISTS fts_tasks;
DROP TABLE IF EXISTS fts_deals;
DROP TABLE IF EXISTS fts_leads;
DROP TABLE IF EXISTS fts_contacts;
DROP TABLE IF EXISTS fts_companies;
