# TORQ CRM — Complete End-to-End Technical Audit & Review

- **Repository:** `https://github.com/Siddu-lingampelli/agent-crm`
- **Local Workspace:** `a:\claude code\clones\agent-crm`
- **Branch / Commit Audited:** `master` @ `9f87652` (`fix(ci,web): fix unconfigured toast, version drift, and warnings`)
- **Audit Date:** 2026-12-31
- **Audit Mode:** Strictly read-only — zero source code, configuration, database, test, or Git history modifications. Pre-existing unstaged deletion `D TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md` was preserved without reverting; this new report replaces the output file requested in Section 19.

---

## 1. Executive Summary

TORQ CRM is a self-hosted, agent-first CRM built with a Go `1.27.5` backend, pure-Go SQLite (`modernc.org/sqlite v1.60.1`) with WAL mode and FTS5, a React `19.3` + TypeScript `~7.0` + Vite `8.3` SPA, an embedded MCP Streamable HTTP server (`github.com/modelcontextprotocol/go-sdk v1.8.0`) exposing **92** tools, OAuth 2.1 + PKCE, and an optional host-side VPS updater (`cmd/updater`).

Overall security engineering fundamentals are strong: Argon2id password hashing with concurrency limits, SHA-256-hashed sessions/API keys/tokens, AES-256-GCM credential sealing (`CRM_ENCRYPTION_KEY`), fail-closed production startup checks, strict SSRF/DNS-rebinding guards with IP-pinned outbound TLS dials, `os.OpenRoot` static SPA confinement, double-submit CSRF + `http.CrossOriginProtection`, sandboxed email HTML iframes, parameterized SQL with strict `ORDER BY` allowlists, and `mail_oauth` secret isolation from generic admin/MCP settings APIs. Automated checks passed (`go vet`, `go test ./...` across 20 tested packages, `tsc -b --noEmit`, `oxlint` 0 errors / 25 warnings, `vite build`, `npm audit --omit=dev` 0 vulnerabilities, and GitHub Actions CI run `52779792639` including `-race` on Linux).

However, **10 High-severity** and **36 Medium-severity** real defects remain — notably:
1. Cross-tenant mailbox-link CSRF on the Gmail OAuth callback (`SEC-01`).
2. `BackupImport` wiping destination workspace CRM rows before confirming `actor.WorkspaceID` exists in the uploaded backup (`DB-01`).
3. An unbounded infinite fetch loop on `/deployment` caused by an unmemoized `useToastActions()` object (`FE-01`).
4. Missing scopes on `/api/v1/mail/*` returning HTTP `500` instead of `403` (`API-01`).
5. API-key agents being unable to create/update calendar events (`MCP-01`).
6. Stubbed workflow execution actions and integration `Sync`/`Test` returning `ErrNotConfigured` (`API-02`).
7. Deployment/infra blockers in `torq-updater` rollback ordering (`OPS-01`), `scripts/release.sh` (`OPS-02`), Kubernetes secret placeholders/labels (`OPS-03`), and default `docker-compose.yml` `nginx` port/cert crash-loops (`OPS-04`).

### Findings Summary (Deduplicated by Root Cause)

| Severity | Actual Findings |
| --- | ---: |
| Critical | 0 |
| High | 10 |
| Medium | 36 |
| Low | 40 |
| Informational | 7 |
| **Total** | **93** |

*(Confidence levels across all 93 items are stated per finding; no speculative vulnerabilities or fabricated metrics are included.)*

---

## 2. Repository Overview

Git safety baseline before audit:
- `git status --short`: `D TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md` (873-line pre-existing unstaged deletion; no untracked files).
- `git branch --show-current`: `master`
- `git log -5 --oneline`:
  - `9f87652` — `fix(ci,web): fix unconfigured toast, version drift, and warnings`
  - `570f221` — `feat(mail): configure Google OAuth credentials from Settings`
  - `0178536` — `feat(releases): add auto-checks, What's New, and announcements`
  - `869c014` — `fix(deploy): fix CI encryption key, status labels, and bridge docs`
  - `d8d5307` — `feat(deploy): add one-click VPS updater and /deployment UI`
- Git tags / GitHub Releases: **0 tags, 0 releases**.

Directory layout (301 tracked files scanned):
- `cmd/`: `crm/` (server), `updater/` (host-side one-click updater daemon), `imapstub/` (dev loopback IMAP stub).
- `internal/`: `app/`, `auth/`, `config/`, `db/`, `httpserver/`, `jobs/`, `jsonutil/`, `logging/`, `mcp/`, `memtrack/`, `metrics/`, `model/`, `oauthscopes/`, `permissions/`, `processmetrics/`, `repository/`, `security/`, `service/{admin,agents,calendar,companies,contacts,dashboard,deals,email,integrations,leads,mail,oauth,projects,search,tasks,webhooks,workflows}`, `uuid/`.
- `db/migrations/`: `00001_init.sql` through `00016_security_hardening.sql`, embedded via `db/migrations/migrations.go`.
- `api/openapi/openapi.yaml`: OpenAPI spec (`0.1.0`, 128 paths).
- `web/`: React/TypeScript/Vite SPA (`src/` 54+ TS/TSX/CSS files, `vite.config.ts`).
- `deploy/`: `torq-updater.service`, `updater.env.example`.
- `k8s/`, `nginx/`, `monitoring/`, `scripts/`, `.github/workflows/{ci,release}.yml`, `.github/release.yml`, `Dockerfile`, `docker-compose.yml`, `Makefile`, `.env.example`.
- Root docs & reports: `README.md`, `CHANGELOG.md`, `CONTRIBUTING.md`, `SECURITY.md`, `LICENSE`, `PRD.md`, `Implementaion_Plan.md`, `TORQ_CRM_GITHUB_RELEASE_SETUP_REPORT.md`, plus `docs/*.md`.

---

## 3. Actual Technology Stack

| Layer | Documented / Claimed | Actually Implemented |
| --- | --- | --- |
| Backend language | Go `1.27.5` (`PRD.md` still says `1.23`) | Go `1.27.5` (`go.mod:3`, `Dockerfile:22`) |
| HTTP server | Go stdlib `net/http` | Go stdlib `http.ServeMux` + custom middleware (`internal/httpserver/server.go`) |
| Database | SQLite WAL + FTS5 via `modernc.org/sqlite` | `modernc.org/sqlite v1.60.1` (`go.mod:12`), WAL forced & verified, 6 active + 2 unused FTS5 tables |
| SQL codegen | `sqlc` (`docs/developer-guide.md`, `Implementaion_Plan.md`) | **NOT used** — absent from `go.mod` and codebase; all SQL hand-written |
| Migrations | `goose` | `github.com/pressly/goose/v3 v3.29.0`, embedded `*.sql` (`goose_db_version` table) |
| MCP server | MCP Streamable HTTP | `github.com/modelcontextprotocol/go-sdk v1.8.0`, stateless JSON mode, 92 tools |
| Auth / OAuth | OAuth 2.1 + PKCE, Argon2id, API keys | Implemented (`golang.org/x/crypto`, HS256 JWTs, S256 PKCE, `crm_` API keys) |
| Mail | IMAP + Gmail OAuth + SMTP | `emersion/go-imap v1.2.1`, `emersion/go-message v0.18.2`, stdlib SMTP/TLS |
| Frontend | React + TS + Vite (`Implementaion_Plan.md` says Vite 5) | React `^19.3.1`, React Router `^7.18.5`, TS `~7.0.2`, Vite `^8.3.6`, Tailwind `^3.4.19`, `lucide-react`, `animejs ^5.0.0`, `oxlint ^1.90.0` |
| Static serving | `//go:embed` (`Implementaion_Plan.md`) / `public/` (`release.sh`) | Disk `web/dist` served via `os.OpenRoot` (`internal/app/app.go:404`, `server.go:118`) |
| Reverse proxy | Nginx (`docker-compose.yml`) / Caddy (`docs/one-click-update.md`) | Repo ships `nginx/` only; no Caddyfile or Compose override |
| Versioning | `0.1.0` | `0.1.0` synced across `config.go:123`, `mcp/server.go:249`, `openapi.yaml:4`, `web/package.json:4` |

---

## 4. Architecture Assessment

**Verified sound design:**
- **Zero circular dependencies** across all `cmd/` and `internal/` non-test packages; every `internal/` package has at least one importer.
- **Shared service layer:** 89 of 92 MCP tools call the exact same domain service methods as REST handlers, inheriting permission checks, workspace isolation, validation, and FTS5 sync.
- **Fail-closed production boundaries:** Non-local environments require `CRM_OAUTH_SECRET` (>= 32 chars), `CRM_ENCRYPTION_KEY` (non-empty), `CRM_SECURITY_ADMIN_EMAILS`, `CSRFEnabled`, `SessionCookieSecure`, non-loopback CORS origins, and `CRM_UPDATER_TOKEN` (>= 32 chars when `CRM_UPDATER_URL` is set).
- **Bounded concurrency/memory:** `jobs.Pool` (8 workers, 256 queue, serialized close), rate-limit maps capped at 10,000 + overflow, `metrics.Registry` capped at 512 labels + overflow, `MemoryTracker` capped at 1,000 samples, `GOMEMLIMIT=128MiB` default in `cmd/crm/main.go:42-44` (`400MiB` in `Dockerfile`).
- **Host-side updater isolation:** `torq-updater` runs outside Docker so `crm` never mounts `/var/run/docker.sock`.

**Architectural weaknesses:**
- **Missing layers / symmetry:** No `internal/service/pipelines` (`app/pipelines.go` and MCP call `PipelineRepository` directly); `admin_handlers.go` bypasses `internal/service/admin` and duplicates `AgentRepository.List` in raw SQL; `activities`, `notes`, and `Customer 360` are absent above the schema.
- **Missing event bus / automation wiring:** Neither REST nor MCP CRUD mutations dispatch outbound webhooks or trigger workflows.
- **Single SQLite `*sql.DB` pool (`MaxOpenConns=4`)** with `DEFERRED` write transactions and no reader/writer split exposes concurrent writes to `SQLITE_BUSY` (`DB-02`).
- **Dual proxy model** (Nginx in default `docker-compose.yml` vs host Caddy documented for VPS one-click updates) lacks a Compose profile/override (`OPS-04`).

---

## 5. Go Backend Review

**Verified working:**
- Clean `config.Load()` validation & strict environment parsing (`internal/config/config.go:142-396`, `environment.go`, `runtime_environment.go`).
- Atomic local key creation (`O_CREATE|O_EXCL`, `0o600` in `cmd/crm/main.go:136-189`).
- `jobs.Pool` panic recovery with stack logging and mutex-serialized `close(p.queue)` (`internal/jobs/jobs.go:70-167`).
- `os.OpenRoot` + `filepath.Localize` static file confinement (`internal/httpserver/server.go:109-168`).
- `AuditMiddleware` strips bodies/credentials, caps create-response capture for ID extraction, resolves `ClientIP(r, trustedProxies)`, UTF-8-safely truncates `User-Agent` to 512 bytes (`internal/httpserver/audit_middleware.go:107-161`).
- Process memory collectors correctly handle Linux `/proc/self/status`, Windows `PROCESS_MEMORY_COUNTERS_EX`, and overflow checks (`internal/processmetrics/`).
- HTTP server enforces `ReadHeaderTimeout: 10s`, `ReadTimeout: 15s`, `WriteTimeout: 30s`, `IdleTimeout: 60s` (`cmd/crm/main.go:79-103`).

**Key defects (detailed in Section 19):**
- `BE-01` (Medium): Prometheus HTTP metrics always label `route="unmatched"`.
- `BE-02` (Medium): `logging.RedactAttr` skips non-string `slog` values including `error`.
- `BE-03` (Medium): Panic recovery catches `http.ErrAbortHandler`, ignores committed headers, bypasses metrics.
- `BE-04`–`BE-11` (Low): unredacted path in rate-limit logs, `CRM_ENV=""` policy drift, untracked `ReleaseFeed` goroutine, `8 MiB` vs `10 MiB` body cap, `CompanyHandler` silent bool parse & missing logger, `CRM_MAIL_INSECURE_SKIP_VERIFY` parsing drift, unused/partially wired config knobs, `jobs.Pool` counter skew & +7s shutdown overrun.

---

## 6. CRM Business Functionality Review

| Feature | Status | Key Gaps |
| --- | --- | --- |
| Contacts (CRUD, search, filter, CSV) | **Partial** | `ContactRepository.FindDuplicate` unused on create/import; CSV omits `custom_fields`, swallows parse errors, caps at `100000` rows; frontend requires `last_name` + `email` while backend requires only `first_name`; no status enum check. |
| Companies (CRUD, search, filter, CSV) | **Partial** | No dedupe; CSV omits `custom_fields` & swallows parse errors; invalid `is_client` silently becomes `false`; `CompanyHandler` has no logger. |
| Leads (CRUD, assign, qualify, convert, CSV) | **Partial** | Atomic tx conversion works, **but** no activities/history log; `Convert` response omits created IDs; omitted deal `amount` becomes `0`; race returns `400` vs `409`; `PATCH` status to/from `converted` hits `500`; CSV allows `converted` with `NULL` `converted_at`. |
| Deals & Pipelines | **Partial** | REST read-only for pipelines (`GET /api/v1/pipelines`); `deals.Create` skips `StageMeta` (`won_at`/`lost_at`/default `probability`) & allows empty `currency`; `company_id` filter dropped in service/handler; MCP `pipelines.create` skips stage validation. |
| Tasks & Projects | **Working** (enum gaps) | CRUD, completion (`completed_at`), due dates, priorities, and workspace refs work; no enum allowlist on `status`/`priority`. |
| Calendar | **Working** (agent bug + enum gaps) | RFC3339 & `end > start` validated; **broken for API-key agents** (`MCP-01`); no status enum check. |
| Activities & Notes / Customer History | **Not Implemented** | `activities` (`00002_core_schema.sql:191`), `notes` (`:208`), and `model.Activity` (`model.go:179`) exist; zero repos/services/handlers/MCP tools/UI read or write them. Dashboard `recent_activity` is hardcoded `[]`. |
| Customer 360 | **Not Implemented** | Zero matches for `Customer360` / `customer_360` / `customer360` in `internal/` or `web/src/`. |
| Outbound Emails & Templates | **Partial** | Drafts, templates, human-only approval gate, SMTP TLS/SSRF guard, open/click tracking work. `Approve` sets `status="queued"` with no background queue poller (manual `/send` still required). |
| Mail Inbox, Gmail OAuth & Tracking | **Partial** | IMAP poll, auto-link via `FindDuplicate`, SSRF checks, open-redirect allowlist, sealed `mail_oauth` UI work. Missing scopes return `500` (`API-01`), callback lacks browser cookie (`SEC-01`), PKCE verifier in-memory only, cannot unlink `related_type`, MCP `mail.oauth.providers` env-only (`MCP-02`). |
| Dashboard Metrics & Insights | **Partial** | Real SQL aggregations, **but** `DashboardTotals` sums across currencies (`DB-07`), `PipelineStageMetric` drops `currency`/`category` (`API-08`), `RecentActivity` hardcoded empty. |
| Workflows & Executions | **Stubbed / Broken** | CRUD + async enqueue work; **only `delay` (max 30s) executes**. Every action (`create_task`, `assign_owner`, `add_note`, `update_field`, `create_email_draft`, `notify`), `condition`, `webhook`, and `mcp_call` returns `service.ErrNotConfigured`. |
| Integrations | **Stubbed / Broken** | CRUD + sealed creds + sync logs work; `Sync` and `Test` always fail with `service.ErrNotConfigured` (`501`). `validateSyncURLs` drops `SSRFAllowedCIDRs`. |
| Webhooks | **Partial** | CRUD, sealed secret, HMAC-SHA256 `Test` work. No CRM event dispatcher wired; `Update` drops `SSRFAllowedCIDRs`. |
| Agents, API Keys, MCP, OAuth 2.1 | **Working** (minor gaps) | Key sealing, reveal/rotate throttle, scope intersection, rate limits, operator allowlist fail-closed work. Minor `admin:*` scope & throttling gaps (`SEC-02`, `SEC-04`). |
| Admin, Backup & Deployment | **Partial** | `VACUUM INTO` backup + isolated `ATTACH` restore work, **but** `BackupImport` deletes destination rows before checking backup workspace (`DB-01`); `admin_handlers.go` stubs `Workflows`/`Integrations` & zeroes CPU/disk/network; `DeploymentPage` infinite fetch loop (`FE-01`); `torq-updater` rollback order bug (`OPS-01`). |

---

## 7. REST API and OpenAPI Review

Programmatic comparison of `internal/app/app.go` (**133** registered route patterns) vs `api/openapi/openapi.yaml` (**128** defined paths, version `0.1.0`):
- **In OpenAPI but missing from `app.go`:** `0`.
- **In `app.go` but missing from OpenAPI (5 paths / 7 operations):**
  - `GET /api/v1/admin/deployment/status`
  - `POST /api/v1/admin/deployment/check`
  - `POST /api/v1/admin/deployment/update`
  - `GET /api/v1/mail/oauth/config`
  - `POST /api/v1/mail/oauth/config`
  - `DELETE /api/v1/mail/oauth/config`
  - `GET /api/v1/releases`
- **Method / status mismatches:**
  - `/api/v1/agents/{id}/restore` (`openapi.yaml:721`): spec `post`, handler `PATCH` only (`405` on `POST`).
  - `/api/v1/auth/register` (`openapi.yaml:615`): spec `409`, actual `400 registration_failed`.
  - `/api/v1/admin/settings/password` (`openapi.yaml:621`): spec `401`, actual `400 validation_failed`.
  - `/api/v1/tasks/{id}/complete` (`openapi.yaml:630`): spec `200`, actual `204`.
  - `/api/v1/mail/connections/{id}/test` (`openapi.yaml:683`): spec `200`, actual `204`.
  - `/api/v1/admin/{workflows,integrations,agents}` (`openapi.yaml:711-713`): spec claims "stats"; actual returns empty stubs or raw-SQL list.
- **Undocumented query params:** `/search` (`entities`), `/dashboard/metrics` (`day`), `/deals` (`category`, `close_from`, `close_before`, `inactive_before`), `/tasks` (`active_only`, `due_after`, `unscheduled`, `due_before`, `due_on`), `/projects` (`priority`), filter/sort/pagination params on `/calendar`, `/inbox`, `/agents`, `/api-keys`, `/integrations`, `/admin/audit`, and `?action=delete` on `/agents/{id}` & `/api-keys/{id}`.
- **Schema / security drift:** `Id` param specifies `format: uuid` despite `"pipeline_default_<uuid>"` / `"stage_discovery_<uuid>"` and non-UUID MCP client/token IDs; `DealCreate` requires `pipeline_id`, `stage_id`, `currency` (service allows empty `currency`); `TaskCreate` exposes ignored `created_by`; top-level `security: [sessionCookie, bearerAuth]` implies Bearer works on REST endpoints, though `SessionMiddleware` restricts Bearer auth to `/mcp` & `/api/v1/mcp` only.

---

## 8. MCP Server and AI Agent Integration Review

- **SDK & Transport:** `github.com/modelcontextprotocol/go-sdk v1.8.0`, `Name: "crm"`, hardcoded `Version: "0.1.0"`, stateless Streamable HTTP (`Stateless: true, JSONResponse: true`), POST-only, no resources or prompts.
- **Registered Tools:** **92** `mcp.AddTool` registrations in `internal/mcp/tools.go` (matches `knownMCPToolNames` in `internal/mcp/server.go:196-214` 92/92).
- **Auth & Audit:** Accepts session cookie (CSRF enforced), OAuth 2.1 HS256 JWT (`ActorType: "agent"`, `2 req/s, burst 30`), or `crm_` API key (`ActorType: "agent"`, effective scope intersection, `min(key, agent)` rate limit). Unauthenticated calls return `401` with RFC 9728 `WWW-Authenticate`. Peer IP uses socket `RemoteAddr` only. SDK `toolForErr` wraps every returned `error` as `CallToolResult{IsError: true}` so tools do not falsely succeed on DB failures (except `mail.connections.delete`, `MCP-04`, which skips `RowsAffected()`).
- **Shared service layer:** 89/92 tools reuse the domain service layer. Exceptions: `pipelines.{list,create,stages}` call `repository.PipelineRepository` directly; `mail.oauth.providers` calls env-only `mail.Providers()`.

### Capability Check
- **Contacts:** Create / list / get / update / archive / global search — **Yes** (missing `company_id`, `sort`, `order` filters).
- **Companies:** Create / list / get / update / archive / global search — **Yes** (missing `is_client` filter).
- **Leads:** Create / list / get / update status / archive / convert — **Yes** (`converted` transitions require `leads.convert`; missing `source`, `owner_id`, `priority`, `sort`, `order` filters).
- **Deals:** Create / list / get / update / archive — **Yes** (`deals.create` skips `StageMeta`; `deals.list` exposes only `query`, `limit`, `offset`).
- **Pipelines:** List / create / stages — **Partial** (no update, archive/delete, stage CRUD, or `is_default`).
- **Tasks:** Create / list / get / update / complete / archive — **Yes** (missing due-date/project/assignee/related filters).
- **Activities:** **No** (not implemented).
- **Customer 360:** **No** (not implemented).

### Complete MCP Tool Inventory (92 Tools)

All handlers use `jsonschema-go` struct tags (fields without `omitempty` are required), extract `actor := auth.FromContext(ctx)`, and wrap errors via SDK `IsError: true`.

| Tool | Description | Required | Optional | Extra Validation | Scope(s) | Backend Target | DB Effects | Output |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `companies.list` | List companies | — | `query,status,limit,offset,sort,order` | — | `companies:read` | `companySvc.List` | Read `companies` | `{companies,total}` |
| `companies.get` | Get company | `id` | — | WS check | `companies:read` | `companySvc.Get` | Read `companies` | `{company}` |
| `companies.create` | Create company | `name` | `domain,industry,size_band,website,phone,email,address,is_client,status,owner_id,tags,custom_fields,notes` | non-empty name; URL/email/owner | `companies:write` | `companySvc.Create` | Insert `companies`+FTS | `{company}` |
| `companies.update` | Update company | `id` | same as create | WS check; URL/email/owner | `companies:write` | `companySvc.Update` | Update `companies`+FTS | `{company}` |
| `companies.archive` | Archive company | `id` | — | WS check | `companies:write` | `companySvc.Archive` | Set `archived_at`+FTS | text + `{}` |
| `contacts.list` | List contacts | — | `query,status,limit,offset` | — | `contacts:read` | `contactSvc.List` | Read `contacts` | `{contacts,total}` |
| `contacts.get` | Get contact | `id` | — | WS check | `contacts:read` | `contactSvc.Get` | Read `contacts` | `{contact}` |
| `contacts.create` | Create contact | `first_name` | `last_name,email,phone,job_title,company_id,owner_id,status,tags,custom_fields,notes` | non-empty first_name; email/refs | `contacts:write` | `contactSvc.Create` | Insert `contacts`+FTS | `{contact}` |
| `contacts.update` | Update contact | `id` | same as create | WS check; email/refs | `contacts:write` | `contactSvc.Update` | Update `contacts`+FTS | `{contact}` |
| `contacts.archive` | Archive contact | `id` | — | WS check | `contacts:write` | `contactSvc.Archive` | Set `archived_at`+FTS | text + `{}` |
| `leads.list` | List leads | — | `query,status,limit,offset` | — | `leads:read` | `leadSvc.List` | Read `leads` | `{leads,total}` |
| `leads.get` | Get lead | `id` | — | WS check | `leads:read` | `leadSvc.Get` | Read `leads` | `{lead}` |
| `leads.create` | Create lead | `display_name` | `first_name,last_name,email,phone,company_name,company_id,job_title,status,source,owner_id,priority,estimated_value,currency,lead_score,expected_close,follow_up_date,tags,custom_fields,description,qualification` | score 0–100; value>=0; dates; refs | `leads:write` | `leadSvc.Create` | Insert `leads`+FTS | `{lead}` |
| `leads.update` | Update lead | `id` | same as create | WS check; blocks `converted` toggle | `leads:write` | `leadSvc.Update` | Update `leads`+FTS | `{lead}` |
| `leads.archive` | Archive lead | `id` | — | WS check | `leads:write` | `leadSvc.Archive` | Set `archived_at`+FTS | text + `{}` |
| `leads.convert` | Convert lead | `id` | `contact_id,company_id,deal_name,pipeline_id,stage_id,amount,currency,expected_close` | WS check; not converted; refs | `leads:write` + conditional `contacts/companies/deals:write` | `leadSvc.Convert` | Tx: lead + relations+FTS | `{lead}` |
| `deals.list` | List deals | — | `query,limit,offset` | — | `deals:read` | `dealSvc.List` | Read `deals` | `{deals,total}` |
| `deals.get` | Get deal | `id` | — | WS check | `deals:read` | `dealSvc.Get` | Read `deals` | `{deal}` |
| `deals.create` | Create deal | `name` | `pipeline_id,stage_id,amount,currency,probability,expected_close,company_id,primary_contact_id,lead_id,owner_id,source,description,lost_reason,custom_fields` | prob 0–100; amount>=0; date; refs | `deals:write` | `dealSvc.Create` | Insert `deals`+FTS | `{deal}` |
| `deals.update` | Update deal | `id` | same as create | WS check; stage meta; refs | `deals:write` | `dealSvc.Update` | Update `deals`+FTS | `{deal}` |
| `deals.archive` | Archive deal | `id` | — | WS check | `deals:write` | `dealSvc.Archive` | Set `archived_at`+FTS | text + `{}` |
| `tasks.list` | List tasks | — | `query,status,limit,offset` | — | `tasks:read` | `taskSvc.List` | Read `tasks` | `{tasks,total}` |
| `tasks.get` | Get task | `id` | — | WS check | `tasks:read` | `taskSvc.Get` | Read `tasks` | `{task}` |
| `tasks.create` | Create task | `title` | `description,status,priority,due_date,assignee_id,related_type,related_id,project_id,created_by` (ignored),`custom_fields` | date; refs | `tasks:write` | `taskSvc.Create` | Insert `tasks`+FTS | `{task}` |
| `tasks.update` | Update task | `id` | same minus `created_by` | WS check; `completed_at`; refs | `tasks:write` | `taskSvc.Update` | Update `tasks`+FTS | `{task}` |
| `tasks.archive` | Archive task | `id` | — | WS check | `tasks:write` | `taskSvc.Archive` | Set `archived_at`+FTS | text + `{}` |
| `tasks.complete` | Complete task | `id` | — | WS check | `tasks:write` | `taskSvc.Complete` | Set `completed`+FTS | text + `{}` |
| `projects.list` | List projects | — | `query,status,limit,offset` | — | `projects:read` | `projectSvc.List` | Read `projects` | `{projects,total}` |
| `projects.get` | Get project | `id` | — | WS check | `projects:read` | `projectSvc.Get` | Read `projects` | `{project}` |
| `projects.create` | Create project | `name` | `description,status,priority,owner_id,company_id,start_date,end_date,progress,custom_fields` | progress 0–100; dates; refs | `projects:write` | `projectSvc.Create` | Insert `projects`+FTS | `{project}` |
| `projects.update` | Update project | `id` | same as create | WS check; progress; dates; refs | `projects:write` | `projectSvc.Update` | Update `projects`+FTS | `{project}` |
| `projects.archive` | Archive project | `id` | — | WS check | `projects:write` | `projectSvc.Archive` | Set `archived_at`+FTS | text + `{}` |
| `search.global` | FTS5 search (6 entities) | `query` | `limit` (1–50, default 10) | — | per-entity `<e>:read` | `searchSvc.Search` | Read `fts_*`+tables | `{results}` |
| `emails.list` | List emails | — | `status,related_type,limit,offset` | — | `emails:read` | `emailSvc.List` | Read `emails` | `{emails,total}` |
| `emails.get` | Get email | `id` | — | WS check | `emails:read` | `emailSvc.Get` | Read `emails` | `{email}` |
| `emails.create` | Create draft | `to,subject` | `cc,bcc,body,body_html,related_type,related_id` | non-empty body/html; headers/addr/refs | `emails:write` | `emailSvc.CreateDraft` | Insert `emails`, opt `email_tracking` | `{email}` |
| `emails.update` | Update draft | `id` | `to,cc,bcc,subject,body,body_html` | draft only; WS check; headers | `emails:write` | `emailSvc.Update` | Update `emails`+FTS | `{email}` |
| `emails.delete` | Delete draft | `id` | — | draft only; WS check | `emails:write` | `emailSvc.Delete` | Delete `emails`+FTS | text + `{}` |
| `emails.approve` | Approve draft | `id` | — | `ActorType=="user"` only; draft only | `emails:send` | `emailSvc.Approve` | Update `status='queued'` | `{email}` |
| `emails.send` | Queue & send email | `id` | — | agents need `approved_at!=nil`; SSRF+TLS | `emails:send` | `emailSvc.Send` | Update `emails`, enqueue job | `{email}` |
| `emails.retry` | Retry failed emails | — | — | `RetryCount<3`; agents skip unapproved | `emails:send` | `emailSvc.RetryFailed` | Update `emails`, enqueue job | `{result}` |
| `emails.templates.list` | List templates | — | — | — | `emails:read` | `emailSvc.ListTemplates` | Read `email_templates` | `{templates}` |
| `emails.templates.get` | Get template | `id` | — | WS check | `emails:read` | `emailSvc.GetTemplate` | Read `email_templates` | `{template}` |
| `emails.templates.create` | Create template | `name,subject` | `body,body_html` | non-empty name/subject | `emails:write` | `emailSvc.CreateTemplate` | Insert `email_templates` | `{template}` |
| `emails.templates.update` | Update template | `id` | `name,subject,body,body_html` | WS check | `emails:write` | `emailSvc.UpdateTemplate` | Update `email_templates` | `{template}` |
| `emails.templates.delete` | Delete template | `id` | — | WS check | `emails:write` | `emailSvc.ArchiveTemplate` | Delete `email_templates` | text + `{}` |
| `emails.templates.apply` | Draft from template | `id,to` | `cc,bcc,related_type,related_id` | WS check + draft checks | `emails:read`+`emails:write` | `emailSvc.ApplyTemplate` | Insert `emails` | `{email}` |
| `mail.connections.list` | List IMAP connections | — | — | secrets stripped / `json:"-"` | `integrations:read` | `mailSvc.ListConnections` | Read `mail_connections` | `{connections}` |
| `mail.connections.create` | Create IMAP conn | `name,email_address,imap_host,password` | `imap_port,use_tls,username,mailbox,poll_interval_seconds` | email, SSRF, port 1–65535, seal pw | `integrations:write` | `mailSvc.CreateConnection` | Insert `mail_connections` | `{connection}` |
| `mail.connections.update` | Update IMAP conn | `id` | same + `enabled` | WS check; SSRF; clears OAuth | `integrations:write` | `mailSvc.UpdateConnection` | Update `mail_connections` | `{connection}` |
| `mail.connections.delete` | Delete IMAP conn | `id` | — | **no `RowsAffected` check (`MCP-04`)** | `integrations:write` | `mailSvc.DeleteConnection` | Delete `mail_connections` | `{deleted}` |
| `mail.connections.test` | Test IMAP login | `id` | — | WS check; SSRF-pinned dial+TLS | `integrations:write` | `mailSvc.TestConnection` | Clears `last_error` | `{ok:true}` |
| `mail.sync` | Trigger WS IMAP poll | — | — | single-flight per WS | `emails:send` (`MCP-06`) | `mailSvc.PollWorkspace` | Async ingest `inbound_messages` | `{ok,started}` |
| `mail.oauth.providers` | List mail OAuth providers | — | — | **env-only bug (`MCP-02`)** | `integrations:read` | `mail.Providers()` | None | `{providers}` |
| `mail.oauth.connect` | Start mail OAuth | `provider` | — | needs `CRM_PUBLIC_URL`; PKCE S256 | `integrations:write` | `mailSvc.BeginConnect` | Insert `mail_oauth_states` | `{authorization_url,provider}` |
| `inbox.list` | List inbound mail | — | `connection_id,query,is_read,is_archived,related_type,related_id,limit,offset` | — | `emails:read` | `mailSvc.ListInbound` | Read `inbound_messages` | `{messages,total}` |
| `inbox.get` | Get inbound mail | `id` | — | WS check | `emails:read` | `mailSvc.GetInbound` | Read `inbound_messages` | `{message}` |
| `inbox.mark` | Mark/link inbound | `id` | `is_read,is_archived,related_type,related_id` | WS check; no ref check/unlink | `emails:write` | `mailSvc.UpdateInboundFlags` | Update `inbound_messages` | `{message}` |
| `emails.tracking` | Email tracking stats | `email_id` | — | WS check | `emails:read` | `mailSvc.GetTracking` | Read `email_tracking`,`email_events` | `{tracking,events}` |
| `calendar_events.list` | List events | — | `query,start_from,start_to,limit,offset` | — | `calendar:read` | `calendarSvc.List` | Read `calendar_events` | `{events,total}` |
| `calendar_events.get` | Get event | `id` | — | WS check | `calendar:read` | `calendarSvc.Get` | Read `calendar_events` | `{event}` |
| `calendar_events.create` | Create event | `title,start_time,end_time` | `description,all_day,location,meeting_url,attendee_ids,related_type,related_id,status` | RFC3339; end>start; **API-key bug (`MCP-01`)** | `calendar:write` | `calendarSvc.Create` | Insert `calendar_events` | `{event}` |
| `calendar_events.update` | Update event | `id` | same minus `related_*` | WS check; RFC3339; `OrganizerID` bug | `calendar:write` | `calendarSvc.Update` | Update `calendar_events` | `{event}` |
| `calendar_events.delete` | Archive event | `id` | — | WS check | `calendar:write` | `calendarSvc.Archive` | Set `archived_at` | text + `{}` |
| `workflows.list` | List workflows | — | `query,status,limit,offset` | — | `workflows:read` | `workflowSvc.List` | Read `workflows` | `{workflows,total}` |
| `workflows.get` | Get workflow | `id` | — | WS check | `workflows:read` | `workflowSvc.Get` | Read `workflows` | `{workflow}` |
| `workflows.create` | Create workflow | `name,trigger_type` | `description,trigger_config,steps,status` | non-empty name | `workflows:write` | `workflowSvc.Create` | Insert `workflows`+FTS | `{workflow}` |
| `workflows.update` | Update workflow | `id` | same as create | WS check | `workflows:write` | `workflowSvc.Update` | Update `workflows`+FTS | `{workflow}` |
| `workflows.delete` | Archive workflow | `id` | — | WS check | `workflows:write` | `workflowSvc.Archive` | Set `archived_at`+FTS | text + `{}` |
| `workflows.execute` | Execute workflow | `id` | `trigger_data` | `status='active'`; **steps stubbed (`API-02`)** | `workflows:execute` | `workflowSvc.Execute` | Insert `workflow_executions` | `{execution}` |
| `workflows.executions.list` | List executions | — | `workflow_id,status,limit,offset` | — | `workflows:read` | `workflowSvc.ListExecutions` | Read `workflow_executions` | `{executions,total}` |
| `workflows.executions.get` | Get execution | `id` | — | WS check | `workflows:read` | `workflowSvc.GetExecution` | Read `workflow_executions` | `{execution}` |
| `integrations.list` | List integrations | — | `query,provider,status,limit,offset,sort,order` | creds `json:"-"` | `integrations:read` | `integrationSvc.List` | Read `integrations` | `{integrations,total}` |
| `integrations.get` | Get integration | `id` | — | WS check | `integrations:read` | `integrationSvc.Get` | Read `integrations` | `{integration}` |
| `integrations.create` | Create integration | `name,provider` | `config,enabled` | SSRF (empty allowlist) | `integrations:write` | `integrationSvc.Create` | Insert `integrations` | `{integration}` |
| `integrations.update` | Update integration | `id` | `name,config,enabled,status` | WS check; SSRF (empty allowlist) | `integrations:write` | `integrationSvc.Update` | Update `integrations` | `{integration}` |
| `integrations.delete` | Archive integration | `id` | — | WS check | `integrations:write` | `integrationSvc.Archive` | Set `archived_at` | text + `{}` |
| `integrations.sync` | Sync integration | `id` | — | **always `ErrNotConfigured` (`API-02`)** | `integrations:write` | `integrationSvc.Sync` | Logs failed sync | error |
| `webhooks.list` | List webhooks | — | `query,status,limit,offset,sort,order` | secret cleared/`json:"-"` | `webhooks:read` | `webhookSvc.List` | Read `webhooks` | `{webhooks,total}` |
| `webhooks.get` | Get webhook | `id` | — | WS check; secret cleared | `webhooks:read` | `webhookSvc.Get` | Read `webhooks` | `{webhook}` |
| `webhooks.create` | Create webhook | `name,url,events,secret` | `status` | HTTP(S), SSRF, seals secret | `webhooks:write` | `webhookSvc.Create` | Insert `webhooks` | `{webhook}` |
| `webhooks.update` | Update webhook | `id` | same as create | WS check; SSRF drops CIDRs | `webhooks:write` | `webhookSvc.Update` | Update `webhooks` | `{webhook}` |
| `webhooks.delete` | Archive webhook | `id` | — | WS check | `webhooks:write` | `webhookSvc.Archive` | Set `archived_at` | text + `{}` |
| `webhooks.test` | Test webhook | `id` | — | SSRF+SecureHTTPClient+HMAC | `webhooks:write` | `webhookSvc.Test` | Updates trigger stats | text + `{}` |
| `admin.audit_logs.list` | List audit logs | — | `query,actor_type,actor_id,resource_type,resource_id,limit,offset,sort,order` | `requireOperator` | `admin:read`+`audit:read` | `adminSvc.ListAuditLogs` | Read `audit_logs` | `{logs,total}` |
| `admin.settings.get` | List settings | — | `category` | `requireOperator`; blocks `mail_oauth` | `admin:read`+`settings:read` | `adminSvc.ListSettings` | Read `settings` | `{settings}` |
| `admin.settings.set` | Upsert setting | `category,key,value` | `description` | `requireOperator`; blocks `mail_oauth` | `admin:write`+`settings:write` | `adminSvc.SetSetting` | Upsert `settings` | text + `{}` |
| `admin.schema.get` | SQLite schema | — | — | `requireOperator` | `admin:read` | `adminSvc.GetSchemaTables` | Read `sqlite_master`/pragmas | `{schema}` |
| `admin.stats.get` | Ops stats | — | — | `requireOperator` | `admin:read`+`workflows/integrations/agents:read` | `adminSvc.Get*Stats` | Aggregates | `{workflows,integrations,agents}` |
| `pipelines.list` | List pipelines | — | — | direct repo | `deals:read` | `pipelineRepo.List` | Read `pipelines` | `{pipelines,total}` |
| `pipelines.create` | Create pipeline | `name` | `stages:[{name,probability,category}]` | skips stage validation (`MCP-05`) | `deals:write` | `pipelineRepo.Create` | Tx: pipeline+stages | `{pipeline,stages}` |
| `pipelines.stages` | List stages | `pipeline_id` | — | post-fetch WS check | `deals:read` | `pipelineRepo.Get` | Read `pipelines`,`stages` | `{pipeline,stages}` |

---

## 9. Authentication and Authorization Review

**Verified working:**
- **Passwords:** Argon2id PHC (`m=65536,t=1,p=4,k=32`), 2-slot concurrency semaphore respecting `ctx.Done()`, dummy hash on missing user (`internal/auth/password.go:19-112`, `auth.go:167-186`).
- **Sessions:** 256-bit random tokens stored as SHA-256 hex, `HttpOnly`, `SameSite=Lax`, `Secure` forced in non-local envs. `ChangePassword` uses CAS, deletes other sessions, and revokes all OAuth access+refresh tokens (`internal/auth/change_password.go:44-62`).
- **API Keys:** `crm_` + 192-bit random hex, SHA-256 hashed, expiry/revocation/enabled/workspace/scope-intersection/rate-limit checks (`internal/service/agents/service.go:577-621`). Key CRUD/reveal/rotate require `ActorType == "user"`.
- **Encryption at rest:** AES-256-GCM (`enc:v1:`, random nonce, AAD `crm-integration-v1`) via `CRM_ENCRYPTION_KEY` (`internal/security/credentials.go:16-68`). Fail-closed writes for webhooks, integrations, mail connections, and `mail_oauth`.
- **Gmail OAuth (`mail_oauth`):** Sealed per workspace in `settings`, raw/ciphertext never returned, blocked case-insensitively in generic `admin.Service.{Get,Set,List,Delete}Setting` (`internal/service/admin/service.go:116-203`), gated on `RequireAdminRead`/`RequireAdminWrite`.
- **OAuth 2.1 + PKCE:** DCR requires authenticated session, `redirect_uris` restricted to HTTPS or loopback HTTP, mandatory `S256`, atomic single-use auth codes (10m) and refresh tokens (30d), HS256 JWT (1h) verified against DB row, `Cache-Control: no-store`, confidential client auth on revoke.
- **CSRF & CORS:** `http.CrossOriginProtection` + constant-time double-submit `CSRFMiddleware` (`ExemptPaths` skips login/register/OAuth token/revoke/authorize/mail callback; Bearer-only exemption on `/mcp`).
- **Admin gates:** `CRM_SECURITY_ADMIN_EMAILS` mandatory in non-local envs; `requireAdminScope` fails closed when empty and `COUNT(*) FROM users > 1`.

**Security gaps:** `SEC-01` (High — Gmail OAuth callback lacks browser cookie binding), `SEC-02` (Medium — `admin:*` DCR + single-user agent MCP `admin.*`), `SEC-03`–`SEC-07` (Low — `oauth_consent` param binding, refresh family revocation & PKCE charset/length, unauthenticated `/metrics`, throttling/self-rate-limit drift, `CRM_MAIL_ALLOW_PRIVATE_HOSTS=1` allowed in prod & legacy plaintext webhook secrets).

**Cross-check of `docs/security-review-2026-11-10.md`:** MCP auth/identity, key revocation/scope intersection, human-only email approval, SSRF/DNS-rebinding/TLS 1.2+, session hashing/flags, Origin+CSRF, Argon2id cap, new-write sealing, `os.Root`, auth/MCP audit logs, password-change revocation, and click-tracking open redirect are all **verified fixed**. Legacy plaintext webhook secret fallback and unblocked `CRM_MAIL_ALLOW_PRIVATE_HOSTS=1` remain open (`SEC-07`).

---

## 10. Database and Data Integrity Review

- **Verified stack:** `modernc.org/sqlite v1.60.1`, `pressly/goose/v3 v3.29.0` embedded migrations (`00001`–`00016`, `goose_db_version`), NO `sqlc`.
- **PRAGMAs:** `journal_mode=WAL` (verified), `foreign_keys=ON` (per-conn DSN + verified), `busy_timeout=5000ms`, `synchronous=NORMAL`, `temp_store=MEMORY`, `cache_size=-4000`, `page_size=4096`, `mmap_size=64MiB`. Single `*sql.DB` pool (`MaxOpenConns=4`, `MaxIdleConns=2`).
- **Verified working:** Zero SQL injection vectors found (all values bound with `?`, dynamic `ORDER BY` via switch allowlists, identifiers quoted via `quoteSQLiteIdentifier`), consistent `rows.Err()` / `defer rows.Close()`, atomic claim/consume queries (`ConvertWithRelations`, `MoveStage`, `ClaimForSending`, `ConsumeAuthorizationCode`, `ConsumeRefreshToken`, `ConsumeOAuthState`), `VACUUM INTO` backup and `ATTACH` isolation with `trusted_schema(OFF)` + `validateRestoredWorkspaceLinks`.
- **Confirmed defects:** `DB-01` (High — `BackupImport` deletes destination rows before checking backup workspace), `DB-02`–`DB-07` (Medium — `DEFERRED` write txs on WAL pool, Windows URI normalization in `BackupImport`, migration `00016` duplicate-email hard fail, missing `workspace_id` predicates in single-row repo methods, 4 mixed timestamp formats + index-defeating SQL functions, `DashboardTotals` cross-currency sum), `DB-08`–`DB-11` (Low — unescaped `LIKE`, schema FK/`CHECK`/`sessions`-index gaps, broken down migrations, unchecked `RowsAffected`/unbounded lists/N+1).

---

## 11. Frontend Review

- **Routes (`web/src/App.tsx`, lazy-loaded):** Public (`/`, `/login`, `/signup`, redirects `/administration`→`/admin` and `/activity`→`/audit`, `*`). Protected: `/dashboard`, `/leads`, `/deals`, `/contacts`, `/companies`, `/tasks`, `/projects`, `/inbox`, `/outbox`, `/calendar`, `/admin`, `/agent-console`, `/workflows`, `/integrations`, `/webhooks`, `/agents`, `/mcp-connections`, `/audit`, `/system`, `/deployment`, `/settings`.
- **Verified working:** Zero `dangerouslySetInnerHTML`/`innerHTML`/`eval`/`javascript:`; sandboxed email iframes with strict CSP; `safeInternalPath` and `safeHttpUrl` guards; no auth tokens in `localStorage`/`sessionStorage`; CSRF headers sent on all mutating calls (`api.ts`, `mcp-console.ts`, `McpConnectionsPage.tsx`, `SettingsPage.tsx`); native `<dialog>` with focus return & Escape, tab-trapped `Modal`/`ConfirmDialog`, `FormField` ARIA wiring, `aria-live` toasts, Ctrl/Cmd+K command palette, Kanban keyboard `<select>` fallback; zero completely dead buttons found.
- **Confirmed defects:** `FE-01` (High — infinite fetch loop on `DeploymentPage`), `FE-02`–`FE-08` (Medium — client-side sorting on paginated tables, dropdown lookups clamped at 200 active records, StrictMode disconnect race on `AgentConsolePage`, approve-then-send retry drops edits, no global 401 redirect + non-admin 403s, static `<Select>` drops custom industries/currencies, unguarded `response.json()` + dropped `AbortSignal`), `FE-09`–`FE-16` (Low — `#google-gmail` link/scroll, unconfirmed OAuth delete, delete error behind dialog, workflow validation field binding, swallowed non-400 errors, unguarded `.map` on OAuth lists, `active` badge gray, unused exports & 25 `oxlint` warnings).

---

## 12. Search Review

- **Implementation:** 6 active standalone FTS5 tables (`fts_companies`, `fts_contacts`, `fts_leads`, `fts_deals`, `fts_tasks`, `fts_projects`) with rowid-preserving triggers repaired in `00008_repair_fts_rowids.sql` and re-ensured on startup in `internal/db/migrate.go:95-179`. Prefix queries (`"<word>"* AND ...`), per-entity `entity:read` authorization, workspace isolation, and `archived_at IS NULL` post-filter.
- **Issues documented under `INFO-02` & `API-17`:** `00004` comment falsely says "external content mode"; `emails_fts` & `workflows_fts` (`00006`) are maintained on every write but never queried; `leads.qualification` is unindexed; archived rows remain in FTS5 (skewing BM25 stats); `total` is capped at `len(entities)*limit` (max 300); cross-entity `-bm25()` scores are unnormalized; duplicate `?entities=` inflates results; invalid `?entities=` returns `500` and empty `q` returns `null`; quote-escaping edge case `""""""*` untested because `fuzz_test.go` omits triggers/notes and discards `svc.Search` errors.

---

## 13. Security Review

Confirmed attack paths are ranked strictly in Section 19 (no theoretical speculation). Summary of highest-risk security findings:
- **`SEC-01` (High):** Cross-tenant Gmail mailbox-link CSRF on `/api/v1/mail/oauth/callback` when registration/multi-workspace is enabled.
- **`DB-01` (High):** Authenticated admin importing a backup from another workspace wipes their own workspace data.
- **`OPS-03` (High):** Kubernetes manifest placeholder secret strings are 33 chars long and satisfy `CRM_OAUTH_SECRET` `len >= 32` boot validation.
- **`SEC-02` (Medium):** DCR allows `admin:*` scopes; without `CRM_SECURITY_ADMIN_EMAILS` in single-user mode, OAuth JWTs access MCP `admin.*`.
- **`BE-02` (Medium):** Non-string `slog` attrs including `error` bypass log redaction.
- **`OPS-07` (Medium):** `torq-updater` does not load `<RepoDir>/.env` into its log-redaction secret list.
- **Confirmed clean:** SQL injection, XSS, static file traversal (`os.OpenRoot`), CSV formula injection (`spreadsheetSafeCSVCell`), open redirects on `/login` & `/t/c/`, `mail_oauth` generic admin/MCP leakage, API key exposure, SSRF/DNS rebinding on outbound HTTP/IMAP/SMTP (except CIDR allowlist omission in `webhooks.Update`/`integrations.validateSyncURLs`).
- **`npm audit --omit=dev`:** `0` vulnerabilities. Go `govulncheck`: **NOT VERIFIED — `govulncheck` not installed locally**.

---

## 14. Performance and Resource Usage

- **Documented targets:** `< 250 MiB` normal, `< 400 MiB` heavier load, `< 500 MiB` ceiling.
- **Current audit measurement:** **NOT MEASURED — runtime benchmark not executed in this read-only audit.** No memory, CPU, throughput, or latency numbers are claimed for this pass.
- **Static efficiency findings:**
  - `GOMEMLIMIT=128MiB` default (`cmd/crm/main.go:42-44`); `400MiB` in `Dockerfile:40`.
  - `FE-01` causes continuous polling waste on `/deployment`.
  - `OPS-05` rewrites full 1000-line JSON `deploy.log` per output line once full (~4 MiB I/O amplification per line).
  - `DB-06` SQL function wrappers prevent index usage on calendar/task/deal/audit filters.
  - `DB-09` missing `sessions(expires_at)` index forces full scan on login cleanup; redundant indexes increase write overhead.
  - `DB-11` unbounded list queries (`ListFailed`, `ListTemplates`, `ListSettings`, `ListConnections`, `ListStages`) & N+1 `ListStages` in `app/pipelines.go:34-42`.
  - `BE-12` `/metrics` calls `runtime.ReadMemStats` (brief STW) on every unauthenticated scrape.
  - Frontend Vite production bundle sizes (measured directly from `vite build`): largest JS chunks are `index-*.js` **`375.36 kB`** (gzip **`118.12 kB`**), `HomePage-*.js` **`103.46 kB`** (gzip **`33.44 kB`**), `AgentConsolePage-*.js` **`31.41 kB`** (gzip **`9.76 kB`**), `MailInboxPage-*.js` **`26.98 kB`** (gzip **`8.09 kB`**).

---

## 15. Deployment and Self-Hosting Review

- **Single binary (`make build`):** Ready (`CGO_ENABLED=0`, pure-Go SQLite, embedded migrations). Keep `web/dist` and `CHANGELOG.md` alongside binary CWD.
- **Docker Compose:** **Needs manual intervention before first boot.** Default `up -d` starts `nginx` without a profile, failing on missing `./certs/{fullchain,privkey}.pem` and colliding with host Caddy on ports `80`/`443` (`OPS-04`). `CRM_OWNER_EMAIL`/`CRM_OWNER_PASSWORD` default empty while signup is locked (`OPS-14`). `monitoring` profile ships broken `promtail`, missing `alertmanager`, K8s SD in Compose, and `:latest` tags (`OPS-11`).
- **VPS + Caddy + `torq-updater`:** Strong architecture (non-root `crm` container, read-only rootfs, `cap_drop: [ALL]`, `no-new-privileges`, `127.0.0.1:8080`, `ConstantTimeCompare` bearer auth, no shell exec). Fix `OPS-01`, `OPS-05`, `OPS-06`, `OPS-07`, `OPS-08`, and `OPS-09` before trusting unattended rollbacks.
- **Kubernetes:** **Not ready verbatim** (`OPS-03`, `OPS-10`).
- **`scripts/release.sh`:** **Broken** (`OPS-02`); use `.github/workflows/release.yml` instead (note `release.yml` does not yet package `torq-updater` binaries, `OPS-13`).
- **GitHub Actions CI:** Latest run `52779792639` on `9f87652` passed (`success`, `2m22s`). Actions use floating `@v7` tags rather than commit SHAs; `ci.yml` omits `go build ./cmd/updater` and security scans (`OPS-13`).

---

## 16. Documentation Review

- **0 broken local relative markdown links** across root `*.md`, `docs/*.md`, `k8s/*.md`, `monitoring/*.md`.
- **Major drift (`DOC-01`, `DOC-02`, `DOC-03`):**
  - `LICENSE:148` non-standard wording (`"deliberate faithless acts"` → `NOASSERTION` on GitHub).
  - `docs/admin-guide.md`, `docs/api-docs.md`, `docs/developer-guide.md`, `docs/user-guide.md` contain numerous nonexistent endpoints, unimplemented features (SSO, 2FA, RBAC roles, Outlook, CalDAV, report builder, PWA), wrong library claims (`sqlc`, `axios`, `Zustand`, `TanStack`, `Zod`, `oapi-codegen`, `mockery`), and stale paths (`/app/logs/*.log`, `yourorg/crm`, `main`/`develop`).
  - `README.md` omits `CRM_ENCRYPTION_KEY` from prod boot-failure list and omits `cmd/updater/`, `deploy/`, `docs/one-click-update.md`.
  - `PRD.md` cites Go `1.23`; `Implementaion_Plan.md` has filename typo, Vite 5 / `//go:embed` / HPA / 25+ alerts / 5 missing docs.
  - `TORQ_CRM_GITHUB_RELEASE_SETUP_REPORT.md` is stale point-in-time (`0.0.0`, `@v4`/`@v5`).
  - `internal/app/app.go:627` misleading comment says `// Admin endpoints (public for monitoring)`.

---

## 17. Testing and QA Review

### Executed Checks (Non-Destructive)

| Check | Result | Notes |
| --- | --- | --- |
| `C:\go1275\go\bin\go.exe vet ./...` (`CGO_ENABLED=0`) | **PASS** (exit 0) | No warnings |
| `C:\go1275\go\bin\go.exe test -count=1 ./...` (`CGO_ENABLED=0`) | **PASS** (exit 0) | **20** packages passed; **20** packages `[no test files]` |
| `npx tsc -b --noEmit` (`web/`) | **PASS** (exit 0) | Zero type errors |
| `npx oxlint` (`web/`, via `rtk bypass`) | **PASS** (exit 0) | **0 errors, 25 warnings** (54 files, 116 rules): `17 react(set-state-in-effect)`, `4 react(only-export-components)`, `3 eslint(no-unused-vars)`, `1 react-hooks(exhaustive-deps)` |
| `npx vite build --outDir $env:TEMP\torq-audit-web-dist --emptyOutDir` | **PASS** (exit 0) | Built in `3.25s`; temp dir removed after build |
| `npm audit --omit=dev --json` (`web/`) | **PASS** (exit 0) | `0` vulnerabilities |
| `gh run list --limit 5` | **PASS** (read-only) | Run `52779792639` (`9f87652`): `success` (`2m22s`) |
| `go test -race ./...` (local Windows) | **NOT VERIFIED** | `gcc` not installed (`CGO_ENABLED=0`); CI Linux ran `-race` and passed (`52779792639`) |
| `govulncheck ./...` | **NOT VERIFIED** | `govulncheck` not installed locally |

**Packages with `[no test files]` (20 of 40):** `cmd/crm`, `cmd/imapstub`, `db/migrations`, `internal/logging`, `internal/model`, `internal/oauthscopes`, `internal/permissions`, `internal/service`, `internal/service/{admin,agents,calendar,companies,contacts,dashboard,deals,integrations,leads,projects,tasks,workflows}`, `internal/uuid`. Frontend (`web/`) has **no test runner** configured. `internal/service/search/fuzz_test.go` discards `svc.Search` errors (`_, _ =`) and omits triggers/`notes` from its fake schema.

---

## 18. End-to-End Workflow Verification

| Workflow | Path Traced | Status | Exact Break / Friction Point |
| --- | --- | --- | --- |
| **A — Contact creation** | `ContactsPage` → `POST /api/v1/contacts/create` → `contacts.Service.Create` → `ContactRepository.Create` → SQLite + FTS5 → `201` → refresh | **Works (with caveats)** | Company picker clamped at 200 active (`FE-03`); no dedupe (`API-07`); frontend requires `last_name`+`email` stricter than backend; non-400 errors hidden (`FE-13`). |
| **B — Lead management & conversion** | `LeadsPage` → `POST/PATCH /api/v1/leads/*` → `POST /api/v1/leads/{id}/convert` → `ConvertWithRelations` tx → SQLite + FTS5 | **Partial** | `PATCH` to/from `converted` hits `500` (`API-04`); convert omits created IDs, zeros omitted `amount`, races return `400` vs `409`, no dedupe (`API-05`); row Convert button stays enabled with 0 pipelines. |
| **C — Deal management & pipeline data** | `DealsPage` → `GET /api/v1/pipelines`, `POST/PATCH /api/v1/deals/*` → `deals.Service` → `DealRepository` → `DashboardMetrics` | **Partial** | `Create` skips `StageMeta` & allows empty `currency` (`API-06`); `company_id` filter dropped (`API-13`); dropdowns clamped at 200 (`FE-03`); multi-currency `DashboardTotals` / `PipelineStageMetric` inaccurate (`DB-07`, `API-08`). |
| **D — Agent MCP interaction** | Client → `/mcp` → Auth (JWT / API key) → `tools/list` (92 tools) → `tools/call` → service → SQLite + audit/metrics | **Works (with caveats)** | API-key `calendar_events.{create,update}` fails (`MCP-01`); `mail.oauth.providers` env-only (`MCP-02`); `workflows.execute` & `integrations.sync` stubbed (`API-02`); `mail.connections.delete` silent success (`MCP-04`). |
| **E — OAuth 2.1 + PKCE agent auth** | RFC 9728 `401` → DCR (`/oauth/register`) → `GET/POST /oauth/authorize` (`S256`) → `POST /oauth/token` → Bearer `/mcp` → refresh/revoke | **Works (static trace)** | Core flow solid. Gaps: `admin:*` DCR + single-user agent `admin.*` (`SEC-02`), `oauth_consent` param binding (`SEC-03`), no refresh family revocation (`SEC-04`). Live round-trip not executed. |
| **F — Global search** | `WorkspaceShell` Ctrl/Cmd+K (220ms debounce) → `GET /api/v1/search?q=&limit=8` → `search.Service` → FTS5 `MATCH` + BM25 → `recordUrl` | **Works** | Invalid `?entities=` returns `500`, empty `q` returns `null` (`API-17`); `total` capped at 300 & unnormalized cross-entity BM25 (`INFO-02`). |
| **G — Application lifecycle** | `GOMEMLIMIT` → `config.Load` → `ensureLocalEncryptionKey` → `db.Open` (WAL) → `db.Migrate` → HTTP/MCP/`mailSvc`/`releaseFeed` → `Shutdown` | **Works (with caveats)** | `ReleaseFeed.StartAutoCheck` goroutine untracked (`BE-06`); `jobs.Pool` shutdown can overrun timeout by +7s (`BE-11`); `CRM_ENV=""` key-gen mismatch (`BE-05`). |

---

## 19. Confirmed Findings

*(Deduplicated; format: ID | Severity | Confidence | Category | File:Line | Evidence | Impact | Recommended Fix.)*

### High Severity (10)

- **`SEC-01`** | **HIGH** | HIGH CONFIDENCE | Security / OAuth | `internal/httpserver/mail_handlers.go:379-430`, `internal/service/mail/oauth.go:303-376`, `internal/app/app.go:581`
  - **Explanation & Evidence:** `BeginOAuthConnect` returns `authorization_url` without setting a cookie binding `state` to the caller's browser. `OAuthCallback` is `NoAuth`, resolves `wsID, userID, provider` solely from `state`, and consumes it using that same `wsID`.
  - **Attack Path & Impact:** In multi-workspace/open-registration deployments, an attacker starts Google OAuth in Workspace B and tricks a victim into consenting; the victim's code links their Gmail inbox into Workspace B (cross-tenant mailbox hijacking). *(Lower impact in closed single-owner deployments.)*
  - **Fix:** Set an `HttpOnly`, `SameSite=Lax`, `Secure` (non-local/TLS) cookie binding `state` in `BeginOAuthConnect` and verify constant-time match in `OAuthCallback` before consuming `state`.

- **`DB-01`** | **HIGH** | HIGH CONFIDENCE | Database / Data Loss | `internal/httpserver/admin_handlers.go:838-911` (`AdminHandler.BackupImport`)
  - **Explanation & Evidence:** Lines `843-853` execute `DELETE FROM <table_name> WHERE workspace_id=?` (and `pipeline_stages`) unconditionally for every table in `dataOnlyRestoreTables` *before* checking whether `actor.WorkspaceID` exists in `import_db.workspaces`. Line `896` then inserts `WHERE workspace_id = (SELECT id FROM import_db.workspaces WHERE id = ?)`.
  - **Impact:** Importing a valid backup from a different workspace/install silently deletes all destination workspace CRM records and commits 0 rows with HTTP `200 OK`.
  - **Fix:** Assert `SELECT 1 FROM import_db.workspaces WHERE id = ?` exists before running any `DELETE`, returning `400` if absent.

- **`FE-01`** | **HIGH** | HIGH CONFIDENCE | Frontend / Performance | `web/src/DeploymentPage.tsx:166,184-237`, `web/src/ToastContext.tsx:100-120`
  - **Explanation & Evidence:** `useToastActions()` returns a fresh `{ success, error, warning, info }` object literal every render (`ToastContext.tsx:119`). `DeploymentPage` puts `[toast]` in `loadStatus`'s `useCallback` deps (`:229`); the effect at `:231` runs `loadStatus(false)` and `api.get('/releases')` whenever `loadStatus` changes, calling `setStatus(data)` → re-render → new `toast` → infinite fetch loop.
  - **Impact:** Continuously hammers `/api/v1/admin/deployment/status?since=0` and `/api/v1/releases` while `/deployment` is open (also resets the 1.5s poll timer every render).
  - **Fix:** Memoize `useToastActions()` with `useMemo` and destructure stable callbacks in `DeploymentPage.tsx`; add `AbortController` cleanup.

- **`API-01`** | **HIGH** | HIGH CONFIDENCE | REST API / Error Handling | `internal/httpserver/mail_handlers.go:31-49`, `internal/permissions/permissions.go:47-49`
  - **Explanation & Evidence:** `MailHandler.handleError` omits `writeKnownServiceError` and matches `strings.Contains(msg, "unauthorized") || strings.Contains(msg, "forbidden")`, whereas permission sentinels are `"no workspace context"`, `"no actor identity"`, and `"scope denied"`.
  - **Impact:** Missing scopes on `/api/v1/mail/*`, `/api/v1/inbox/*`, `/api/v1/emails/{id}/tracking`, and `POST /api/v1/mail/sync` return HTTP `500` instead of `403`.
  - **Fix:** Call `if writeKnownServiceError(w, err) { return }` at the top of `MailHandler.handleError`.

- **`API-02`** | **HIGH** | HIGH CONFIDENCE | CRM / Workflows & Integrations | `internal/service/workflows/service.go:315-384`, `internal/service/integrations/service.go:228-265`
  - **Explanation & Evidence:** Every workflow action (`create_task`, `assign_owner`, `add_note`, `update_field`, `create_email_draft`, `notify`), `condition`, `webhook`, and `mcp_call` returns `service.ErrNotConfigured`; only `delay` (max 30s) runs. `integrations.Service.Sync` and `Test` unconditionally record failed sync logs and return `service.ErrNotConfigured`. *(Covers both REST and MCP.)*
  - **Impact:** Workflow executions return `201 Created` (`running`) then fail asynchronously; integration sync/test always fail with `501` / MCP `IsError: true`.
  - **Fix:** Implement executors/adapters or gate/document unimplemented step types clearly at create/execute time.

- **`MCP-01`** | **HIGH** | HIGH CONFIDENCE | MCP / Calendar | `internal/service/calendar/service.go:66`, `internal/repository/references.go:62-64`, `internal/repository/calendar.go:45,120`, `internal/app/app.go:938`
  - **Explanation & Evidence:** API-key auth sets `actor.ActorID = key.AgentID` (`app.go:938`); `calendar.Service.Create` assigns `OrganizerID: actor.ActorID` (`calendar/service.go:66`); `validateEntityReferences` validates `OrganizerID` strictly against `users` (`references.go:62-64`).
  - **Impact:** Every `calendar_events.create` (and `update` of agent-organized events) via API key fails with `ErrInvalidReference`. OAuth agents pass only because `claims.Sub` is a `users.id`.
  - **Fix:** Validate `OrganizerID` against `users` or `agents` (matching `actor.ActorType`), or treat `organizer_id` as an actor reference without restricting to `users`.

- **`OPS-01`** | **HIGH** | HIGH CONFIDENCE | Deployment / Rollback | `cmd/updater/main.go:854-876` (`failWithRollback`)
  - **Explanation & Evidence:** On failed update, `docker compose up -d --no-deps` runs at lines `854-856` while `git reset --keep prevSHA` runs afterward at line `869`.
  - **Impact:** If the pulled commit modifies `docker-compose.yml` (new `${VAR:?}`, mount change, syntax error), automatic rollback fails using the new compose file.
  - **Fix:** Run `git reset --keep prevSHA` before restarting the previous image (or snapshot the previous compose config).

- **`OPS-02`** | **HIGH** | HIGH CONFIDENCE | Release Script | `scripts/release.sh:190-204,227-243,320-348`
  - **Explanation & Evidence:** Copies `${DIST_DIR}/public` (app serves `web/dist`), packages host `${DIST_DIR}/crm` discarding cross-compiled binaries, hashes self-referencing `release-manifest-${VERSION}.json` while writing it inside `${ARTIFACTS_DIR}`, copies all `*.md` including internal plans, and benchmarks unauthenticated routes against `data/crm.db`.
  - **Impact:** Artifacts built by `scripts/release.sh` serve 404 for the entire SPA and omit target-architecture binaries.
  - **Fix:** Fix paths/arch packaging/manifest staging or retire `scripts/release.sh` in favor of `.github/workflows/release.yml`.

- **`OPS-03`** | **HIGH** | HIGH CONFIDENCE | Kubernetes / Secrets | `k8s/deployment.yaml:76-81,133`, `k8s/kustomization.yaml:16-28`, `k8s/README.md:7-8`, `cmd/crm/main.go:136`
  - **Explanation & Evidence:** `CRM_OAUTH_SECRET` and `CRM_ENCRYPTION_KEY` placeholders are `"GENERATE_WITH_OPENSSL_RAND_HEX_32"` (33 chars — passes `len >= 32` in `config.go:352`; `main.go:136` checks only `!= ""`, deferring hex validation until first seal). `kustomization.yaml` injects literal `"${VERSION}"` into Deployment labels (invalid K8s label chars). `image: crm:latest` and unused `GRAFANA_PASSWORD` injected into `crm` pod.
  - **Impact:** `kubectl kustomize k8s/ | kubectl apply -f -` fails label validation; unedited Secret boots production with a predictable OAuth signing secret and broken encryption.
  - **Fix:** Remove placeholder secret values, validate hex `CRM_ENCRYPTION_KEY` at startup, fix `k8s/README.md` and labels, drop `GRAFANA_PASSWORD` from `crm-secrets`.

- **`OPS-04`** | **HIGH** | HIGH CONFIDENCE | Docker Compose | `docker-compose.yml:124-141`, `nginx/conf.d/crm.conf:4,10-12`
  - **Explanation & Evidence:** `nginx` runs without a Compose profile, binds host `80:80`/`443:443`, mounts absent `./certs:/etc/nginx/certs:ro`, hardcodes `server_name crm.example.com`, lacks hardening/healthcheck/limits, and uses floating `nginx:alpine`.
  - **Impact:** Fresh `docker compose up -d` crash-loops immediately and collides with host Caddy on ports 80/443.
  - **Fix:** Put `nginx` behind a Compose profile (`profiles: ["nginx"]`), pin its tag, and add healthcheck/hardening.

### Medium Severity (36)

| ID | Category | Location | Evidence & Impact | Recommended Fix |
| --- | --- | --- | --- | --- |
| `BE-01` | Observability | `app.go:375-380`, `security.go:238`, `auth.go:428`, `metrics.go:151-154` | `TimeoutMiddleware`/`SessionMiddleware` clone `*http.Request` via `WithContext`; `metrics` reads `req.Pattern == ""` → every Prometheus route labeled `"unmatched"`. | Pass mutable `*routeLabel` in context populated from `Handler(r)`. |
| `BE-02` | Logging / Security | `internal/logging/logging.go:78-94` | Sensitive-key & value redaction sit inside `if a.Value.Kind() == slog.KindString`; `error` (`KindAny`) & non-string attrs log unredacted. | Match sensitive keys for all kinds; redact `error`/`fmt.Stringer` strings. |
| `BE-03` | HTTP / Reliability | `internal/httpserver/server.go:196-205`, `metrics.go:144-177` | Recovers `http.ErrAbortHandler`, writes 500 JSON even after headers committed, unwinds past `metricsReg.Middleware`. | Re-panic `ErrAbortHandler`, track `wroteHeader`, recover inside metrics. |
| `SEC-02` | Auth / OAuth / MCP | `oauth_handlers.go:77-111`, `oauth/service.go:108-113`, `mcp/server.go:126-147` | DCR permits `admin:*`; when `CRM_SECURITY_ADMIN_EMAILS` is unset in single-user mode, OAuth agent JWTs pass `requireOperator`. | Reject `ActorType != "user"` unconditionally in `requireOperator` and/or drop `admin:*` from DCR. |
| `API-03` | OpenAPI / REST | `agent_handlers.go:153-157`, `openapi.yaml:721` | `/api/v1/agents/{id}/restore`: spec `post`, handler `PATCH` only (`405`). | Align spec or handler method. |
| `API-04` | REST / Leads | `lead_handlers.go:134-149`, `leads/service.go:198-202` | `PATCH /leads/{id}` switching `status` to/from `converted` hits unhandled error string → `500`. | Map sentinel error to `400`/`409`. |
| `API-05` | CRM / Leads | `lead_handlers.go:151-174`, `lead_conversion.go:18-133` | Convert omits created IDs, turns omitted `amount` into `0`, race returns `400` vs `409`, empty body fails `EOF`, no dedupe. | Return `{lead,company_id,contact_id,deal_id}`, use `*int64` amount fallback, `409` on race, accept empty body. |
| `API-06` | CRM / Deals | `internal/service/deals/service.go:88-120` | `Create` omits `StageMeta` (`won_at`/`lost_at`/default `probability`) and accepts empty `currency`. | Apply `StageMeta` on `Create`; require or default `currency`. |
| `API-07` | CRM / CSV | `contacts/service.go`, `companies/service.go`, `leads/service.go`, `export_handlers.go:128-252,274,524-565` | `FindDuplicate` unused on create/import; CSV omits `custom_fields`, swallows parse errors, truncates silently at `100000`, imports `converted` with `NULL` `converted_at`. | Wire optional dedupe, surface CSV errors, flag truncation, guard `converted`. |
| `API-08` | Dashboard | `internal/service/dashboard/service.go:69-76,118-142` | `PipelineStageMetric` drops `currency`/`category` (duplicate `stage_id` rows); `RecentActivity` hardcoded `[]`. | Add `currency`/`category` and wire real activity feed or document omission. |
| `API-09` | SSRF Policy | `webhooks/service.go:264`, `integrations/service.go:296-298` | `webhooks.Update` and `integrations.validateSyncURLs` hardcode empty `SSRFAllowedCIDRs`. | Pass `s.allowedCIDRs` / configured CIDRs. |
| `API-10` | Admin API | `admin_handlers.go:205-210,328-352,414-507` | `Workflows`/`Integrations` hardcoded empty; `Metrics` zeroes CPU/disk/network; `Agents` raw SQL returns `rate_limit` as `*string` & `scopes` as JSON string. | Wire `admin.Service` stats & `agents.Service.ListAgents`; update OpenAPI. |
| `API-11` | OpenAPI Drift | `api/openapi/openapi.yaml` vs `app.go` | Missing 5 paths / 7 ops (`deployment/*`, `mail/oauth/config`, `releases`), wrong status codes, undocumented query params, `format: uuid` on non-UUIDs, misleading top-level Bearer `security`. | Sync `openapi.yaml` with actual routes/auth/schemas. |
| `MCP-02` | MCP / Mail | `internal/mcp/tools.go:1186-1196` | `mail.oauth.providers` calls env-only `mail.Providers()`, ignoring workspace-saved `mail_oauth` DB settings. | Call `t.mailSvc.ListProvidersForWorkspace`. |
| `DB-02` | SQLite / Concurrency | `internal/db/tx.go:13`, `admin_handlers.go:822`, `lead_conversion.go:19`, `mail.go:526`, `oauth.go:166`, `pipelines.go:202`, `auth.go:292` | `DEFERRED` write transactions on `MaxOpenConns=4` WAL pool upgrade read snapshots → immediate `SQLITE_BUSY` ignoring `busy_timeout`. | Use `BEGIN IMMEDIATE` or pin a `MaxOpenConns(1)` writer pool. |
| `DB-03` | Backup / Windows | `internal/httpserver/admin_handlers.go:757,798` | `BackupImport` builds `file:` URI without `filepath.Abs`/leading `/` normalization. | Reuse URI-builder helper from `internal/db/db.go`. |
| `DB-04` | Migrations | `db/migrations/00016_security_hardening.sql:6-7` | `CREATE UNIQUE INDEX ... LOWER(email)` fails hard on upgraded DBs with duplicate normalized emails across workspaces. | Pre-check collisions and document/remediate before mutating. |
| `DB-05` | Tenant Defense-in-Depth | `internal/repository/*.go` (15 repos incl. `Archive`, `Get`, `Update`, `List`) | Single-row/archive mutations omit `AND workspace_id = ?`; empty `opts.WorkspaceID` silently drops tenant filter (currently guarded by services). | Require non-empty `workspaceID` in repository SQL predicates. |
| `DB-06` | DB / Indexes | `repository/*.go` (`created_at` comparisons, `julianday`, `substr`, `sqliteInstant`) | Four incompatible timestamp text encodings + wrapped indexed columns cause wrong comparisons and full table scans. | Normalize writes to UTC `RFC3339Nano`, backfill, query raw columns. |
| `DB-07` | Dashboard / Money | `internal/repository/dashboard.go:20-26` | `DashboardTotals` sums/averages `deals.amount` across currencies without `GROUP BY d.currency`. | Group totals by currency (matching `DashboardInsights`). |
| `FE-02` | Frontend / Tables | `ContactsPage`, `CompaniesPage`, `LeadsPage`, `DealsPage` | Sort dropdowns sort only the active 25-row page client-side instead of sending `sort`/`order` to backend. | Pass server `sort`/`order` and reset `page` to 1. |
| `FE-03` | Frontend / Data Loss | `ContactsPage.tsx:119`, `DealsPage.tsx:185,194`, `repository.go:20` | Dropdown lookups request `limit: 1000, status: 'active'`, clamped to `MaxLimit = 200`; >200th or inactive links vanish on edit. | Use searchable `RecordPicker` + by-ID fetch for selected record. |
| `FE-04` | Frontend / React | `web/src/AgentConsolePage.tsx:84,125,147-176` | StrictMode unmount aborts connect without clearing `connectingRef.current`; missing `catalog` dep. | Clear `connectingRef.current` in cleanup; memoize `catalog`. |
| `FE-05` | Frontend / Mail | `EmailsPage.tsx:124-127`, `MailInboxPage.tsx:231-233,341-343` | After approve succeeds and send fails, retrying Send ignores subsequent edits and dispatches stale approved email. | Lock fields once approved or warn before retry. |
| `FE-06` | Frontend / Auth | `api.ts:91-125`, `WorkspaceShell.tsx:92`, `DashboardPage.tsx:133`, `SettingsPage.tsx:519-599` | No global 401 redirect on session expiry; non-allowlisted users poll admin deployment, get Dashboard audit error, and see admin-only Backup UI. | Global 401 handler; expose admin capability on `/auth/me` or hide on 403. |
| `FE-07` | Frontend / Forms | `CompaniesPage`, `LeadsPage`, `DealsPage` | Static `<Select>` lists omit custom industry/currency values, silently blanking/resetting them on edit. | Inject fallback `<option>` for current unknown value. |
| `FE-08` | Frontend / API | `admin-data.ts:30-35`, `McpConnectionsPage.tsx:212-224` | Unguarded `response.json()` throws `SyntaxError` on HTML 502s; `loadHealth` drops `AbortSignal`. | Parse text via `try/catch`; forward `signal`. |
| `OPS-05` | Updater / I/O | `cmd/updater/main.go:488-495` | `len(u.logs)%25 == 0` after truncating to `maxLogLines=1000` (`1000%25==0`) rewrites full JSON `deploy.log` every line. | Check `u.nextIdx%25 == 0`. |
| `OPS-06` | Updater / Concurrency | `cmd/updater/main.go:640-655,759-780` | `Check()` unlocks `u.mu` before `git fetch`, racing with `StartUpdate()`/`runUpdate()`. | Serialize Git operations with a shared busy flag/mutex. |
| `OPS-07` | Updater / Secrets | `cmd/updater/main.go:377-397` | `collectSecrets()` reads only updater `os.Environ()`, never `<RepoDir>/.env` (`CRM_ENCRYPTION_KEY`, `CRM_OAUTH_SECRET`, etc.). | Parse secret keys from `<RepoDir>/.env` into `u.secrets` per run. |
| `OPS-08` | Updater / Health | `cmd/updater/main.go:1037,1065-1091` | `"active, proxy_unreachable"` satisfies `HasPrefix(..., "active")`, suppressing public HTTPS failure warnings. | Check `strings.Contains(caddyStatus, "proxy_unreachable")`. |
| `OPS-09` | Updater / Systemd | `deploy/torq-updater.service:1-25`, `cmd/updater/main.go:114-156,781,1280` | Runs as `root`, lacks `git safe.directory` docs, doesn't reject `0.0.0.0` bind, no `TimeoutStopSec=` (90s SIGKILL vs 20m build). | Document `safe.directory`, guard non-private bind IPs, set `TimeoutStopSec=`. |
| `OPS-10` | Kubernetes | `k8s/deployment.yaml:233,287-307` | Legacy `NetworkPolicy` namespace labels, egress blocks `80/143/25/9099`, `configuration-snippet` disabled on modern `ingress-nginx`. | Use `kubernetes.io/metadata.name`, review egress, document snippet. |
| `OPS-11` | Monitoring / Compose | `docker-compose.yml:142-210`, `monitoring/prometheus.yml`, `promtail-config.yml:21` | `promtail` mounts no logs; `prometheus.yml` references absent `alertmanager:9093` and runs K8s SD in Compose; `:latest` tags. | Split Compose/K8s configs, mount logs ro, pin tags, fix alertmanager. |
| `DOC-01` | License | `LICENSE:148` | `"deliberate faithless acts"` deviates from Apache 2.0 `"deliberate and grossly negligent acts"` → `NOASSERTION`. | Review legally and restore verbatim Apache 2.0 text if intended. |
| `DOC-02` | Docs | `docs/{admin-guide,api-docs,developer-guide,user-guide}.md` | Extensive phantom routes, unimplemented features (SSO/2FA/RBAC/CalDAV/Outlook/PWA), wrong stack claims (`sqlc`/`axios`/`Zustand`). | Rewrite guides strictly from source code & OpenAPI. |

### Low Severity (40)

- **`BE-04`** (`security.go:137,158`): `RateLimitMiddleware` logs unredacted `r.URL.Path` (tracking tokens/MCP hashes); `RequestSizeMiddleware` uses `getClientIP(r)` instead of `ClientIP(r, trustedProxies)`.
- **`BE-05`** (`cmd/crm/main.go:139-143`, `config.go:174-176`): `ensureLocalEncryptionKey` treats `CRM_ENV=""` as local while `config.IsLocalEnv` treats it as strict.
- **`BE-06`** (`releases.go:141-168`, `app.go:306,413-460`): `ReleaseFeed.StartAutoCheck` goroutine untracked on shutdown.
- **`BE-07`** (`jsonutil.go:17,57-59`, `security_config.go:16`): `MaxBodyBytes` (8 MiB) undercuts default `MaxRequestBodySize` (10 MiB) and yields `400` instead of `413`.
- **`BE-08`** (`handlers.go:71-80,134-146`): `CompanyHandler.List` turns invalid `is_client` into `false` and drops error logs (no logger injected).
- **`BE-09`** (`mail/service.go:106` vs `config.go:346`): `CRM_MAIL_INSECURE_SKIP_VERIFY` checks `== "1"` instead of `cfg.Security.MailInsecureSkipVerify` (`ParseBool`).
- **`BE-10`** (`config.go:63,111`, `audit_middleware.go:45,135-138`): Unused/unwired config fields (`AuditLogMaxEntries`, `Idempotency*`, `PRAGMAForeignKeys`, `SSRFBlockPrivateIPs`); `AuditLogMaxSize` only truncates after 64 KiB buffering.
- **`BE-11`** (`jobs.go:100-103,148-167`, `main.go:114-124`): `enqueued.Add(1)` runs after channel send; shutdown can overrun deadline by up to +7s; no retry/backoff.
- **`SEC-03`** (`oauth_handlers.go:130-137,236-240`): `oauth_consent` cookie does not bind consent form params server-side (same-site tamper only).
- **`SEC-04`** (`oauth/service.go:183-185,297-315`, `repository/oauth.go:296-322`): No refresh-token family revocation on replay; no RFC 7636 length/charset check on PKCE values.
- **`SEC-05`** (`app.go:454/478`, `metrics.go:183-248`): Unauthenticated `/metrics` exposes route/MCP inventory and triggers `runtime.ReadMemStats` STW *(deduped with `BE-12`)*.
- **`SEC-06`** (`oauth_handlers.go:305`, `agent_handlers.go:291,318`, `agents/service.go:163-197`): `OAuthHandler.Token` keys throttle on caller `clientID`; `AgentHandler` reveal/rotate uses `peerIP(r)` ignoring trusted proxies; `agents:write` agent can edit own `RateLimit`.
- **`SEC-07`** (`mail/service.go:100`, `config.go:336-359`, `webhooks/service.go:70-71`, `mail_handlers.go:276`): `CRM_MAIL_ALLOW_PRIVATE_HOSTS=1` not blocked in prod; legacy plaintext webhook secrets still accepted; case-sensitive `http://`/`https://` click check.
- **`API-12`** (`app/pipelines.go:24`, `admin_handlers.go`): No `pipelines` service; `admin_handlers.go` bypasses `admin.Service`; REST lacks pipeline create / workspace settings routes.
- **`API-13`** (`deals/service.go:53-67`, `deal_handlers.go:70-79`, `mcp/tools.go:346-352`): `deals.ListInput` omits repo-supported `company_id`; MCP `listDeals` drops all filters except `query,limit,offset`.
- **`API-14`** (`repository/validation.go:17-120`, `00002_core_schema.sql`): No enum allowlists/CHECKs on `status`, `priority`, `category`, `currency`.
- **`API-15`** (`mail/service.go:446-478`, `mail/oauth.go:381,433`): `UpdateInboundFlags` cannot unlink `related_type` and skips ref checks; PKCE `code_verifier` stored in memory only *(deduped with `MCP-07`)*.
- **`API-16`** (`email/service.go:269-302`): `Approve` sets `status="queued"` without enqueueing; no background poller exists.
- **`API-17`** (`search_handler.go:38,63-67`, `search.go:154`): Invalid `?entities=` returns `500`; empty `q` returns JSON `null` instead of `[]`.
- **`MCP-03`** (`mcp/server.go:216-243,332-354`): `isMutatingMCPTool` suffix denylist logs unknown/denied calls to `audit_logs` and drops `resource_id` for non-`id` args.
- **`MCP-04`** (`mcp/tools.go:1140-1146`, `repository/mail.go:179-182`): `mail.connections.delete` skips `RowsAffected()` → false success on missing/foreign ID.
- **`MCP-05`** (`mcp/tools.go:1384-1427`, `repository/pipelines.go:29-54`): `pipelines.create` skips stage name non-empty & probability `0..100` checks.
- **`MCP-06`** (`mcp/tools.go:1156-1183`, `mail_handlers.go:136-163`): `mail.sync` / `SyncNow` gated on `emails:send` (outbound) instead of `integrations:write` + stale comments.
- **`MCP-07`** (`tasks/service.go:38,100`, `auth.go:385`, `mcp/server.go:248,367-370`, `app.go:873`, `agents/service.go`): Ignored `created_by` in MCP schema; `SessionMiddleware` lacks `TrimSpace` on `Bearer `; hardcoded MCP `Version`; `DisableLocalhostProtection: false` proxy Host note; `tools/list` unfiltered by scope; hardcoded `2 rps` OAuth limit; `agents.Service` mutators rely on `SessionMiddleware` rather than checking `ActorType=="user"`.
- **`DB-08`** (`repository/*.go`, `admin_handlers.go:438,455`): Unescaped `LIKE` wildcards (`%`, `_`, `\`) in 10+ filter functions; raw SQL duplicates `AgentRepository.List`.
- **`DB-09`** (`00001`, `00002`, `00007`, `00011`, `00012`): Missing FKs (`workspaces`, `sessions.user_id`, `deals.lead_id`, `tasks.project_id`), missing `sessions(expires_at,user_id)` indexes, non-UNIQUE `idx_api_keys_hash`, zero `CHECK` constraints, redundant indexes.
- **`DB-10`** (`00004`, `00008`, `00009`, `00014`): Incomplete/irreversible down migrations (`00004` leaves `trg_*` triggers).
- **`DB-11`** (`repository/*.go`, `db.go:165,223,297`, `admin_handlers.go:714,765`): Unchecked `RowsAffected()`, unbounded list queries, N+1 `ListStages`, swallowed `json.Marshal` errors, `RecordEvent` 10k cap divergence, `ev.URL` in `bounce_reason`, 32-bit hex prefix revocation, `quick_check` vs `integrity_check`, full DSN logged at `Info`.
- **`FE-09`** (`MailInboxPage.tsx:955`, `SettingsPage.tsx:369`): `<a href="/settings#google-gmail">` causes full reload without scroll-to-hash; no Inbox Gmail connect button when `conns.length > 0`.
- **`FE-10`** (`SettingsPage.tsx:101-116,461`): Google OAuth credential delete lacks `ConfirmDialog`.
- **`FE-11`** (`MailInboxPage.tsx:1071`): Mailbox delete error renders behind open dialog.
- **`FE-12`** (`WorkflowsPage.tsx:76-81,163`): Step JSON validation error binds to Step Name input.
- **`FE-13`** (`ContactsPage`, `CompaniesPage`, `LeadsPage`, `DealsPage`, `AgentsPage`, `WebhooksPage`): Non-400 `ApiError` messages replaced with generic `'Failed to save'`.
- **`FE-14`** (`McpConnectionsPage.tsx:514,519,586`, `repository/oauth.go:39-43`): Unguarded `.map` on nullable `scopes`/`redirect_uris`.
- **`FE-15`** (`components.tsx:705-736`): `getStatusBadge('active')` falls back to neutral gray.
- **`FE-16`** (`components.tsx`, `CrmUI.tsx`, `WorkUI.tsx`, `AutomationUI.tsx`, `AdminArea.tsx`, `WebhooksPage.tsx:23`, `SettingsPage.tsx:124`, `WorkspaceShell.tsx:274`, `admin-data.ts:64`, `DashboardPage.tsx:397`): Unused dead UI exports, duplicate `Webhook` interface, timer cleanup, `<details key>` remount, CSV prefix mismatch, misleading stage count label, 25 `oxlint` warnings.
- **`OPS-12`** (`cmd/updater/main.go:343-355,664,863,1019,1184,1203`, `deployment_handlers.go:42`): `sc.Err()` ignored, `latestVer` not checked with `safeNameRe`, mount check skipped on inspect error, `force` decode ignored, 30s vs 25s check timeout, `rolledBack` stays `true` if `git reset --keep` fails.
- **`OPS-13`** (`ci.yml`, `release.yml`, `Dockerfile`): Mutable `@v7` action tags, no `cmd/updater` build/release packaging or security scans, floating `node:24-alpine` / `alpine:3.20`, unused `/app/logs`.
- **`OPS-14`** (`docker-compose.yml:89-90`): Empty default `CRM_OWNER_EMAIL`/`CRM_OWNER_PASSWORD` with signup locked leaves fresh stack unloggable.
- **`DOC-03`** (`README.md`, `PRD.md`, `Implementaion_Plan.md`, `TORQ_CRM_GITHUB_RELEASE_SETUP_REPORT.md`, `docs/one-click-update.md`, `app.go:627`): Missing `CRM_ENCRYPTION_KEY`/updater refs, filename typo, phantom docs, stale report & comment.

### Informational (7)

- **`INFO-01`:** `activities`, `notes`, and `Customer 360` are unimplemented above the DB schema/model.
- **`INFO-02`:** `emails_fts`/`workflows_fts` maintained but unused; `00004` standalone FTS5 comment mismatch; `leads.qualification` unindexed; archived rows retained in FTS5; `total` capped at 300; unnormalized cross-entity BM25; `fuzz_test.go` discards errors.
- **`INFO-03`:** 20/40 Go packages (including 12 core CRM service packages) have no test files; `web/` has no test runner.
- **`INFO-04`:** Triple `ServeMux` pattern lookup per protected request, duplicate `remotePeerIP`/shutdown helpers, and dead helper code (`ServeStatic` prefix, empty `Server.Shutdown`, unused `SecurityHeadersMiddleware`, `SSRFProtectionMiddleware`, `SafeError`, `Log.LevelVar`, `var _ = time.Now`).
- **`INFO-05`:** `AuditMiddleware` writes synchronously post-response (2s SQLite write lock window), `auditResponse` lacks `Flusher`/`Hijacker`, generic `"post"` audit action names.
- **`INFO-06`:** `MemoryTracker` slice churn (2× backing growth), `goose` package-global state, OAuth discovery advertised in `WWW-Authenticate` when disabled, `OwnerBootstrap` continues on error, unthrottled `ForceGC`, dev-only `cmd/imapstub`.
- **`INFO-07`:** `sqlc` documented in guides/plans but absent from repo (hand-written SQL used).

---

## 20. Recommended Remediation Priorities

1. **Immediate (data safety / security / live UX):** `DB-01` (BackupImport pre-check), `FE-01` (`useToastActions` memoization), `SEC-01` (Gmail OAuth browser cookie binding), `API-01` (`MailHandler.handleError`), `MCP-01` (calendar API-key `OrganizerID`), `OPS-01` (rollback `git reset --keep` order).
2. **Pre-release / production hardening:** `OPS-03` (K8s secrets & startup hex validation), `OPS-04` (`nginx` Compose profile), `OPS-05`–`OPS-08` (updater log churn, race, `.env` redaction, Caddy status), `BE-01`–`BE-03` (metrics route label, error redaction, panic handler), `SEC-02` (`requireOperator`), `DB-02` (`BEGIN IMMEDIATE` / writer pool), `DB-04` (`00016` collision check).
3. **Functional accuracy & API/MCP parity:** `API-03`–`API-11` (OpenAPI sync, lead convert/PATCH, deal `StageMeta`/currency, CSV dedupe/errors, multi-currency dashboard `DB-07`+`API-08`, SSRF allowlist `API-09`, admin stubs `API-10`), `MCP-02`, `FE-02`–`FE-08`.
4. **Cleanup & documentation:** Implement or explicitly disable `API-02` (workflows/integrations), decide on `activities`/`Customer 360`, fix/retire `scripts/release.sh` (`OPS-02`), align `LICENSE:148` (`DOC-01`), update `docs/*.md` (`DOC-02`/`DOC-03`), add unit tests for the 12 untested CRM services and fix `fuzz_test.go`.

---

## 21. Unverified Areas (`NOT VERIFIED — REASON`)

- **Local `-race` execution:** `NOT VERIFIED — gcc not installed locally (CGO_ENABLED=0); Linux CI run 52779792639 passed with -race.`
- **Go dependency CVEs:** `NOT VERIFIED — govulncheck not installed locally.`
- **Runtime performance / memory targets (<250 / <400 / <500 MiB):** `NOT VERIFIED — no live load/benchmark execution performed in this read-only audit.`
- **Live browser visual/a11y/responsive QA:** `NOT VERIFIED — no browser runtime session run in this audit pass.`
- **Live VPS, Docker Compose, Caddy, systemd, Kubernetes, and Gmail OAuth consent round-trip:** `NOT VERIFIED — external infrastructure and Google OAuth credentials not accessed.`
- **External URLs / GitHub repo settings (branch protection, Private Vulnerability Reporting):** `NOT VERIFIED — out of local read-only scope.`
- **FTS5 edge cases (`""""""*`, NUL bytes):** `NOT VERIFIED — runtime execution avoided to stay strictly read-only.`
- **Full line-by-line review of `HomePage.tsx` (lines 301–1699), individual `docs/*-ui.md` files, and non-core repo test files:** `NOT VERIFIED — sampled/scanned via search and outline only.`

---

## 22. Overall Technical Assessment

TORQ CRM has a **solid, well-hardened core**: clean Go package boundaries, genuine REST/MCP service sharing across 89/92 tools, thoughtful security controls (Argon2id, sealed secrets, SSRF/DNS-rebinding guards, `os.OpenRoot`, sandboxed email previews, CSRF, operator fail-closed gates, zero SQL injection), and green CI.

It is **close to production-ready for single-owner self-hosting** once the top 6 defects (`DB-01`, `FE-01`, `SEC-01`, `API-01`, `MCP-01`, `OPS-01`) and deployment/updater polish items (`OPS-03`–`OPS-08`, `BE-01`–`BE-03`, `DB-02`, `DB-07`) are resolved. However, **workflows execution, integration sync/testing, `activities`/`notes`, and `Customer 360` are incomplete/stubbed**, and **written guides (`docs/*.md`), Kubernetes manifests, and `scripts/release.sh` lag significantly behind the actual code**. Fixing the High items and syncing documentation/OpenAPI will bring the implementation, UX, and operational story cleanly into alignment.
