# TORQ CRM — Complete End-to-End Technical Audit & Review

- **Repository:** `https://github.com/Siddu-lingampelli/agent-crm`
- **Audited Ref:** `master` @ `e2fc01a` (`e2fc01a5b0437ebbef94d854e17cb52a536802b4`)
- **Audit Date:** 2026-12-31
- **Mode:** Strictly read-only audit (zero source, config, test, dependency, or database modifications; zero commits or pushes). Note: `TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md` was already marked deleted (` D`) in the working tree before this audit started and is replaced by this newly generated report.

## Findings Summary

| Severity | Actual findings |
|---|---:|
| Critical | 0 |
| High | 12 |
| Medium | 45 |
| Low | 31 |
| Informational | 7 |
| **Total** | **95** |

---

## 1. Executive Summary

TORQ CRM is a self-hosted, agent-first CRM built with a Go `1.27.5` backend, pure-Go SQLite (`modernc.org/sqlite v1.60.1`) with WAL and FTS5, embedded Goose migrations (`goose/v3 v3.29.0`), a React `19.3.1` + TypeScript `7.0.2` + Vite `8.3.6` frontend, Streamable HTTP MCP (`go-sdk v1.8.0`, 92 registered tools), OAuth 2.1 + PKCE, and a host-side systemd updater (`cmd/updater`).

All automated checks passed on `e2fc01a`: `go vet ./...`, all 3 Go builds (`cmd/crm`, `cmd/updater`, `cmd/imapstub`), `go test -count=1 ./...` (20/20 tested packages pass; 20 packages have no test files), `tsc -b --noEmit`, `oxlint` (0 errors, 24 warnings), `vite build` (2.41s), `npm audit` (0 vulnerabilities), 11/11 YAML parses, and Linux GitHub Actions CI run `52915974962` (including `go test -race`).

**No Critical defects** were found. The core security baseline is solid: Argon2id password hashing, SHA-256 session/token storage, strict CSRF + `http.NewCrossOriginProtection()`, SSRF-safe pinned-IP outbound dialing with TLS 1.2+, AES-256-GCM credential sealing, operator allowlisting, and parameterized SQL throughout.

However, **12 High-severity findings** require remediation before relying on all advertised flows in production:

1. **Credential exfiltration via IMAP host swap (`SEC-01`):** `mail.Service.UpdateConnection` lets an `integrations:write` actor change `imap_host` without re-entering credentials, sending the stored password or OAuth token to an attacker-controlled TLS host.
2. **Broken MCP OAuth connect (`MCP-01`):** `mail.oauth.connect` returns an `authorization_url` without setting the `mail_oauth_state` cookie that `MailHandler.OAuthCallback` requires (regression from cookie-binding `SEC-01` on REST only).
3. **Unimplemented automation/delivery paths (`API-01`, `API-02`, `API-03`):** Workflow steps beyond `delay` (and all automatic triggers) return `ErrNotConfigured`; outgoing webhooks never dispatch on CRM events; `email.Service.Approve` marks emails `queued` without enqueuing delivery.
4. **Database & import/export integrity (`DB-01`, `DB-02`):** Mixed timestamp encodings break `CreatedFrom` range comparisons and sorting; `BackupImport`/`ImportCSV` lack `http.MaxBytesReader`, `ImportCSV` is non-transactional and silently coerces invalid cells, and `ExportCSV` silently truncates at 100,000 rows.
5. **Frontend functional bugs (`FE-01`–`FE-04`):** `AgentConsolePage` reconnects on every tool click and Disconnect; `ToastContainer` renders behind native `<dialog>.showModal()` backdrops; `ComposeEditor` discards edits after half-failed `approve -> send`; `InboundReader` top-toolbar `Reply` keeps stale Forward draft/approved IDs.
6. **Kubernetes manifest break (`OPS-01`):** `k8s/kustomization.yaml` copies literal `"${VERSION}"` into `Deployment.metadata.labels.version` (invalid K8s label) and overrides `-ldflags`.

---

## 2. Repository Overview

- **Git state before audit:**
  - Branch: `master`
  - HEAD: `e2fc01a fix(updater,web): pin rollback tag before build and wrap toast errors`
  - Status: ` D TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md` (594 deletions, no other modified or untracked files)
  - Tags / GitHub Releases: `0` tags, `0` releases
- **Directory structure:**
  - `cmd/`: `crm`, `updater` (with `main_test.go`), `imapstub` (dev TLS IMAP fixture)
  - `db/migrations/`: `00001_init.sql` through `00017_audit_indexes.sql` + `migrations.go` (embedded)
  - `internal/`: `app`, `auth`, `config`, `db`, `httpserver`, `jobs`, `jsonutil`, `logging`, `mcp`, `memtrack`, `metrics`, `model`, `oauthscopes`, `permissions`, `processmetrics`, `repository`, `security`, `service/` (17 packages), `uuid`
  - `web/`: React/TypeScript SPA (`web/src/`: 69 files across pages, UI kits, CSS, data modules)
  - `api/openapi/openapi.yaml`: OpenAPI 3.x specification
  - `deploy/`, `k8s/`, `monitoring/`, `nginx/`, `scripts/`: systemd updater, Kubernetes/Kustomize, Prometheus/Grafana/Loki/Promtail, Nginx, `release.sh`
  - `.github/`: `release.yml`, `workflows/ci.yml`, `workflows/release.yml`
  - `docs/`: UI guides, `one-click-update.md`, `security-review-2026-11-10.md`, legacy guides (`admin-guide.md`, `api-docs.md`, `developer-guide.md`, `user-guide.md`)
  - Local gitignored artifacts present: `bin/` (`crm-linux-amd64`, `crm.exe`, `torq-updater-linux-amd64`), `data/` (`crm.db`, `-shm`, `-wal`; never opened during audit).

---

## 3. Actual Technology Stack

| Component | Documented (Legacy Docs) | Actually Implemented (`HEAD e2fc01a`) |
|---|---|---|
| Backend runtime | Go `1.23` (`PRD.md`) | Go `1.27.5` (`go.mod`, `Dockerfile`, CI) |
| Database driver | `modernc.org/sqlite` | `modernc.org/sqlite v1.60.1` (`CGO_ENABLED=0`) |
| Query layer | `sqlc` (`Implementaion_Plan.md`, `developer-guide.md`) | **Hand-written SQL** on `database/sql` (`sqlc` absent) |
| Migrations | Goose | `github.com/pressly/goose/v3 v3.29.0` (embedded, `00001`–`00017`) |
| Search | SQLite FTS5 external-content | 8 standalone/external-content FTS5 tables (6 queried; 2 dead) |
| MCP server | Streamable HTTP | `github.com/modelcontextprotocol/go-sdk v1.8.0` (`Stateless: true, JSONResponse: true`) |
| Mail protocols | IMAP / SMTP / OAuth | `github.com/emersion/go-imap v1.2.1`, `go-message`, `go-sasl`, custom `net/smtp`, Google OAuth PKCE |
| Frontend | React + TS, Vite 5, Zustand/Zod/axios | React `19.3.1`, TypeScript `~7.0.2`, Vite `8.3.6` (reported as `v8.4.6` at runtime), React Router `7.18.5`, Tailwind `3.4.19`, `lucide-react`, `animejs`, native `fetch` |
| Static serving | `//go:embed` | Disk `web/dist` via `srv.ServeStatic("/", "web/dist")` using `os.OpenRoot` |
| Self-hosted updater | N/A in legacy PRD | `cmd/updater` host systemd daemon + `deploy/torq-updater.service` |
| Version | Mixed (`v1.0.0`, `v1.2.0`, `0.0.0`) | Consistent `0.1.0` across `config.go`, `mcp/server.go`, `openapi.yaml`, `web/package.json` |

---

## 4. Architecture Assessment

- **Strengths:** Clean modular monolith (`cmd/crm` → `internal/app` → `httpserver`/`mcp` → `service` → `repository` → `db`). Zero circular dependencies. Single-binary pure-Go deployment fits self-hosted SQLite constraints. `89/92` MCP tools share the exact same `internal/service/*` methods as REST handlers. Host-side `torq-updater` keeps Docker socket out of the `crm` container.
- **Architectural weaknesses:**
  1. **Direct repository bypasses:** `internal/app/pipelines.go` and MCP `pipelines.*` call `pipelineRepo` directly (no pipelines service). `internal/httpserver/admin_handlers.go` bypasses `internal/service/admin` (which is wired only to MCP). `auth_handlers.go`, `account_handlers.go`, and `oauth_handlers.go:resolveSessionActor` query `users` directly.
  2. **Single-layer multi-tenancy:** Tenant checks mostly live in services rather than repository SQL predicates (`DB-04`).
  3. **Direct `os.Getenv` inside services:** `mail/oauth.go`, `email/service.go`, and `integrations/service.go` read env vars directly instead of using parsed `config.Config`, causing config drift (`BE-06`, `BE-12`, `API-08`).
  4. **In-memory state for single-node coordination:** OAuth consents, mail PKCE verifiers, rate limiters, and `connLocks` are process-local (`SEC-07`, `INFO-04`).
  5. **Incomplete eventing layer:** No internal domain event bus/outbox feeds webhooks (`API-02`) or workflow triggers (`API-01`).

---

## 5. Go Backend Review

- **Initialization & lifecycle (`cmd/crm/main.go`, `internal/app/app.go`):** `GOMEMLIMIT` defaults to `128MiB` locally (`400MiB` in Docker/K8s). Startup validates config, reads/creates local `credentials.key`, validates 32-byte hex `CRM_ENCRYPTION_KEY`, opens SQLite with WAL/`_txlock=immediate`/`foreign_keys=1`, runs embedded Goose migrations + FTS trigger setup, runs optional owner bootstrap, starts `jobs.Pool`, `memtrack`, `mailSvc` (60s poller), `releaseFeed` (30m poller), MCP, OAuth, and HTTP server. Shutdown cancels root context and stops workers, `jobs.Pool`, `srv.Close()`, and `db.Close()` (`WAL TRUNCATE`).
- **Concurrency & lifecycle gaps:** `MailHandler.SyncNow` spawns an untracked `context.Background()` goroutine (`BE-02`); `jobs.Pool.Shutdown` returns after a 2s grace timeout while workers may still touch closing DB (`BE-02`); `RefreshAccessToken` performs unlocked full-row `UpdateConnection` (`BE-01`); canceled contexts leave emails/workflow executions stuck in `sending`/`queued`/`running` (`BE-03`).
- **HTTP/middleware gaps:** Method-qualified routes return `404` instead of `405` on method mismatch (`BE-05`); `RecoverMiddleware` is nested inside a second `defer recover()` in `publicMiddleware` (`INFO-04`); `DeploymentHandler.Update` swallows decode errors (`BE-10`); `ReleaseFeed.Refresh` caps responses at 512 KiB and slices UTF-8 mid-rune (`BE-09`).
- **Verified working:** `db.Open` URI escaping and PRAGMA checks, `AuditMiddleware` (`context.WithoutCancel`, 64 KiB create-body capture, `r.PathValue`), `metrics.Registry` 512-key cardinality cap, `processmetrics` Linux/Windows ABI parsing, `uuid`, `jobs.Pool` panic recovery, `ReleaseFeed` ETag + `WaitGroup` lifecycle, `imapstub` dev server.

---

## 6. CRM Business Functionality Review

| Feature | Status | Notes |
|---|---|---|
| Companies CRUD + CSV | Working | Validation + soft archive; CSV caveats (`DB-02`); no dedupe on create |
| Contacts CRUD + CSV | Working | `FindDuplicate` unused on create; no status enum validation |
| Leads CRUD + Convert + CSV | Partial | Atomic TX conversion works; `Create` permits `status:"converted"`; `Convert` defaults omitted `amount` to `0` and omits created contact/deal IDs (`API-06`) |
| Deals CRUD + CSV | Partial | Empty `pipeline_id`/`stage_id` hits 500 FK (`API-04`); `Update` skips currency uppercasing (`API-11`); `Summary`/`MoveStage` unexposed |
| Pipelines & Stages | Partial | Read-only REST `GET /api/v1/pipelines`; `pipelines.create` MCP-only; no service layer (`MCP-07`) |
| Tasks CRUD + Complete + CSV | Working | Soft archive + completion + workspace refs; `created_by` ignored in CSV |
| Projects CRUD + CSV | Working | Full CRUD, filtering, server-side sorting |
| Calendar CRUD + CSV | Partial | `UpdateInput` omits `related_type`/`related_id` (`API-12`) |
| Global Search (FTS5) | Working | 6 entities, per-entity scope checks; ranking/total/stale-archive caveats (`DB-05`) |
| Dashboard Metrics & Insights | Partial | SQL aggregates by currency; `recent_activity` always `[]`; `color` always `""`; top KPIs omit `currency` (`API-11`) |
| Outbound Emails + Templates | Partial | `Approve` leaves status `queued` with no enqueue/poller (`API-03`); templates do no variable interpolation |
| Mail Inbox (IMAP/OAuth) + Tracking | Partial | Sync/OAuth/tracking work; `UpdateConnection` host-swap risk (`SEC-01`); `UpdateInboundFlags` skips ref check (`API-07`); trailing slash `CRM_PUBLIC_URL` bug (`BE-04`) |
| Outgoing Webhooks | Partial | CRUD + SSRF-safe HMAC test work; never dispatched on CRM events (`API-02`) |
| Integrations | Stub / Partial | CRUD + sealed creds + log reads work; `Sync`/`Test` always return `501 ErrNotConfigured` (`API-08`) |
| Workflows / Automation | Stub / Partial | CRUD + execution rows work; 8/9 step types return `ErrNotConfigured`; no automatic triggers (`API-01`) |
| Standalone Notes & Activities | Unimplemented | Tables exist in `00002_core_schema.sql:191-218`; no model/repo/service/API |
| Customer 360 / Attachments / Saved Views | Unimplemented | No Customer 360 anywhere; `attachments`/`saved_views` schema-only (`INFO-01`) |
| Admin / Backup / Deployment / Releases | Partial | Health, audit, agents, backup, updater proxy, releases work; `admin/workflows`, `admin/integrations`, CPU/disk/net metrics are stubs (`API-05`) |
| MCP + OAuth 2.1 | Working | 92 MCP tools; OAuth 2.1 PKCE working; `mail.oauth.connect` broken (`MCP-01`) |

---

## 7. REST API and OpenAPI Review

- **Path coverage:** 100% of routes registered in `internal/app/app.go:477-688` exist in `api/openapi/openapi.yaml`; 0 orphaned OpenAPI paths. Auth schemes (`sessionCookie` default, `bearerAuth` on `/mcp` and `/api/v1/mcp`) match code.
- **Confirmed discrepancies (`API-09`):**

| Endpoint / Component | Code Behavior | OpenAPI Spec |
|---|---|---|
| `components/parameters/Order` | `NormalizeOrder` defaults `"asc"` | `default: desc` (L829) |
| `POST /api/v1/deals/create` | `pipeline_id`/`stage_id` `omitempty` (500 FK if empty) | `required: [name, pipeline_id, stage_id]` (L1120) |
| `POST /api/v1/tasks/create` | `CreatedBy` tagged `json:"-"` | Lists `created_by` (L1185) |
| `DELETE /api/v1/mcp/clients/{id}` | Returns `200 {"deleted":true}` | `204` (L707) |
| `DELETE /api/v1/mcp/tokens/{hash}` | Returns `200 {"deleted":bool,"revoked":true}` | `204` (L709), omits `?action=delete` |
| `GET /api/v1/deals` | Supports `company_id`, `category`, `close_from`, `close_before`, `inactive_before` | Omitted |
| `GET /api/v1/tasks` | Supports `active_only`, `due_after`, `unscheduled`, `due_before`, `due_on` | Omitted |
| `GET /api/v1/projects` | Supports `priority` | Omitted |
| `GET /api/v1/status` | `RequireAdminRead` (`401`/`403`) | Only `200` |
| `PATCH /api/v1/leads/{id}` | Returns `409` on converted status change | Only `200`/`404` |
| `POST /api/v1/leads/{id}/convert` | Takes `LeadConvertInput`; `400`/`403`/`404`/`409` | No `requestBody`, only `200`/`409` |
| `POST /api/v1/mail/sync` | Returns `409 sync_in_progress` | Only `200` |
| `GET /api/v1/admin/deployment/status` | Supports `since`, `summary`; `502` | Only `200`/`403` |
| `POST /api/v1/admin/deployment/{check,update}` | `409`/`502` responses | Missing `409`/`502` |
| `GET /t/c/{token}` | Requires `?u=`, returns `400` on invalid target | Only `302` |
| `GET/POST /mcp`, `/api/v1/mcp` | `HandleFunc` registers all methods | Only `post` |
| `POST /oauth/revoke`, `GET/POST /oauth/authorize` | `401`, `302` to `/login`, `400`/`403` | Omitted |
| `GET /api/v1/workflow-executions` | Bare JSON array (`null` when empty) | Undocumented schema |
| `POST /api/v1/admin/settings/password` | `409`/`429` | Only `200`/`400` |
| Level 7 / Admin / Mail / OAuth routes | Full params, schemas, error codes | One-line summaries only |

---

## 8. MCP Server and AI Agent Integration Review

- **Transport & auth:** `/mcp` and `/api/v1/mcp` run `go-sdk v1.8.0` `StreamableHTTPHandler` (`Stateless: true, JSONResponse: true`), accepting `POST` with `Content-Type: application/json` and `Accept` containing both `application/json` and `text/event-stream`. Bearer auth accepts OAuth HS256 JWTs or opaque API keys; cookie auth retains CSRF protection. Unauthenticated requests receive RFC 9728 `WWW-Authenticate` `401`.
- **Tool inventory (92 registered; 55 mutating, 37 read-only; 1:1 match with `knownMCPToolNames` and `mutatingMCPTools`):**

| Group | Count | Tools | Shared Service / Notes |
|---|---:|---|---|
| Companies | 5 | `list`, `get`, `create`, `update`, `archive` | `companySvc` (`list` omits `is_client`) |
| Contacts | 5 | `list`, `get`, `create`, `update`, `archive` | `contactSvc` (`list` omits `company_id`, `sort`, `order`) |
| Leads | 6 | `list`, `get`, `create`, `update`, `archive`, `convert` | `leadSvc` (`convert` checks entity write scopes) |
| Deals | 5 | `list`, `get`, `create`, `update`, `archive` | `dealSvc` (full `list` parity; `Create` ignores `StageMeta` err) |
| Tasks | 6 | `list`, `get`, `create`, `update`, `archive`, `complete` | `taskSvc` (`list` omits 11 filters/sort) |
| Projects | 5 | `list`, `get`, `create`, `update`, `archive` | `projectSvc` (`list` omits 5 filters/sort) |
| Search | 1 | `search.global` | `searchSvc` (no `search:read`, omits `entities`, drops `total`) |
| Emails & Templates | 14 | `emails.{list,get,create,update,delete,approve,send,retry}`, `emails.templates.{list,get,create,update,delete,apply}` | `emailSvc` (`approve` user-only; `retry` returns `result`; empty templates `null`) |
| Mail & Inbox | 12 | `mail.connections.{list,create,update,delete,test}`, `mail.sync`, `mail.oauth.{providers,connect}`, `inbox.{list,get,mark}`, `emails.tracking` | `mailSvc` (**`mail.oauth.connect` broken: `MCP-01`**) |
| Calendar | 5 | `calendar_events.{list,get,create,update,delete}` | `calendarSvc` (`delete` soft-archives) |
| Workflows | 8 | `workflows.{list,get,create,update,delete,execute}`, `workflows.executions.{list,get}` | `workflowSvc` (no 64 KiB cap: `MCP-02`; 8/9 steps stubbed) |
| Integrations | 6 | `integrations.{list,get,create,update,delete,sync}` | `integrationSvc` (fake `total`: `MCP-04`; `sync` always fails) |
| Webhooks | 6 | `webhooks.{list,get,create,update,delete,test}` | `webhookSvc` (fake `total`: `MCP-04`) |
| Admin | 5 | `admin.{audit_logs.list,settings.get,settings.set,schema.get,stats.get}` | `adminSvc` (`requireOperator`, user-only, blocks `mail_oauth`) |
| Pipelines | 3 | `pipelines.{list,create,stages}` | `pipelineRepo` directly (`MCP-07`) |

- **Key MCP issues:** `MCP-01` (High: `mail.oauth.connect` broken), `MCP-02` (`workflows.execute` bypasses 64 KiB cap), `MCP-03` (raw internal errors exposed verbatim because `go-sdk` `toolForErr` ignores `res` when `err != nil`), `MCP-04` (fake `total` and `null` slices), `MCP-05` (audit attribution gaps + `remotePeerIP` ignoring `TrustedProxies`), `MCP-06`–`MCP-08` (minor parity/descriptions).

---

## 9. Authentication and Authorization Review

- **Verified working:**
  - Owner passwords hashed with Argon2id (`64 MiB, t=1, p=4`, 16B salt, 32B key, `subtle.ConstantTimeCompare`), concurrency capped at 2 slots, dummy check for unknown email.
  - 32-byte CSPRNG session tokens stored SHA-256-hashed; `HttpOnly`, `SameSite=Lax`, `Secure` enforced outside local envs.
  - `SessionMiddleware` allows Bearer auth exclusively on `/mcp` and `/api/v1/mcp`.
  - Admin REST routes and MCP `admin.*` enforce `CRM_SECURITY_ADMIN_EMAILS` allowlist (fail-closed when `userCount > 1`); MCP `admin.*` and `emails.approve` reject `ActorType != "user"`.
  - API-key scopes intersect with parent agent scopes on every call (`ValidateApiKey`).
  - `OAuthHandler.Authorize` binds a 32-byte `oauth_consent` cookie to the hidden form token, ignores tampered POST fields, enforces `S256` PKCE, exact `redirect_uri`, loopback-only HTTP redirects, and forbids `admin:read`/`admin:write` registration.
  - Atomic single-use `ConsumeAuthorizationCode` and `ConsumeRefreshToken`; confidential client secret verified with `hmac.Equal`.
- **Gaps:** `SEC-02` (no `family_id` replay revocation), `SEC-03` (`ChangePassword` leaves pending auth codes valid; `/oauth/revoke` only revokes presented hash), `SEC-04` (`allowOAuthToken` rate-limit reset on refresh), `SEC-06` (IP-independent email throttle + shared `"overflow"` bucket), `SEC-07` (in-memory consent/PKCE maps), `SEC-11` (non-key `agents.Service` mutations skip `ActorType == "user"` check).

---

## 10. Database and Data Integrity Review

- **Schema:** 38 regular tables (+ `goose_db_version`), 8 FTS5 virtual tables, 24 triggers after migrations `00001`–`00017`.
- **Runtime settings:** `MaxOpenConns=4`, `MaxIdleConns=2`, `BusyTimeout=5s`, `WAL`, `_txlock=immediate`, `foreign_keys=1`, `synchronous=NORMAL`, `temp_store=MEMORY`, `cache_size=-4000`, `page_size=4096`, `mmap_size=64MiB`.
- **Verified working:** Zero SQL injection risks (parameterized queries, allowlisted sorts, quoted identifiers in backup SQL), atomic `LeadRepository.ConvertWithRelations` under `BEGIN IMMEDIATE`, `BackupDownload` via `VACUUM INTO ?`, `BackupImport` dedicated single-conn handle with `trusted_schema(OFF)` + `integrity_check` + `pragma_table_list` allowlist + user-ID rewrite, atomic `ConsumeOAuthState`/`RecordEvent` (10k cap), transactional auth bootstrap/password change.
- **Gaps:** `DB-01` (timestamp encoding mismatch), `DB-02` (import/export limits/transactions/truncation), `DB-03` (partial `BackupImport` FK cascade order + missing 5 tables + unchecked polymorphic links), `DB-04` (missing `workspace_id`/`archived_at IS NULL`/ignored `RowsAffected`), `DB-05` (FTS5 caveats), `DB-06` (missing FKs, `ws_default` orphan, `00016` duplicate-email hazard, incomplete `Down`s), `DB-07` (`integrationFilters` unescaped `LIKE`), `DB-08` (non-tx `AgentRepository.Delete`), `DB-09` (redundant/missing/expression-defeated indexes), `DB-10` (hygiene).

---

## 11. Frontend Review

- **Checks:** `tsc -b --noEmit` PASS (0 errors); `oxlint` PASS (0 errors, 24 warnings: 3 `eslint(no-unused-vars)`, 4 `react(only-export-components)`, 17 `react(set-state-in-effect)`); `vite build` PASS (`2.41s`, 2,180 modules).
- **Verified working:** CSRF headers attached on non-safe methods (`api.ts`, `mcp-console.ts`, `McpConnectionsPage.tsx`, `SettingsPage.tsx`); `safeInternalPath` open-redirect guards; `safeHttpUrl`/`safeHttpURL` protocol checks; zero `dangerouslySetInnerHTML`/`innerHTML`/`eval`/`new Function`; email HTML sandboxed in `<iframe sandbox="" referrerPolicy="no-referrer">` with strict CSP; global 401 redirect; `RouteError` boundary; `SystemPage` hidden-tab poll pause & 503 payload handling; `WorkspaceShell` keyboard-trapped search dialog; `HomePage` `inert` + arrow-key tabs; `index.css` toast wrapping fix (`e2fc01a`).
- **Key bugs:** `FE-01` (`AgentConsolePage` auto-reconnect loop on tool select / Disconnect), `FE-02` (toasts hidden behind native `<dialog>` top layer), `FE-03` (`ComposeEditor` discards edits after partial `approve -> send`), `FE-04` (`InboundReader` toolbar `Reply` keeps stale Forward draft), `FE-05` (invisible import success), `FE-06`–`FE-17` (page-only sorting, custom/inactive select loss, inbox `video` page-only filter, null-unsafe `items`, unclamped pagination, `KanbanBoard` empty option, `DeploymentPage` poll race, `ToastContext` double-subtract, dropped `AbortSignal`, hidden sign-out error, CSV cancel ref, contrast failure), `FE-18`–`FE-21` (validation/trim, abort/debounce, UX/a11y polish, dead code/CSS `!important`).
- **Route status:** All 26 routes resolve cleanly; `/administration` → `/admin`, `/activity` → `/audit`; no dedicated record-detail or Customer 360 routes exist.

---

## 12. Search Review

- **Path (`Workflow F`):** `WorkspaceShell.tsx` (`Ctrl+K` `<dialog>`, 220ms debounce, stale guard) → `GET /api/v1/search?q=&limit=8` → `SearchHandler.Search` (validates `entities` allowlist) → `search.Service.Search` (per-entity `<entity>:read` scope, trusts `actor.WorkspaceID`, strips `\x00` and quote-only tokens, wraps terms as `"..."*` with `AND`) → 6 FTS5 `MATCH` queries joined to base tables with `workspace_id = ? AND archived_at IS NULL` → UI navigates to `/{entity}?record={id}` handled by `useRecordRoute`.
- **Confirmed limitations (`DB-05`, `MCP-06`):** Cross-table raw `-bm25()` scores are not comparable; `total` is capped at `6 * limit`; archived rows remain in `fts_*` indefinitely; `emails_fts` and `workflows_fts` maintain 6 triggers without any query caller; `SearchHandler` resets `limit > 50` to `10` instead of clamping to `50`; punctuation-only tokens (e.g., `"-"`) may zero out `AND` matches; `00004` comment mislabels standalone FTS5 tables as external-content.

---

## 13. Security Review

- **Confirmed attack paths:**
  - `SEC-01` (**High**): `integrations:write` actor calls `PATCH /api/v1/mail/connections/{id}` with attacker `imap_host` (public IP, valid TLS cert) and empty `password`, then triggers `test` or waits 60s poll → CRM sends stored IMAP password (`LOGIN`) or OAuth bearer token (`OAUTHBEARER`) to attacker host.
  - `SEC-02`–`SEC-04`, `SEC-06`, `SEC-07` (**Medium/Low**): OAuth replay containment gap, password-change pending-code survival, per-token rate-limit reset on refresh, IP-independent email lockout + shared overflow bucket, in-memory consent/PKCE map eviction.
  - `SEC-05` (**Medium**): `logging.Redact` regex misses `access_token=`, `refresh_token=`, `client_secret=`, `id_token=`, bare `enc:v1:...`, and JWTs inside error strings written to logs / `mcp_tool_calls.error`.
  - `DB-02` (**High**): Unbounded multipart upload streams in `BackupImport` and `ImportCSV` allow disk exhaustion before `ParseMultipartForm` rejects or finishes.
  - `OPS-05` / `OPS-09` (**Medium**): `cmd/updater` allows binding `0.0.0.0:9099` without TLS; K8s `CRM_TRUSTED_PROXIES` spans all RFC 1918 space (`X-Forwarded-For` spoofing by adjacent pods).
- **Verified controls:** Zero SQL injection, zero frontend XSS sinks, `http.NewCrossOriginProtection()` + constant-time double-submit CSRF, strict CORS validation, pinned-IP SSRF blocker (TLS 1.2+, STARTTLS before creds), AES-256-GCM sealing, strict `TrackClick` target allowlist, `os.OpenRoot` static serving, `ExportCSV` formula neutralization, `nosniff`/`DENY`/CSP/HSTS headers, `mail_oauth_state` cookie binding (REST flow), constant-time Bearer token check on `cmd/updater`.

---

## 14. Performance and Resource Usage

- **Measured frontend bundle (`vite build`):**
  - Entry JS: `index-BzhixEvI.js` — `375.72 kB` (`118.22 kB` gzip)
  - Entry CSS: `index-JOC1iowq.css` — `141.37 kB` (`25.70 kB` gzip)
  - Largest lazy JS chunks: `HomePage` `103.46 kB` (`33.44 kB` gzip), `AgentConsolePage` `31.46 kB`, `MailInboxPage` `27.08 kB`, `McpConnectionsPage` `25.98 kB`, `LeadsPage` `25.67 kB`, `DealsPage` `22.32 kB`
  - Largest lazy CSS chunks: `HomePage` `50.01 kB`, `CalendarPage` `44.35 kB`, `AutomationUI` `41.54 kB`, `Crm` `37.57 kB`
- **Backend / memory targets (`<250 MiB` normal / `<400 MiB` heavy / `<500 MiB` ceiling):** `NOT VERIFIED — RUNTIME PROFILING NOT PERFORMED` (strictly read-only audit; `INFO-06`). Static observations: `GOMEMLIMIT=400MiB` in Docker/K8s (`128MiB` local default), `MaxOpenConns=4`, `runtime.ReadMemStats` runs on every `/metrics` scrape and 5s `memtrack` tick (`INFO-05`), `memtrack.sample` slice shift reallocates every ~1,000 samples (`BE-11`), `connLocks` entries never pruned (`INFO-04`), un-debounced CRM keystroke fetches (`FE-19`), dropped `AbortSignal` (`FE-14`).

---

## 15. Deployment and Self-Hosting Review

- **Hardened & working:** 3-stage `Dockerfile` (non-root `crm` UID/GID 1000, read-only root/assets, writable `/app/data`, `GOMEMLIMIT=400MiB`), `docker-compose.yml` (`read_only: true`, `cap_drop: ALL`, `no-new-privileges:true`, `127.0.0.1:8080:8080`, `:?` fail-fast required env vars, `512M` limit, `nginx` gated behind `--profile nginx`), `cmd/updater` (`saveRollbackTag` before `git merge` and `docker compose build` with verified `imageRef` fallback and preflight fail-fast, `git reset --keep` before rollback `up -d --no-deps`, blank build-log filtering, mount verification, mutex serialization), `k8s` (`replicas: 1`, `Recreate`, `automountServiceAccountToken: false`, non-root, read-only FS, probes), `nginx` (TLS 1.2/1.3, HSTS, exact `location = /metrics` 403), `ci.yml` / `release.yml` (least-privilege permissions, SemVer guard, `torq-updater` bundled, checksums), `LICENSE` (clean Apache 2.0, `deliberate and grossly negligent acts`).
- **Defects:** `OPS-01` (High: K8s Kustomize `${VERSION}` label break), `OPS-02` (Compose clobbers `-ldflags`), `OPS-03` (empty `crm-secrets` in shared manifest), `OPS-04` (`osRunner.Stream` 256 KiB / `sc.Err()` / `stdout` leak), `OPS-05` (`ListenAddr` validation / TLS), `OPS-06` (`torq-updater.service` root / `TimeoutStopSec=300` vs `20m`), `OPS-07` (unpinned images / broad Promtail mount / missing hardening), `OPS-08` (mutable `@v7` actions / no vuln scan in release), `OPS-09` (overbroad `CRM_TRUSTED_PROXIES` / K8s egress / `configuration-snippet`), `OPS-10` (`scripts/release.sh` defects & drift), `OPS-11`–`OPS-13` (monitoring, Nginx, updater edge cases).
- **Runtime VPS deployment:** `NOT VERIFIED — NO SSH ACCESS`. Remember `torq-updater` runs on the host outside Docker and must be rebuilt/restarted separately when `cmd/updater` changes.

---

## 16. Documentation Review

Verified discrepancies (`DOC-01`):
- `README.md:165`: says `docker compose up -d` starts CRM + Nginx (requires `--profile nginx`); lines `271-278` omit `cmd/updater/` and list migrations `00001–00016` (actual `00001–00017`).
- `monitoring/README.md:6`: cites job `crm` (Compose job is `crm-compose`).
- `docs/one-click-update.md:26`: says rollback tag saved "before restart" (now saved before `git merge` and `docker compose build`).
- `docs/automation-ui.md:19`: says test/logs endpoints don't exist (registered in `app.go:591-592`, though test/sync return `ErrNotConfigured`).
- `TORQ_CRM_GITHUB_RELEASE_SETUP_REPORT.md`: stale snapshot (references old `LICENSE`, `0.0.0`, `@v4/@v5`, missing `torq-updater` in CI).
- Legacy bannered docs (`docs/{admin,api,developer,user}-guide.md`), `PRD.md`, and `Implementaion_Plan.md` (typo in filename) still contain stale claims (`sqlc`, `//go:embed`, PWA/offline, Go `1.23`, Vite 5, HPA, CalDAV, SSO, RBAC, 2FA, SQLCipher, fake `yourorg/crm` URLs, nonexistent `/admin/sessions`, `/admin/gc`, `/auth/refresh`, `/contacts/{id}/activities`, nonexistent ops docs).

---

## 17. Testing and QA Review

| Check | Command / Target | Result | Notes |
|---|---|---|---|
| Go vet | `CGO_ENABLED=0 go vet ./...` | **PASS** (exit 0) | Local Go `1.27.5` |
| Go builds | `cmd/crm`, `cmd/updater`, `cmd/imapstub` | **PASS** (exit 0) | Built to `$env:TEMP` |
| Go unit/integration tests | `CGO_ENABLED=0 go test -count=1 ./...` | **PASS** (exit 0) | 20 packages pass; 20 `[no test files]` |
| Go race detector | GitHub Actions CI run `52915974962` (`e2fc01a`) | **PASS** | `Backend (Go)` 41s (Vet, Test `-race`, Build); local `gcc` unavailable |
| Frontend typecheck | `web/`: `npx tsc -b --noEmit` | **PASS** (exit 0) | 0 errors |
| Frontend lint | `web/`: `npx oxlint` | **PASS** (exit 0) | 0 errors, **24 warnings** (`3 no-unused-vars`, `4 only-export-components`, `17 set-state-in-effect`) |
| Frontend build | `web/`: `npx vite build --outDir $env:TEMP\torq-audit-dist` | **PASS** (exit 0) | 2.41s, 2,180 modules |
| Frontend CI | GitHub Actions CI run `52915974962` | **PASS** | `Frontend (Web)` 20s |
| Dependency audit | `npm --prefix web audit` (prod & all) | **PASS** (exit 0) | 0 vulnerabilities |
| YAML syntax | PyYAML `safe_load_all` on 11 files | **PASS** (11/11) | CI, release, OpenAPI, Compose, K8s, monitoring |
| Go vuln scan | `govulncheck` | **UNAVAILABLE** | Binary not installed on host |
| Frontend tests | `web/package.json` | **UNAVAILABLE** | No test runner/scripts configured |

**Untested Go packages (20/40):** `cmd/crm`, `cmd/imapstub`, `db/migrations`, `internal/model`, `internal/oauthscopes`, `internal/permissions`, `internal/service`, `service/{admin,agents,calendar,companies,contacts,dashboard,deals,integrations,leads,projects,tasks,workflows}`, `internal/uuid`.

---

## 18. End-to-End Workflow Verification

| Workflow | Status | Verified Path & Breakpoints |
|---|---|---|
| **A — Contact creation** | **Working (gaps)** | `ContactsPage` → `POST /api/v1/contacts/create` → `contacts.Service.Create` → `ContactRepository.Create` (`validateEntityReferences`) → SQLite → UI. Gaps: no dedupe/status enum, 4xx logged at `ERROR`, toasts hidden behind `<dialog>` (`FE-02`), no webhook event (`API-02`). |
| **B — Lead management & conversion** | **Partial** | `LeadsPage` → `leads.Service` → atomic `ConvertWithRelations` (`BEGIN IMMEDIATE`, `status <> 'converted'`). Gaps: `Create` allows `status:"converted"`, `amount` defaults `0`, currency not uppercased, created contact/deal IDs omitted (`API-06`). |
| **C — Deal management & pipeline** | **Partial** | `GET /api/v1/pipelines` (direct repo) → `deals.Service` → `DealRepository`. Gaps: empty `pipeline_id`/`stage_id` returns `500` FK error (`API-04`); `Update` skips currency uppercasing (`API-11`); `KanbanBoard` empty move (`FE-11`). |
| **D — Agent MCP interaction** | **Working (with broken tool)** | `POST /mcp` → Bearer API-key/OAuth JWT → `go-sdk` stateless Streamable HTTP → middleware (metrics/`mcp_tool_calls`/`audit_logs`) → shared service → SQLite. Breakpoints: **`mail.oauth.connect` broken (`MCP-01`)**, `workflows.execute` no 64 KiB cap (`MCP-02`), raw errors (`MCP-03`), fake `total`/`null` (`MCP-04`), `integrations.sync`/workflow steps stubbed. |
| **E — OAuth 2.1 + PKCE** | **Working (hardening gaps)** | RFC 9728 `401` → discovery → CSRF-protected `/oauth/register` → `/oauth/authorize` (cookie-bound consent, S256 PKCE) → `/oauth/token` (single-use code, HS256 JWT + opaque refresh) → `/mcp`. Gaps: no `family_id` replay revocation (`SEC-02`), password change leaves pending codes (`SEC-03`), rate limit resets on refresh (`SEC-04`). |
| **F — Global Search** | **Working (caveats)** | `Ctrl+K` `<dialog>` → `GET /api/v1/search` → `search.Service.Search` (per-entity scope + 6 FTS5 tables) → `useRecordRoute`. Caveats: cross-table `-bm25()`, capped `total`, stale archived rows, dead `emails_fts`/`workflows_fts` (`DB-05`). |
| **G — App lifecycle** | **Working (shutdown gaps)** | Config → `CRM_ENCRYPTION_KEY` → SQLite WAL/migrations/FTS triggers → workers (`jobs`, `memtrack`, `mailSvc`, `releaseFeed`) → HTTP/MCP → graceful `Shutdown`/`Close` (`WAL TRUNCATE`). Gaps: untracked `SyncNow` goroutine & post-timeout `jobs.Pool.Shutdown` (`BE-02`), stuck `sending`/`running` rows on cancel (`BE-03`). |

---

## 19. Confirmed Findings

Each entry gives ID, Severity, Confidence, Location, Evidence, Impact, and Recommended Improvement. (No root cause duplicated.)

### High (12)

| ID | Title | Conf. | Affected File / Function | Technical Evidence & Impact | Recommended Fix |
|---|---|---|---|---|---|
| `SEC-01` | `UpdateConnection` allows IMAP host swap with stored credentials | CONFIRMED | `internal/service/mail/service.go:303-370` (`UpdateConnection`) | Changes `c.IMAPHost` while keeping `PasswordSealed`/`OAuthSealed` when `in.Password == ""`. `integrations:write` actor can redirect `TestConnection`/poller to attacker TLS host and steal IMAP password or OAuth bearer token. | Require re-entering `password` when host/username changes on password mode; reject host changes on OAuth connections. |
| `MCP-01` | `mail.oauth.connect` broken end-to-end (missing state cookie) | CONFIRMED | `internal/mcp/tools.go:1218-1226`, `internal/httpserver/mail_handlers.go:406-452` | Calls `mailSvc.BeginConnect` without setting `mail_oauth_state` cookie required by `OAuthCallback`. Every MCP-initiated Gmail OAuth flow redirects with `Invalid or expired OAuth state`. | Remove tool or return a one-time CRM handoff URL that sets the cookie before redirecting to Google. |
| `API-01` | Workflow steps (8/9) & automatic triggers unimplemented | CONFIRMED | `internal/service/workflows/service.go:303-369`, `internal/app/app.go` | Only `delay` (<=30s) executes; all 6 actions, `condition`, `webhook`, `mcp_call` return `ErrNotConfigured`. Zero callers trigger `Execute` automatically. | Implement step executors & event/schedule dispatchers, or restrict accepted types and label UI/docs accordingly. |
| `API-02` | Outgoing webhooks never dispatched on CRM events | CONFIRMED | `internal/service/webhooks/service.go`, `internal/app/app.go:254` | Only `POST /api/v1/webhooks/{id}/test` sends HTTP requests; no domain service dispatches events. | Add internal event dispatcher/outbox hooked into domain mutations. |
| `API-03` | `email.Service.Approve` marks `queued` without enqueuing send | CONFIRMED | `internal/service/email/service.go:268-304`, `internal/repository/emails.go:384-409` | Transitions `draft -> queued` without calling `enqueueEmail`; no background poller exists. Approved emails stay stuck until a second `POST /send`. | Enqueue send inside `Approve`, or add distinct `approved` status / queue poller. |
| `DB-01` | Mixed timestamp encodings break `CreatedFrom` & sorting | HIGH CONF. | `internal/repository/*.go`, `db/migrations/00003_seed_pipeline.sql:4-14` | Raw Go `time.Time` (`' '` separator) mixed with RFC3339 (`'T'`) and `datetime('now')`. `' ' < 'T'` drops same-day rows on `created_at >= ?` and mis-orders `ORDER BY`. | Standardize writes to `.UTC().Format(time.RFC3339Nano)` and normalize filter comparisons with `sqliteInstant`. |
| `DB-02` | Unbounded upload bodies, non-tx `ImportCSV`, silent export truncation | CONFIRMED | `internal/httpserver/admin_handlers.go:731-766`, `export_handlers.go:79-265,530-569` | `ParseMultipartForm` only caps RAM; no `http.MaxBytesReader` (disk exhaustion risk). `ImportCSV` commits up to 50k rows non-transactionally and turns invalid numbers/bools into `nil`/`0`/`false`. `ExportCSV` silently truncates at 100k rows. | Wrap uploads in `http.MaxBytesReader`; run `ImportCSV` in TX with row errors; expose truncation header/cursor on export. |
| `FE-01` | `AgentConsolePage` reconnects on tool select and Disconnect | CONFIRMED | `web/src/AgentConsolePage.tsx:125-180,215,220` | `catalog` depends on `selectedTool?.name`, `connect` depends on `catalog`, `useEffect` calls `connect()`. Clicking any tool or Disconnect re-runs `initialize` + `tools/list`. | Store `selectedTool?.name` in a ref, drop it from `catalog` deps, auto-connect once on mount. |
| `FE-02` | Toasts render behind native `<dialog>.showModal()` backdrops | HIGH CONF. | `web/src/ToastContext.tsx:131-163`, `CrmUI.tsx`, `AutomationUI.tsx`, `ReleasesDialog.tsx` | `document.body` portal (`z-index: 700`) sits below browser top layer; modal/drawer save errors only call `toastError`. | Render inline errors inside dialogs/drawers or promote toast container to top layer (`popover="manual"`). |
| `FE-03` | `ComposeEditor` discards edits after half-failed `approve -> send` | CONFIRMED | `web/src/EmailsPage.tsx:74,124-127,172,202` | Only `to`/`subject` disabled when `approvedDraftId` is set; retrying `Send now` sends old approved draft while displaying edited fields locally. | Disable all editable fields when `Boolean(approvedDraftId)` (match `QuickComposeDrawer`). |
| `FE-04` | `InboundReader` top-toolbar `Reply` keeps stale Forward draft IDs | CONFIRMED | `web/src/MailInboxPage.tsx:411` vs `:526,540` | Top-toolbar `Reply` omits resetting `replyText`, `replyDraftId`, and `approvedReplyId`, risking sending a stale Forward draft to the original sender. | Share a `startReply(mode)` helper across all Reply/Forward buttons. |
| `OPS-01` | `k8s/kustomization.yaml` injects invalid literal `"${VERSION}"` label | CONFIRMED | `k8s/kustomization.yaml:16-28`, `k8s/deployment.yaml:33-35,151-152` | Copies `ConfigMap` `"${VERSION}"` into `Deployment` labels (`$`, `{`, `}` forbidden by K8s) and `VERSION` env var, breaking `kubectl kustomize k8s/ \| kubectl apply -f -`. | Remove placeholder entries from `crm-config` and set valid default label (`0.1.0`). |

### Medium (45)

- **`SEC-02`** (HIGH CONF.) `internal/service/oauth/service.go:248-262,303-312`, `repository/oauth.go:108-137,300-328`: OAuth replay lacks `family_id`/descendant revocation. Add `family_id` and revoke chain on replay.
- **`SEC-03`** (HIGH CONF.) `internal/auth/change_password.go:55-62`, `service/oauth/service.go:463-482`: `ChangePassword` leaves pending `oauth_authorization_codes` live; `/oauth/revoke` only revokes presented hash, not paired access/refresh token.
- **`SEC-04`** (HIGH CONF.) `internal/app/app.go:888-913,933-945`: `allowOAuthToken` rate limit keyed on raw JWT hash resets on every `refresh_token` rotation. Key on `workspace_id + client_id + user_id`.
- **`SEC-05`** (CONFIRMED) `internal/logging/logging.go:57-74`: `querySecretRe` `\b` misses `access_token=`, `refresh_token=`, `client_secret=`, `id_token=`, bare `enc:v1:...`, and JWTs.
- **`BE-01`** (CONFIRMED) `internal/service/mail/oauth.go:584`, `mail/service.go:303,386,512`: `RefreshAccessToken` runs unlocked full-row `UpdateConnection`, risking lost edits & refresh races. Lock per connection and use OAuth-only update.
- **`BE-02`** (CONFIRMED) `internal/httpserver/mail_handlers.go:145-169`, `jobs/jobs.go:154-171`, `app/app.go:425-445`: Untracked `SyncNow` goroutine (`context.Background()`) and post-timeout `jobs.Pool.Shutdown` can touch closing DB.
- **`BE-03`** (CONFIRMED) `internal/service/email/service.go:346-355,383,393,504-518`, `workflows/service.go:223-273`: Canceled context leaves emails stuck in `queued`/`sending` and executions in `running`. Use `context.WithoutCancel` + startup reconciliation.
- **`BE-04`** (CONFIRMED) `internal/app/app.go:227`, `service/mail/service.go:95-97,979,996`: Trailing slash in `CRM_PUBLIC_URL` emits `//t/o/` and `//t/c/` tracking URLs (301 redirects). Always `strings.TrimRight(..., "/")`.
- **`BE-05`** (HIGH CONF.) `internal/httpserver/server.go:256-269`: Method mismatch on method-qualified routes falls through (`pattern == ""`) to JSON `404` instead of `405`.
- **`API-04`** (CONFIRMED) `internal/service/deals/service.go:81-127`, `repository/references.go:25-50`: Empty `pipeline_id`/`stage_id` on deal create hits SQLite FK error → HTTP `500` instead of `400`.
- **`API-05`** (CONFIRMED) `internal/httpserver/admin_handlers.go:205-210,268-271,318-347`: `admin/workflows` and `admin/integrations` return empty; `admin/metrics` CPU/disk/net hardcoded `0`; `admin/schema` omits index columns/FKs.
- **`API-06`** (CONFIRMED) `internal/service/leads/service.go:113-116,199-203`, `repository/lead_conversion.go:88-132`: `Create` permits `status:"converted"`; `Update` allows non-status edits on converted leads; `Convert` defaults omitted `amount` to `0`, skips currency normalization, omits created `contact_id`/`deal_id`.
- **`API-07`** (CONFIRMED) `internal/service/mail/service.go:453-475`, `repository/mail.go:406-411`: `UpdateInboundFlags` skips workspace/existence `validateEntityReferences` and cannot clear links with `""`.
- **`API-08`** (CONFIRMED) `internal/service/integrations/service.go:216,225-266`: `Sync` and `Test` always return `501 ErrNotConfigured`; `UpdateCredentials` reads `os.Getenv("CRM_ENCRYPTION_KEY")` directly.
- **`API-09`** (CONFIRMED) `api/openapi/openapi.yaml`: Parity drift documented in Section 7 table.
- **`DB-03`** (CONFIRMED) `internal/httpserver/admin_handlers.go:34-45,797-982`: `BackupImport` deletes parent tables before children (partial-backup CASCADE/SET NULL), covers only 10 tables (misses `calendar_events`, `emails`, `email_templates`, `workflows`, `workflow_executions`), skips polymorphic `related_id` checks, omits `r.Context()`.
- **`DB-04`** (HIGH CONF.) `internal/repository/*.go`: Missing `workspace_id`/`archived_at IS NULL` predicates and ignored `RowsAffected` on single-row reads/updates (defense-in-depth + concurrent-archive silent 200).
- **`DB-05`** (HIGH CONF.) `internal/service/search/search.go:54-194`, `search_handler.go:46-48`, `db/migrations/00004,00006`: Raw cross-table `-bm25()`, capped `total`, archived rows retained in FTS, dead `emails_fts`/`workflows_fts`, `limit > 50` reset to `10`.
- **`DB-06`** (HIGH CONF.) `db/migrations/00001-00016`: Missing FKs on 14 `00002` + `00011` + `00012` tables, orphaned `ws_default` pipeline seed on `Register`, `00016` duplicate-email hazard, incomplete `Down` migrations.
- **`MCP-02`** (HIGH CONF.) `internal/mcp/tools.go:854-864` vs `workflow_handlers.go:17,153`: `workflows.execute` bypasses the 64 KiB `trigger_data` cap enforced on REST. Move limit into `workflows.Service.Execute`.
- **`MCP-03`** (HIGH CONF.) `internal/mcp/tools.go:597-602,1176-1180`, `go-sdk@v1.8.0/mcp/server.go:420-434`: `handleError` is dead code; `err != nil` exposes raw internal/DB/network errors to MCP callers.
- **`MCP-04`** (HIGH CONF.) `internal/mcp/tools.go:866-971`, `repository/{emails,workflows,integrations,webhooks}.go`: `integrations.list`/`webhooks.list` return fake `total = len(items)`; empty slices marshal as JSON `null`.
- **`MCP-05`** (HIGH CONF.) `internal/mcp/server.go:241-343`, `app/app.go:871-958`: Empty `resource_id` on `.create`, collapsed `resource_type`, empty `user_agent`, OAuth vs API-key actor ambiguity, `remotePeerIP` ignoring `TrustedProxies`.
- **`FE-05`** (HIGH CONF.) `web/src/CommunicationsUI.tsx:14-59`, `CrmUI.tsx`, `WorkUI.tsx`: `importSuccess` nested inside `{importFile && ...}` unmounts immediately on success (`/calendar` affected).
- **`FE-06`** (HIGH CONF.) `web/src/{Contacts,Companies,Leads,Deals}Page.tsx`, `api.ts`: CRM sorting only sorts the current page client-side.
- **`FE-07`** (HIGH CONF.) `web/src/{Contacts,Companies,Leads,Deals,Agents,McpConnections}Page.tsx`: Inactive/>1,000 companies/contacts, `limit: 200` agents, and custom select/scope values silently lost on edit.
- **`FE-08`** (HIGH CONF.) `web/src/MailInboxPage.tsx:650,899,922`: `video` folder filters current page client-side.
- **`FE-09`** (HIGH CONF.) `web/src/{Contacts,Companies,Leads,Deals}Page.tsx`: Null-unsafe `response.items` spreads (`TypeError` if `null`).
- **`FE-10`** (HIGH CONF.) `web/src/WebhooksPage.tsx:83-111`, `AgentsPage.tsx:139-185`: `page` not clamped after deleting last item on final page.
- **`FE-11`** (HIGH CONF.) `web/src/components.tsx:1577`, `DealsPage.tsx:660`, `LeadsPage.tsx`: `KanbanBoard` placeholder `<option value="">` dispatches `onDragEnd(..., "")`.
- **`FE-12`** (HIGH CONF.) `web/src/DeploymentPage.tsx:181-288`: Polling lacks seq/`AbortController` guard; any non-transient error while `prevRunningRef === true` spins `reconnecting` forever.
- **`FE-13`** (HIGH CONF.) `web/src/ToastContext.tsx:64-74,135-138`: `pauseToast` double-subtracts elapsed time on hover + focus.
- **`FE-14`** (HIGH CONF.) `web/src/*Page.tsx`, `WorkUI.tsx`, `work-data.ts`: `useAdminData` callers ignore `AbortSignal` parameter.
- **`FE-15`** (HIGH CONF.) `web/src/WorkspaceShell.tsx:295`: Sign-out error renders inside hidden sidebar when triggered from collapsed/mobile top-right menu.
- **`FE-16`** (HIGH CONF.) `web/src/{Contacts,Companies,Leads,Deals,Tasks,Projects}Page.tsx`: CSV cancel chip leaves `fileInputRef.current.value` set.
- **`FE-17`** (HIGH CONF.) `web/src/WorkManagement.css:121-122`: `#fff` on `#FF5A1F` (~3.1:1) fails WCAG AA 4.5:1 contrast.
- **`OPS-02`** (HIGH CONF.) `docker-compose.yml:48-50`, `cmd/crm/main.go:60-68`: Unconditional `${VERSION:-dev}`/`${BUILD_ID:-unknown}`/`${GIT_SHA:-unknown}` overrides baked `-ldflags`.
- **`OPS-03`** (HIGH CONF.) `k8s/deployment.yaml:68-82`: Empty `stringData` in shared `Secret/crm-secrets` wipes live secrets on re-apply.
- **`OPS-04`** (HIGH CONF.) `cmd/updater/main.go:323-346`: `osRunner.Stream` ignores `sc.Err()`, caps lines at 256 KiB (deadlock risk), and leaks `stdout` on `StderrPipe` error.
- **`OPS-05`** (HIGH CONF.) `cmd/updater/main.go:114-154,1332`: No `ListenAddr` validation (allows `0.0.0.0:9099`); plain HTTP only.
- **`OPS-06`** (HIGH CONF.) `deploy/torq-updater.service:1-28`, `cmd/updater/main.go:824,1340`: Runs as `root` with minimal sandboxing; `TimeoutStopSec=300` < `20m` update timeout.
- **`OPS-07`** (HIGH CONF.) `Dockerfile:4,21,45`, `docker-compose.yml:125-215`, `monitoring/promtail-config.yml:18`: Unpinned base/`:latest` images, unhardened `nginx`/monitoring services, Promtail scrapes all host containers.
- **`OPS-08`** (HIGH CONF.) `.github/workflows/{ci,release}.yml`: Mutable `@v7` tags (not SHA-pinned); `release.yml` omits `govulncheck`/`gosec`/approval gate.
- **`OPS-09`** (HIGH CONF.) `k8s/deployment.yaml:64,229,298-311`, `.env.example:43`: Overbroad RFC 1918 `CRM_TRUSTED_PROXIES`, K8s egress `to: []`, deprecated `configuration-snippet`.
- **`OPS-10`** (HIGH CONF.) `scripts/release.sh:10-346`: Unauth benchmarks leak `SERVER_PID` and write `data/crm.db`, omits `torq-updater`, archive/checksum names drift from `release.yml`, duplicate `:latest` tarball, raw JSON manifest.

### Low (31)

- **`SEC-06`** `auth_handlers.go:55-97`: IP-independent email throttle + global `"overflow"` bucket (1 rps, burst 5) allow targeted lockout/DoS.
- **`SEC-07`** `oauth_handlers.go:44-67`, `mail/oauth.go:318-329,359-361,418-424`: In-memory consent map (1,024 global eviction) & mail PKCE verifier map (silently drops above 1,000).
- **`SEC-08`** `app.go:488`, `metrics/metrics.go:205-272`: Unauthenticated `/metrics` discloses route/MCP/job/memory telemetry.
- **`SEC-09`** `admin_handlers.go:652-702`: `BackupDownload` exports full multi-tenant DB including password/session/token hashes.
- **`SEC-10`** `config.go:335-395`, `webhooks/service.go:64-78`: `CRM_ENCRYPTION_KEY` not validated in `config.Validate()`; `unsealSecret` accepts legacy plaintext without `enc:v1:`.
- **`SEC-11`** `agents/service.go:108-256,530-544`, `oauth_handlers.go:362-383`, `auth_handlers.go:205-208`, `security.go:208-216`: Non-key agent mutations skip `ActorType == "user"`; `/oauth/revoke` unthrottled; `auth.login_failed` only logged when user exists; disallowed CORS preflights emit `Allow-Methods`/`Headers`.
- **`BE-06`** `email/service.go:538-548`: `smtpAllowedCIDRs` ignores `CRM_SECURITY_HTTP_CLIENT_ALLOWED_CIDRS`.
- **`BE-07`** `mail/service.go:644-685`: `SMTPConfigForWorkspace` stops at first enabled OAuth connection, shadowing password mailboxes.
- **`BE-08`** `config.go:265,358-365,413-429`: Whitespace-only `AdminEmails` passes check; fallback `OAuthIssuer` emits `0.0.0.0`; unused `slogLevel` misses `"warning"`.
- **`BE-09`** `releases.go:24,251,285-287`: 512 KiB JSON cap and raw-byte UTF-8 truncation.
- **`BE-10`** `deployment_handlers.go:195-200`: Discards decode errors and defaults `force: false`.
- **`BE-11`** `memtrack/memtrack.go:103-107`: Slice shift shrinks `cap` and reallocates every ~1,000 samples.
- **`BE-12`** `cmd/crm/main.go:149`, `internal/db/db.go:96`: `:memory:` writes `./credentials.key` and opens literal file `:memory:`.
- **`API-10`** `webhooks/service.go:229-243`, `webhook_handlers.go:130-144`: `sealSecret` before non-blank check; target 5xx/network errors mapped to HTTP `500`.
- **`API-11`** `deals/service.go:88,235`, `dashboard/service.go:42-77,135`: `deals.Update` skips currency uppercasing; `DashboardMetrics` omits `currency`, emits duplicate `stage_id`s per currency, `RecentActivity` always `[]`, `Color` always `""`.
- **`API-12`** `{contact,lead,deal,task,project,calendar,mail}_handlers.go`: Ignored `Atoi` errors, `ContactHandler.Create` logs 4xx at `ERROR`/swallows 500, `calendar.UpdateInput` omits `RelatedType`/`RelatedID`, no Contact/Lead enum/dedupe checks, empty `"{}"` audit diffs, `tasks.created_by` ignored in CSV.
- **`DB-07`** `repository/integrations.go:157-159`: `integrationFilters` omits `escapeLike` / `ESCAPE '\'`.
- **`DB-08`** `repository/agents.go:164-171`: Two non-transactional `DELETE`s despite `ON DELETE CASCADE`.
- **`DB-09`** `db/migrations/00002,00005,00007,00012`, `repository/{admin,contacts,leads,oauth}.go`: 9 redundant indexes, 10 missing FK/list indexes, 3 unindexable expressions (`auditTimestamp`, `LOWER(email)`, `LOWER(token_hash) LIKE`).
- **`DB-10`** `db/db.go:153,204`, `companies.go:64,240`, `pipelines.go:142`, `migrate.go:4`, `admin_handlers.go:438`: `PRAGMAForeignKeys` ignored, no `trusted_schema = OFF` on main pool, `""` vs `NULL` inserts, `schema_migrations` comment drift, `pipelines.Default` tie-breaker, zero `ArchivedAt` on parse error, duplicated `escapeLikeLiteral`.
- **`MCP-06`** `mcp/tools.go:88,516-528`, `search/search.go:51-99`: `search.global` skips `search:read`, omits `entities`, drops `total`, over-claims "all entities".
- **`MCP-07`** `mcp/tools.go:1378-1467`, `app/pipelines.go:14-44`: `pipelines.*` bypass service layer; `pipelines.create` untrimmed name & silently coerces invalid `category`; `pipelines.list` omits stages.
- **`MCP-08`** `mcp/tools.go:93-1095`, `deals/service.go:124`: Missing REST-parity list filters, imprecise soft-delete/human-only/settings descriptions, `emails.retry` key `result` vs `retried`, `deals.Service.Create` ignores `StageMeta` error.
- **`FE-18`** `web/src/{MailInbox,Companies,Leads,Deals,Contacts,Agents,Webhooks,Signup,Workflows,McpConnections}Page.tsx`, `WorkEditor.tsx`: Validation/trimming inconsistencies (`ConnectionEditor` missing `noValidate`, negative lead values, `Number("") === 0`, stale `regScopes`, etc.).
- **`FE-19`** `web/src/{Contacts,Companies,Leads,Deals,Webhooks,Agents,McpConnections,Emails}Page.tsx`, `WorkspaceShell.tsx`: Un-debounced search, missing unmount guards, redundant `EmailsPage` refetch on `templates`, `WorkspaceShell` polling deployment summary after 403, `sidebarCollapsed` effect flash.
- **`FE-20`** `web/src/*`: UX/a11y polish (`McpConnectionsPage` `t.user_id.slice`, raw `fetch` missing 401 redirect, `DashboardPage` `0` pills / check icon / bar `aria-label` / tablist, `MailInboxPage` duplicate delete error, `MailGmail.css` hidden sender <640px, `HomePage`/`AsciiHalftone` reduced-motion, `DeploymentPage` `role="log"`, `ToastContext` `role="alert"` inside `aria-live="polite"`, generic row `aria-label`, `api.ts` `{error: "string"}` parser, `SettingsPage` eye `aria-pressed`/`.db` cancel).
- **`FE-21`** `web/src/*`: Page-only CSV exports, duplicate `safeHttpUrl`/`auditCsv` helpers, dead component exports (with `'AJ'` placeholders), CSS `!important` cascade density, 24 `oxlint` warnings.
- **`OPS-11`** `monitoring/prometheus.yml:14,31-143`, `loki-config.yml:2`: References nonexistent `alertmanager:9093`, K8s SD jobs in Compose Prometheus, unauth Loki.
- **`OPS-12`** `nginx/conf.d/crm.conf:1-33`: Missing `limit_req_status 429;`, error-page security headers, literal `crm.example.com`.
- **`OPS-13`** `cmd/updater/main.go`, `.dockerignore`, `Dockerfile`, `docker-compose.yml`: `u.redact` reads `u.secrets` without `u.mu`, unsanitized `prevVersion`/`curVer`, missing checked-out branch check, narrow `collectSecrets`, swallowed write errors, `os.Exit(1)` skips `defer stop()`, `.dockerignore` missing `*.key`/`*.pem`, `localhost` vs `127.0.0.1` healthcheck.
- **`DOC-01`** `README.md`, `monitoring/README.md`, `docs/*`, `PRD.md`, `Implementaion_Plan.md`, `TORQ_CRM_GITHUB_RELEASE_SETUP_REPORT.md`: Documentation discrepancies listed in Section 16.

### Informational (7)

- **`INFO-01`** Schema-only/unimplemented features: `activities`, `notes`, `audit_events`, `attachments`, `saved_views`, `Customer 360`, dedicated record-detail routes.
- **`INFO-02`** Test coverage gap: 20/40 Go packages have no test files (12/17 service packages); no frontend test runner.
- **`INFO-03`** Host tooling gaps: `gcc` (local `-race`) and `govulncheck` unavailable (`-race` passes in Linux CI).
- **`INFO-04`** Backend hygiene: duplicate panic recovery (`RecoverMiddleware` + `publicMiddleware`), `panicTrackWriter` missing direct `Flush`/`Hijack`, health/metrics logged at `INFO`, `handleMCP` OAuth header emitted when `OAuthEnabled == false`, unbounded `connLocks`, local `GOMEMLIMIT=128MiB` vs `memtrack` 250/400/500 MiB budget, `db.Open` `PRAGMAForeignKeys`/log-order/`Status()`, `jsonutil.Decode` nil body, `jobs.Pool.enqueued` spike.
- **`INFO-05`** Direct `os.Getenv` in services (bypassing `config.Config`) and `runtime.ReadMemStats` STW cadence on `/metrics` + 5s `memtrack` tick.
- **`INFO-06`** Runtime memory/CPU/throughput targets not measured during read-only audit.
- **`INFO-07`** Pre-existing deleted `TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md`, 0 Git tags/releases, local gitignored `bin/` and `data/`.

---

## 20. Recommended Improvements & Remediation Priorities

1. **Immediate (P0 — Security & Broken Flows):**
   - Fix `SEC-01` (require password re-entry on `imap_host` change; block on OAuth mode).
   - Fix `MCP-01` (fix or remove `mail.oauth.connect` cookie handoff).
   - Fix `FE-01` (`AgentConsolePage` reconnect loop), `FE-02` (modal error visibility), `FE-03` (`ComposeEditor` disable all approved fields), `FE-04` (`InboundReader` `startReply`).
   - Fix `OPS-01` (`k8s/kustomization.yaml` `${VERSION}` label break).
2. **Short-term (P1 — Data Integrity & Core Reliability):**
   - Fix `DB-01` (UTC RFC3339Nano timestamps), `DB-02` (`MaxBytesReader`, transactional `ImportCSV`, export truncation header), `DB-03` (partial backup FK ordering & missing 5 tables).
   - Fix `API-03` (`email.Approve` enqueue/status), `API-04` (deal empty `pipeline_id`/`stage_id` → 400), `API-06` (lead conversion guards), `API-07` (`UpdateInboundFlags` ref check).
   - Fix `BE-01` (`RefreshAccessToken` lock/partial update), `BE-02` (`SyncNow` shutdown tracking), `BE-03` (`WithoutCancel` terminal status writes), `BE-04` (tracking base URL trim), `SEC-05` (`logging.Redact` regex).
   - Fix `OPS-02`–`OPS-06` (`docker-compose.yml` version env, `k8s` secrets, `osRunner.Stream`, `ListenAddr`, `TimeoutStopSec`).
3. **Medium-term (P2 — Product Completeness & Hardening):**
   - Implement or explicitly gate `API-01` (workflow steps/triggers), `API-02` (webhook dispatch), and `API-08` (integration sync/test).
   - Harden OAuth (`SEC-02`, `SEC-03`, `SEC-04`), MCP (`MCP-02`–`MCP-05`), repository tenant predicates (`DB-04`), FTS5 (`DB-05`), OpenAPI (`API-09`), and frontend UX/a11y (`FE-05`–`FE-17`).
4. **Long-term (P3 — Maintainability & QA):**
   - Add unit tests for the 12 untested CRM services + frontend test runner (`INFO-02`), wire `govulncheck` into CI/release (`OPS-08`), clean up legacy docs (`DOC-01`), add indexes (`DB-09`), and decide roadmap for `activities`/`notes`/`Customer 360` (`INFO-01`).

---

## 21. Unverified Areas

- **Live VPS runtime & deployment:** `NOT VERIFIED — NO SSH ACCESS` (live container image state, `torq-updater` binary version, Caddy config, disk/memory usage).
- **Live external OAuth / Gmail IMAP / SMTP round-trips:** `NOT VERIFIED — NO LIVE CREDENTIALS`.
- **Memory & throughput targets (`<250 / <400 / <500 MiB`):** `NOT VERIFIED — NO RUNTIME LOAD BENCHMARK PERFORMED`.
- **Go vulnerability database scan (`govulncheck`):** `NOT VERIFIED — TOOL NOT INSTALLED`.
- **Local `-race` execution:** `NOT VERIFIED LOCALLY (no gcc)` — **verified PASS on Linux CI run `52915974962`**.
- **Visual/pixel browser QA at desktop/mobile viewports:** `NOT VERIFIED — NO BROWSER SESSION RUN`.
- **Frontend automated test suite:** `NOT VERIFIED — NO TEST RUNNER IN web/package.json`.
- **Images in `docs/images/` & local `data/crm.db`:** Intentionally not inspected.

---

## 22. Overall Technical Assessment

TORQ CRM has a clean, maintainable single-binary Go + SQLite + React architecture with strong baseline security controls, genuine REST/MCP service sharing (`89/92` tools), passing local and Linux `-race` CI checks, and zero dependency vulnerabilities. It is **not yet free of high-impact defects**: 12 confirmed/high-confidence High findings remain — led by IMAP host-swap credential exfiltration (`SEC-01`), broken MCP Gmail OAuth connect (`MCP-01`), unimplemented workflow/webhook/email-approval execution paths (`API-01`–`API-03`), SQLite timestamp & import/export integrity bugs (`DB-01`, `DB-02`), 4 real frontend interaction bugs (`FE-01`–`FE-04`), and broken Kustomize labels (`OPS-01`). Addressing P0 and P1 items will make the currently implemented CRM, MCP, OAuth, and One-Click Update workflows solid for production self-hosting.
