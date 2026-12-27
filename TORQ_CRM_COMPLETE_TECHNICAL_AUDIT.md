# TORQ CRM — Complete End-to-End Technical Audit & Review

- **Repository:** https://github.com/Siddu-lingampelli/agent-crm (`a:\claude code\clones\agent-crm`)
- **Branch / Commit:** `master` @ `6394ca5` (`docs: add Apache 2.0 license, badges, and MCP client config`)
- **Tracked Files:** 301 files (working tree clean before and during audit)
- **Audit Date:** 2026-12-27
- **Audit Scope:** Read-only full-stack technical audit (Go backend, SQLite/migrations/FTS5, REST API/OpenAPI, MCP server/OAuth 2.1, auth/security, React/TypeScript frontend, deployment/monitoring/CI, documentation, tests, and end-to-end workflows). **Zero project source files modified.**

---

## 1. Executive Summary

TORQ CRM is a self-hosted, single-process modular-monolith CRM built with Go (`1.27.4`), SQLite (`modernc.org/sqlite` + WAL + FTS5 + Goose migrations), an embedded **Model Context Protocol (MCP)** Streamable HTTP server (92 registered tools, stateless JSON mode), OAuth 2.1 + PKCE, and a React 19 / TypeScript / Vite 8 frontend.

The core foundations show real security engineering effort: strict parameterized SQL with allowlisted `ORDER BY` clauses (zero SQL injection found), Argon2id password hashing with timing equalization, 256-bit SHA-256-hashed session tokens, AES-256-GCM credential sealing, DNS-pinned SSRF protection on outbound HTTP/IMAP/SMTP, `os.OpenRoot` static-file traversal protection, sandboxed email HTML previews (`sandbox=""` + restrictive CSP), atomic lead-conversion and email-claim transactions, and a clean Go test suite (**186 tests passed across 39 packages**, `go vet` exit 0, `staticcheck` exit 0).

However, **significant confirmed defects block safe production deployment and break core workflows**:

1. **Critical CRM data-corruption/crash bug (`C-01`):** `LeadRepository.ConvertWithRelations` inserts SQL `NULL` into nullable columns that `scanCompany`, `scanContact`, and `scanDeal` scan into plain Go `string`, crashing `Get`/`List` on converted records.
2. **Critical non-`production` multi-tenant exposure (`C-02`):** Open self-registration (`POST /api/v1/auth/register`) combined with universal `OwnerScopes()` and fail-open empty `CRM_SECURITY_ADMIN_EMAILS` lets any unauthenticated caller download the entire SQLite database when `CRM_ENV` is `development`, `staging`, or any non-`production` value.
3. **Critical deployment boot failures (`C-03`):** `docker-compose.yml` and `k8s/deployment.yaml` fail to boot in `production` out of the box (missing `CRM_OAUTH_SECRET` and `CRM_SECURITY_ADMIN_EMAILS`, empty/placeholder `CRM_ENCRYPTION_KEY`, no `env_file: .env`).
4. **High-severity agent/authz flaws (`H-01`, `H-02`, `H-03`):** OAuth 2.1 MCP tokens carry `ActorType: "user"` (bypassing human-only email approval gates), `mail.oauth.connect` lacks any scope check across REST/MCP/service, and MCP `admin.*` tools plus `/api/v1/status` bypass the `CRM_SECURITY_ADMIN_EMAILS` operator allowlist.
5. **High-severity runtime/infra flaws:** Shutdown race closing SQLite before background workers/pollers exit (`H-05`), `BackupImport` cross-workspace FK and pre-lock DoS gaps (`H-06`), 24-hour workflow delay worker-pool exhaustion (`H-07`), `isAuthError` matching `"no "` (`H-08`), unbounded MCP Prometheus label cardinality (`H-09`), unauthenticated `/metrics` exposed via Nginx/Ingress (`H-10`), single shared rate-limit/login-throttle bucket behind Nginx (`H-11`), `0.0.0.0` OAuth issuer default (`H-12`), **6 reachable Go `1.27.4` stdlib vulnerabilities** fixed in `1.27.5` (`H-13`), `Dockerfile` Go `1.26.0` vs `1.27.4` + broken `scripts/release.sh` (`H-14`), non-functional monitoring/logging/NetworkPolicy (`H-15`), and broken `k8s/kustomization.yaml` + PDB (`H-16`).

### Findings Summary

| Severity | Count |
|---|---:|
| Critical | 3 |
| High | 16 |
| Medium | 26 |
| Low | 14 |
| Informational | 6 |
| **Total** | **65** |

*Counts match Section 19 finding IDs 1:1. Scanner false positives (`gosec` G101/G710) are explicitly excluded from defect counts and documented in Section 13.*

---

## 2. Repository Overview

```text
agent-crm/ (301 tracked files, clean working tree)
├── api/openapi/openapi.yaml        # OpenAPI 3.x spec (v0.1.0, severely drifted)
├── cmd/crm/main.go                 # Single-process entrypoint & local key gen
├── cmd/imapstub/main.go            # Dev-only self-signed IMAP stub
├── db/migrations/00001..00016.sql  # Goose migrations (embedded via //go:embed)
├── docs/                           # 14 markdown guides + 3 README screenshots
├── internal/
│   ├── app/                        # DI wiring, routes, pipelines, handleMCP
│   ├── auth/                       # Argon2id, sessions, signup, password change
│   ├── config/                     # Env loading & validation
│   ├── db/                         # modernc.org/sqlite URI, WAL, migrations, tx
│   ├── httpserver/                 # HTTP mux, disk static serving, REST handlers
│   ├── jobs/                       # Bounded in-memory worker pool
│   ├── jsonutil/                   # Strict single-value JSON decoder/writer
│   ├── logging/                    # slog JSON/text logger (+ unused redactors)
│   ├── mcp/                        # go-sdk v1.8.0 Streamable HTTP + 92 tools
│   ├── memtrack/                   # HeapSys sampler & ForceGC
│   ├── metrics/                    # Prometheus exporter & HTTP/MCP counters
│   ├── model/                      # Domain structs & JSON tags
│   ├── oauthscopes/                # 34-scope vocabulary
│   ├── permissions/                # Exact-match scope/actor/workspace authorizer
│   ├── processmetrics/             # OS RSS reader (Linux/Windows/other)
│   ├── repository/                 # Hand-written SQLite repositories (no sqlc)
│   ├── security/                   # CORS, CSRF, CSP, rate limit, SSRF, AES-GCM
│   ├── service/                    # 14 domain services (REST + MCP shared)
│   └── uuid/                       # crypto/rand UUID & API key helpers
├── k8s/                            # Deployment, Kustomization, README
├── monitoring/                     # Prometheus, alerts, Loki, Promtail, Grafana
├── nginx/                          # Reverse proxy & TLS config
├── scripts/release.sh              # Release automation (multiple bugs)
├── web/                            # React 19 + TS 7 + Vite 8 SPA (flat src/)
├── base.css, tokens.css            # Tracked root duplicates (unused by web/)
├── DESIGN.md                       # Auto-extracted Zapier home scrape
├── PRD.md, Implementaion_Plan.md   # Planning docs (out of sync with code)
├── CHANGELOG.md, LICENSE, README.md
├── Dockerfile, docker-compose.yml, .env.example, .dockerignore, Makefile
└── response.json                   # Stray committed MCP tools/list dump
```

---

## 3. Actual Technology Stack

| Layer | Documented Claims | Actual Implementation (Verified) |
|---|---|---|
| Language / Runtime | Go 1.23 (`PRD.md`), 1.26+ (`README.md`), `golang:1.26.0-alpine` (`Dockerfile`) | Go **`1.27.4`** (`go.mod:3`); cached toolchain `go1.27.4` |
| SQLite Driver | `modernc.org/sqlite` | `modernc.org/sqlite v1.60.1` (pure Go, no CGO required) |
| SQL Codegen | `sqlc` (`Implementaion_Plan.md`, `docs/developer-guide.md`) | **None** — hand-written `database/sql` in `internal/repository/*` |
| Migrations | `goose` | `github.com/pressly/goose/v3 v3.29.0` (`//go:embed *.sql`) |
| MCP SDK | MCP Streamable HTTP | `github.com/modelcontextprotocol/go-sdk v1.8.0` (stateless JSON mode) |
| Mail | IMAP + SMTP (+ CalDAV on `HomePage.tsx`) | `emersion/go-imap v1.2.1`, `go-message v0.18.2`, `go-sasl`; **no CalDAV** |
| Password Hashing | Argon2id iterations=3 (`PRD.md`/`Implementaion_Plan.md`) | Argon2id **`t=1`, `m=65536 KiB`, `p=4`**, 16B salt, 32B key (`internal/auth/password.go:17`) |
| Frontend | React 19, Vite 5 (some docs), TanStack Query/Axios/Zustand/Zod | React **`19.3.1`**, TS **`~7.0.2`**, Vite **`8.3.6`**, `react-router-dom 7.18.5`, native `fetch()`, **no test runner** |
| Styling | Astryx / StyleX / Tailwind (`web/AGENTS.md`) | Tailwind `3.4.19` + 18 plain CSS/module files; **`@astryxdesign/*`, `@stylexjs/stylex`, `framer-motion` have 0 imports** |
| SPA Delivery | Embedded via `//go:embed` (`README.md`, `main.go`, `Makefile`) | **Served from disk** (`srv.ServeStatic("/", "web/dist")` via `os.OpenRoot`) |
| Linting | `oxlint` + `go vet` | `oxlint ^1.90.0`, `go vet`, `staticcheck` (no `.github/workflows/ci.yml`) |
| Infra | Docker, Compose, Nginx, K8s w/ HPA, Prometheus/Grafana/Loki | Compose + Nginx + K8s (`replicas: 1`, `Recreate`, **no HPA**, **no Role/RoleBinding**) |

---

## 4. Architecture Assessment

TORQ CRM's high-level modular-monolith architecture is **well-suited for a self-hosted single-node CRM**:

- **Genuine shared service layer:** REST handlers and 89 of 92 MCP tools share `internal/service/*` directly (`pipelines.*`, `mail.oauth.providers`, and `mail.sync` bypass services via `pipelineRepo` / `mail.Providers()` / `mailSvc`).
- **Clean dependency direction:** No circular Go package dependencies found; `internal/model`, `internal/permissions`, `internal/oauthscopes`, `internal/jsonutil`, and `internal/uuid` stay focused.
- **Single-writer fit:** Pure-Go SQLite with WAL mode and `replicas: 1` + `Recreate` matches the self-hosted constraint (though the app ignores `web/dist` embedding and splits state across disk `credentials.key` in dev).
- **Primary architectural weaknesses:**
  1. **Security boundary split:** Human sessions carry every scope (`OwnerScopes()`), so operator authorization depends on `AdminHandler.requireAdminScope` (`CRM_SECURITY_ADMIN_EMAILS`). That check is missing from `/api/v1/status` and all MCP `admin.*` tools (`H-03`), and disabled whenever `CRM_ENV != "production"` (`C-02`).
  2. **Identity collapse on OAuth MCP tokens:** OAuth access tokens set `ActorType: "user"` (`H-01`), collapsing human vs AI-agent privilege separation.
  3. **Incomplete async/worker architecture:** `internal/jobs` is an in-memory channel with no persistence, priority, retry, or DLQ, yet workflow `delay` steps hold worker slots up to 24 hours (`H-07`), and shutdown closes SQLite before background work stops (`H-05`).
  4. **Unfinished extensibility subsystems:** Webhook dispatch, workflow triggers/actions (except `delay`), integration sync/test, activities/notes/attachments, and Customer 360 exist as schemas/UI/stubs rather than working subsystems.

---

## 5. Go Backend Review

### Lifecycle & Initialization
- `cmd/crm/main.go`: loads config → `ensureLocalEncryptionKey` (auto-writes `credentials.key` `0600` in `development`/`local`/`test`/`""`, fails on other envs if empty without validating hex format) → ldflags overrides → `logging.New` → `signal.NotifyContext` → `app.New` → `net.Listen` → `server.Serve`.
- **Middleware stack** (`internal/httpserver/server.go:154-213`, `internal/app/app.go:330-355`): `s.publicMiddleware` logger → `metricsReg.Middleware` → `CORSMiddleware` (short-circuits `OPTIONS` before security headers/rate limit) → `SecurityHeadersMiddleware` → `RequestSizeMiddleware` → `RateLimitMiddleware` → `TimeoutMiddleware` (context-only, no `ResponseWriter` race) → `CrossOriginMiddleware` (gated on `CSRFEnabled`!) → `CSRFMiddleware` (gated on `CSRFEnabled`) → `publicMux` → `mux` (duplicate logger → `SessionMiddleware` → `AuditMiddleware`) → `ServeStatic("/", "web/dist")`.
- **Shutdown flaw (`H-05`):** `App.Shutdown` cancels ctx, waits up to `ShutdownTimeout` on `jobs.Shutdown` (which returns early on timeout without waiting for `<-p.done`), and immediately calls `db.Close()`. Neither `mailSvc.Stop()` nor `memTracker.Stop()` is called, and `mailSvc.Stop()` lacks a `WaitGroup`. On `server.Shutdown` failure, deferred `application.Close()` calls `jobs.Shutdown(context.Background())`, which can hang indefinitely.
- **Partial-init cleanup (`L-06`):** If `app.New` fails after launching `jp`/`memTracker`/`mailSvc`, `defer` cancels ctx and closes `db` only (none currently return errors after that point). No custom JSON panic-recovery middleware or `http.Server.ErrorLog`.

### Concurrency, Resource & Quality Findings
- `metrics.statusWriter` lacks `Unwrap()`, `Flush()`, `Hijack()`, and a double-`WriteHeader` guard (`L-01`). Currently mitigated on `/mcp` by `Stateless: true, JSONResponse: true`.
- `metrics.RecordMCPToolCall` stores unbounded `tool + "|" + status` map keys (`H-09`).
- `email.Service.SetJobPool` writes `s.jobPool` without `s.mu` (`M-19`).
- `mail.Service.PollAll` and manual `PollWorkspace` can poll/refresh the same OAuth connection concurrently (`M-14`).
- `workflows.Repository.Update` overwrites `run_count`/`success_count`/`failure_count`/`last_run_at` from stale snapshot, racing `RecordResult`.
- `jobs.Pool` counts only panics as `failed`, drops queued jobs silently on cancel, and `Submit()` is a no-op (`M-23`).
- `memtrack` reports `runtime.MemStats.HeapSys` as `RSSBytes`, lacks `interval <= 0` guard, and `Stop()` panics on double-close (`M-22`).
- `logging.New()` never wires `RedactAttr` into `slog.HandlerOptions.ReplaceAttr` (`M-26`).
- `cmd/imapstub/main.go:77-83` mutates `mm.Messages` without a mutex (dev-only stub).
- `ServeStatic` calls `os.OpenRoot(fsPath)` per static/404 request instead of once at startup (`I-04`).

---

## 6. CRM Business Functionality Review

| Feature | Backend Status | Frontend Status | Key Verified Notes & Gaps |
|---|---|---|---|
| **Companies** | Working (except converted NULL rows `C-01`) | Working (minor bugs) | CRUD + archive + CSV. `OwnerID` validated in `references.go`. Invalid `is_client` query param silently parsed as `false`. |
| **Contacts** | Working (except converted NULL rows `C-01`) | Working (minor bugs) | CRUD + archive + CSV. `OwnerID` unvalidated (`H-04`). `FindDuplicate` ignores `firstName`/`lastName`, unused on Create/Import (`L-07`). |
| **Leads** | Working (except conversion output `C-01`) | Working (minor bugs) | CRUD + archive + atomic tx conversion + CSV. `Convert` maps `"lead already converted"` to `400` instead of `409`. `Update` lets caller set/revert `status="converted"`. `company_id` missing from form. |
| **Deals & Pipelines** | Partial | Partial | CRUD + archive + pipeline list (`GET /api/v1/pipelines`). **`deals.Update` never sets `won_at`/`lost_at` (`M-04`)**. Archived pipelines still returned/defaulted (`M-08`). CSV omits `amount` (`M-18`). |
| **Tasks** | Working (except ref bug `H-04`) | Working | CRUD + archive + complete + CSV. `Task.ProjectID` ref check bypassed when `RelatedType="project"` (`H-04`). `AssigneeID` unvalidated. `created_by` silently ignored (safe). |
| **Projects** | Working | Working | CRUD + archive + CSV. `OwnerID` unvalidated (`H-04`). |
| **Calendar** | Working | Working | CRUD + archive + CSV. `MeetingURL` lacks scheme validation (`L-08`). `calendar_events.create` MCP schema omits required `end_time` (`M-02`). |
| **Emails & Templates** | Partial | Partial | Draft CRUD, human-only approve (bypassed by OAuth `H-01`), SMTP w/ TLS+SSRF+header checks, retry. `parseAddresses` breaks quoted commas (`M-19`), stuck `queued` on enqueue error (`M-19`), `ApplyTemplate` does no variable substitution, `EmailRepository.Delete` omits `AND status='draft'` (`M-06`). |
| **Mail / IMAP / Inbox** | Partial | Partial | IMAP sync, Google OAuth, inbox list/get/flag, click allowlist. Missing authz on `BeginOAuthConnect` (`H-02`), `isAuthError` `"no "` bug (`H-08`), no PKCE / concurrent poll race (`M-14`), `UpdateConnection` can't disable `UseTLS`, Inbox/Unread show archived (`M-24`), tracking bugs (`M-15`), Gmail OAuth cannot send SMTP (no XOAUTH2). |
| **Dashboard** | Partial | Working | SQLite aggregates (`DashboardInsights` handles currencies + legacy timestamps). `DashboardTotals` mixes currencies & integer-truncates (`M-05`). `RecentActivity` always `[]`; `Stage.Color` always `""`; duplicate stage rows per currency (`M-05`). |
| **Workflows** | Stub / Partial | Partial | CRUD + manual execute + **`delay` only**. All 6 `action` types, `condition`, `webhook`, `mcp_call` return `ErrNotConfigured`. Triggers (`schedule`, `event`, `webhook`) unwired. No cancel API. Delay blocks worker up to 24h (`H-07`). |
| **Integrations** | Stub / Partial | Partial | CRUD + AES-GCM credentials + sync logs. **`Sync` and `Test` return `ErrNotConfigured`** (`M-17`). SSRF check inspects only `config["urls"]`. UI omits `last_error` and never calls `listLogs`. |
| **Webhooks** | Stub / Partial | Partial | CRUD + SSRF + HMAC-signed `Test`. **No event dispatch anywhere**; `RecordTrigger` never called; secret fallback bug (`M-16`). |
| **Activities / Notes / Attachments / Saved Views** | **Not Implemented** | **Not Implemented** | Tables exist in `00002_core_schema.sql`; **zero repos, services, REST routes, MCP tools, or UI pages** (`/activity` redirects to `/audit`). |
| **Customer 360** | **Not Implemented** | **Not Implemented** | No unified Customer 360 table, endpoint, MCP tool, or page exists. |
| **CSV Import / Export** | Partial | Partial (exports current page only) | Formula neutralization works; backend drops `deals.amount` & `leads.lead_score`, corrupts `tags`/`attendee_ids`, omits `id`/`custom_fields`, returns `500` on `ErrScopeDenied` (`M-18`). |
| **Backup / Restore** | Partial | Partial | Workspace-scoped restore works with allowlist, but lacks FK workspace validation, `trusted_schema=OFF`, pre-lock mem cap (`H-06`), atomic backup snapshot/`no-store` (`M-26`), and UI confirmation (`M-25`). |

---

## 7. REST API and OpenAPI Review

### Critical Drift (`M-01`)
`api/openapi/openapi.yaml` (`info.version: 0.1.0`, not served by the app) is severely out of sync with `internal/app/app.go`:
- **Breaking path mismatch:** Spec declares `POST /api/v1/{companies,contacts,leads,deals,tasks,projects}`. Server registers **`POST /api/v1/{entity}/create`** (`internal/app/app.go:414,419,424,431,436,442`). Sending `POST /api/v1/companies` hits `List` and returns **`405 method_not_allowed`**.
- **Missing security metadata:** Zero `components.securitySchemes` or `security` blocks (only `/api/v1/pipelines` mentions auth/scopes in description).
- **Missing query parameters:** `GET /api/v1/deals` omits `category`, `close_from`, `close_before`, `inactive_before`; `GET /api/v1/tasks` omits `active_only`, `due_after`, `unscheduled`, `due_before`, `due_on`; `GET /api/v1/projects` omits `priority`.
- **Schema/status mismatches:** `DealCreate` marks `pipeline_id`, `stage_id`, `currency` required (service requires only `name`); `Limit` says `1..200` (server silently clamps); `Id` says `format: uuid` (server accepts arbitrary strings); `400/401/403/405/500` omitted across most routes.
- **~65+ registered routes completely absent from OpenAPI:** auth (`login`, `register`, `logout`, `me`, `admin/settings/password`), `/metrics`, `/api/v1/search`, `/api/v1/dashboard/metrics`, `/leads/{id}/convert`, `/tasks/{id}/complete`, all emails & templates, calendar, all 14 CSV export/import routes, workflows & executions, integrations & credentials/sync/test/logs, webhooks & test, mail OAuth/connections/sync/inbox & `/t/o/{token}`, `/t/c/{token}`, MCP & OAuth 2.1 (`/.well-known/*`, `/oauth/*`, `/api/v1/mcp/*`), all 15 `/api/v1/admin/*` routes, and agents/API keys.

### Other REST API Observations
- List handlers silently ignore `strconv.Atoi`/`ParseBool` errors (`?is_client=invalid` → `false`, invalid `limit`/`offset` → `0`) (`L-03`).
- `GET /api/v1/search` returns `"results": null` when `q == ""` (`internal/httpserver/search_handler.go:39`).
- `email-templates/{id}` (`app.go:446`) defaults unknown HTTP methods (e.g., `POST`/`PUT`) to `GetTemplate` instead of `405`.
- `LeadHandler.Convert` returns `400` instead of `409` on already-converted lead.
- `Admin` routes comment at `app.go:534` misleadingly says `(public for monitoring)` — they are actually on protected `s.mux`.
- `app.go:394` mounts user `ChangePassword` under `/api/v1/admin/settings/password`.
- `internal/httpserver/server.go:191-200` method-mismatch fallback behavior (`404` vs `405` on method-constrained Go 1.27 ServeMux patterns): **NEEDS VERIFICATION**.

---

## 8. MCP Server and AI Agent Integration Review

### Transport & Authentication (`internal/mcp/server.go`, `internal/app/app.go:770-820`)
- Uses `github.com/modelcontextprotocol/go-sdk v1.8.0` with `StreamableHTTPOptions{Stateless: true, JSONResponse: true}` — **no server-side session map / session leaks**. `DisableLocalhostProtection` defaults to `false` (protects localhost from DNS rebinding). SDK caps request body at 4 MiB (app caps at 10 MiB).
- Auth order in `handleMCP`: browser session cookie (`SessionMiddleware` on `/api/v1/mcp`) → `Authorization: Bearer <token>` (JWT via `oauthSvc.ValidateAccessToken` or API key via `agentService.ValidateApiKey`).
- **Working guarantees:** Non-nil tool error always produces `CallToolResult{IsError: true}` in `go-sdk@v1.8.0/mcp/tool.go:428-441` (no tool returns success on error, except `search.global` partial skips). `remotePeerIP(r)` strips client-forged `X-Forwarded-For` for MCP audit IP. API keys intersect key scopes with parent agent scopes and check `agent.Enabled`, expiry, and revocation.
- **Defects found:** OAuth tokens set `ActorType: "user"` (`H-01`); `mail.oauth.connect` has no scope check (`H-02`); `admin.*` bypasses `adminEmails` (`H-03`); no `audit_logs` entry on MCP mutations (`M-13`); 10 tools have broken JSON input schemas (`M-02`); `pipelines.create` hardcodes `Category: "open"` on Won/Lost (`M-09`); CORS/CSRF/`WWW-Authenticate`/rate-limit/dropped-filter edge cases (`M-26`); `audit_ip_test.go` tests a local copy helper instead of real middleware (`L-11`); detached `context.Background()` goroutine in `mail.sync` (`H-05`).
- **`response.json` (`I-01`):** Root-level 1-line JSON-RPC `tools/list` output matching all 92 tools in `internal/mcp/tools.go` verbatim (0 extra, 0 missing, 0 secrets). Stray artifact that should be removed.

### Complete Inventory of All 92 Registered MCP Tools (`internal/mcp/tools.go`)

| # | Tool Name | Scope Checked | Target (Shared w/ REST?) | Key Notes / Issues |
|---|---|---|---|---|
| 1–5 | `companies.{list,get,create,update,archive}` | `companies:read` / `:write` | `companySvc.*` (yes) | OK; no `audit_logs` entry |
| 6–10 | `contacts.{list,get,create,update,archive}` | `contacts:read` / `:write` | `contactSvc.*` (yes) | OK; no `audit_logs` |
| 11–15 | `leads.{list,get,create,update,archive}` | `leads:read` / `:write` | `leadSvc.*` (yes) | OK; no `audit_logs` |
| 16 | `leads.convert` | `leads:write` + conditional `contacts`/`companies`/`deals:write` | `leadSvc.Convert` (yes) | **Schema bug (`M-02`)**: all 9 fields required. Output poisoned by `C-01`! |
| 17–21 | `deals.{list,get,create,update,archive}` | `deals:read` / `:write` | `dealSvc.*` (yes) | `update` never sets `won_at`/`lost_at` (`M-04`) |
| 22–27 | `tasks.{list,get,create,update,archive,complete}` | `tasks:read` / `:write` | `taskSvc.*` (yes) | `create` ignores `created_by`; `ProjectID` ref bug (`H-04`) |
| 28–32 | `projects.{list,get,create,update,archive}` | `projects:read` / `:write` | `projectSvc.*` (yes) | OK |
| 33 | `search.global` | Per-entity `*:read` (soft-skip) | `searchSvc.Search` (yes) | Hardcoded score `1.0`, swallows errors (`M-07`) |
| 34–35 | `emails.{list,get}` | `emails:read` | `emailSvc.*` (yes) | OK |
| 36 | `emails.create` | `emails:write` | `emailSvc.CreateDraft` (yes) | **Schema bug (`M-02`)**: all 8 fields required |
| 37 | `emails.update` | `emails:write` | `emailSvc.Update` (yes) | Drafts only |
| 38 | `emails.delete` | `emails:write` | `emailSvc.Delete` (yes) | **Hard-deletes** row (returns text `"Email archived"`); repo lacks draft guard (`M-06`) |
| 39 | `emails.approve` | `emails:send` + `ActorType=="user"` | `emailSvc.Approve` (yes) | **OAuth bypass (`H-01`)** |
| 40 | `emails.send` | `emails:send` (+approval if `agent`) | `emailSvc.Send` (yes) | **OAuth bypass (`H-01`)** |
| 41 | `emails.retry` | `emails:send` (+approval if `agent`) | `emailSvc.RetryFailed` (yes) | **OAuth bypass (`H-01`)** |
| 42–43 | `emails.templates.{list,get}` | `emails:read` | `emailSvc.*` (yes) | OK |
| 44 | `emails.templates.create` | `emails:write` | `emailSvc.CreateTemplate` (yes) | **Schema bug (`M-02`)**: all 4 fields required |
| 45 | `emails.templates.update` | `emails:write` | `emailSvc.UpdateTemplate` (yes) | OK |
| 46 | `emails.templates.delete` | `emails:write` | `emailSvc.ArchiveTemplate` (yes) | **Hard-deletes** (text says `"archived"`) |
| 47 | `emails.templates.apply` | `emails:read` + `emails:write` | `emailSvc.ApplyTemplate` (yes) | **Schema bug (`M-02`)**: all 6 fields required; no variable substitution |
| 48 | `mail.connections.list` | `integrations:read` | `mailSvc.ListConnections` (yes) | Secrets stripped |
| 49–50 | `mail.connections.{create,update}` | `integrations:write` | `mailSvc.*` (yes) | **Schema bug (`M-02`)**: all 11 fields required (incl. unused `id`); SSRF-blocked |
| 51–52 | `mail.connections.{delete,test}` | `integrations:write` | `mailSvc.*` (yes) | Pinned dial + TLS/STARTTLS |
| 53 | `mail.sync` | `emails:send` (inline) | `mailSvc.PollWorkspace` async (yes) | Detached `context.Background()` (`H-05`); async errors unseen; stale comment |
| 54 | `mail.oauth.providers` | `integrations:read` (inline) | `mail.Providers()` (direct) | OK (no secrets leaked) |
| 55 | `mail.oauth.connect` | **NONE** | `mailSvc.BeginConnect` (yes) | **Authz bypass (`H-02`)** |
| 56 | `inbox.list` | `emails:read` | `mailSvc.ListInbound` (yes) | **Schema bug (`M-02`)**: all 8 fields required |
| 57 | `inbox.get` | `emails:read` | `mailSvc.GetInbound` (yes) | OK |
| 58 | `inbox.mark` | `emails:write` | `mailSvc.UpdateInboundFlags` (yes) | **Schema bug (`M-02`)**: all 5 fields required |
| 59 | `emails.tracking` | `emails:read` | `mailSvc.GetTracking` (yes) | Timestamps decoding bug (`M-15`) |
| 60–61 | `calendar_events.{list,get}` | `calendar:read` | `calendarSvc.*` (yes) | OK |
| 62 | `calendar_events.create` | `calendar:write` | `calendarSvc.Create` (yes) | **Inverse schema mismatch (`M-02`)**: `end_time` omitted from `required` |
| 63–64 | `calendar_events.{update,delete}` | `calendar:write` | `calendarSvc.*` (yes) | `delete` soft-archives |
| 65–66 | `workflows.{list,get}` | `workflows:read` | `workflowSvc.*` (yes) | OK |
| 67–68 | `workflows.{create,update}` | `workflows:write` | `workflowSvc.*` (yes) | `steps[]` requires all 5 fields (`M-02`) |
| 69 | `workflows.delete` | `workflows:write` | `workflowSvc.Archive` (yes) | Soft-archives |
| 70 | `workflows.execute` | `workflows:execute` | `workflowSvc.Execute` (yes) | **Schema bug (`M-02`)**; only `delay` works (`H-07`) |
| 71–72 | `workflows.executions.{list,get}` | `workflows:read` | `workflowSvc.*` (yes) | `list` silently drops `status` arg (`M-26`) |
| 73–74 | `integrations.{list,get}` | `integrations:read` | `integrationSvc.*` (yes) | `list` silently drops `query` arg (`M-26`) |
| 75–77 | `integrations.{create,update,delete}` | `integrations:write` | `integrationSvc.*` (yes) | SSRF checks only `config.urls` (`M-17`); `delete` archives |
| 78 | `integrations.sync` | `integrations:write` | `integrationSvc.Sync` (yes) | **Stub** — always returns `ErrNotConfigured` (`M-17`) |
| 79–80 | `webhooks.{list,get}` | `webhooks:read` | `webhookSvc.*` (yes) | `list` drops `query` (`M-26`); secrets stripped |
| 81–84 | `webhooks.{create,update,delete,test}` | `webhooks:write` | `webhookSvc.*` (yes) | `create` omits required `secret` (`M-02`); allows `http://`; ignores allowed CIDRs (`M-16`) |
| 85 | `admin.audit_logs.list` | `audit:read` | `adminSvc.ListAuditLogs` (yes) | Bypasses `adminEmails` (`H-03`) |
| 86 | `admin.settings.get` | `settings:read` | `adminSvc.ListSettings` (yes) | Bypasses `adminEmails`; raw unmasked values (`H-03`) |
| 87 | `admin.settings.set` | `settings:write` | `adminSvc.SetSetting` (yes) | **Schema bug (`M-02`)**; bypasses `adminEmails` (`H-03`) |
| 88 | `admin.schema.get` | `admin:read` | `adminSvc.GetSchemaTables` (yes) | Bypasses `adminEmails`; global DB schema (`H-03`) |
| 89 | `admin.stats.get` | `workflows:read`+`integrations:read`+`agents:read` | `adminSvc.Get*Stats` (yes) | Diverges from `admin:read`; bypasses `adminEmails` (`H-03`) |
| 90 | `pipelines.list` | `deals:read` (inline) | `pipelineRepo.List` (direct) | Includes archived pipelines (`M-08`) |
| 91 | `pipelines.create` | `deals:write` (inline) | `pipelineRepo.Create` (direct) | **Bug (`M-09`)**: sets `Category: "open"` on Won/Lost |
| 92 | `pipelines.stages` | `deals:read` (inline) | `pipelineRepo.Get` (direct) | Checks `WorkspaceID` |

*REST endpoints absent from MCP:* `dashboard/metrics`, `agents*`, `api-keys*`, CSV export/import, `integrations/{id}/{credentials,test,logs}`, `mail.connections.get`, `admin/{health,metrics,queues,memory,memory/gc,schema/migrations,workflows,integrations,agents,backup/*,mcp/*}`, `auth/me`, `admin/settings/password`.

---

## 9. Authentication and Authorization Review

- **Owner auth (working basics):** Argon2id (`t=1, m=65536, p=4`), dummy hash timing equalization for unknown email, 256-bit random session token stored SHA-256-hashed, `HttpOnly` + `SameSite=Lax` + `Secure` (`|| r.TLS != nil`) cookie, expired session purge on login, optimistic-lock `ChangePassword` tx revoking other sessions, `OwnerBootstrap` no-op if `users` non-empty.
- **Agents & API keys:** Format `"crm_" + hex(24 random bytes)`, SHA-256 hash stored, `Hash`/`KeySealed` tagged `json:"-"`, scope intersection with parent agent, `agent.Enabled` and expiry checked on every request. **Defects:** `UpdateApiKey` lost-update race can un-revoke or revert rotated keys (`M-11`), `allowKey` overflow map never evicts and mutates shared rate limit (`L-04`), `CreateMCPKey` grants full `OwnerScopes()` when agent holds them, `RevealApiKey`/`RotateApiKey` check scope but not `ActorType == "user"` at service layer (`L-04`).
- **OAuth 2.1 + PKCE + DCR:** RFC 9728/8414 metadata; `POST /oauth/register` requires logged-in user session (contradicts open DCR implication in README, prevents unauthenticated DCR spam); `GET/POST /oauth/authorize` uses auto-escaped `html/template` + `oauth_consent` double-submit cookie, exact `redirect_uri` match, mandatory PKCE `S256`; atomic single-use `ConsumeAuthorizationCode`; HS256 JWT with `iss`, `sub`, `aud`, `iat`, `exp` (1h), `jti`, `scope`, `client_id`, `workspace_id` + DB liveness check. **Defects:** `ActorType: "user"` (`H-01`), non-atomic refresh rotation race (`M-10`), non-loopback `http://` redirects + plaintext auth codes + no `/oauth/token` throttle + non-constant-time PKCE compare + no JWT header `alg`/`typ` check + `oauth_consent` missing `|| r.TLS != nil` (`L-02`), `LoginPage.tsx` drops `?next=` (`M-03`), `oauthIssuer` defaults to `https://0.0.0.0:8080` (`H-12`).
- **RBAC / Operator allowlist:** Exact-match scopes in `internal/permissions/permissions.go` (deny-by-default). All 15 `AdminHandler` endpoints call `requireAdminScope`, and `/api/v1/mcp/{clients,tokens}` use `RequireAdminRead`/`RequireAdminWrite`. **Exceptions:** `/api/v1/status` and MCP `admin.*` bypass `adminEmails` (`H-03`); empty `adminEmails` fails open in non-`production` envs (`C-02`).

---

## 10. Database and Data Integrity Review

- **Engine:** `modernc.org/sqlite v1.60.1`, pure Go, no `sqlc`. Default pool `MaxOpenConns: 4` (`internal/config/config.go:95`).
- **Working basics:** Escaped `file:///` URI with query-string `_pragma=foreign_keys(1)` and `busy_timeout`, mandatory WAL mode, safe legacy filename detection, `sync.Once` `Close()` with `wal_checkpoint(TRUNCATE)`. Embedded migrations `00001`–`00016` run via Goose. `LeadRepository.ConvertWithRelations`, `EmailRepository.{ClaimForSending,QueueForSending,QueueRetry}`, and `MailRepository.ConsumeOAuthState` use proper atomic updates/transactions. No `r.db` calls inside `*sql.Tx` closures (deadlock-safe at `MaxOpenConns=1`).
- **Confirmed defects:**
  - **CRITICAL:** `lead_conversion.go` NULL inserts vs plain-`string` scans (`C-01`).
  - **HIGH:** `references.go` `Task.ProjectID` collision & missing non-`Company` `OwnerID`/`AssigneeID` checks (`H-04`).
  - **MEDIUM:** Missing `workspace_id` WHERE predicates on single-record repo ops and empty-workspace list ops, `UpdateInboundFlags` returning cross-tenant row if unguarded, `EmailRepository.Delete` deleting non-drafts (`M-06`).
  - **MEDIUM:** Archived pipelines still queried/defaulted/accepted (`M-08`).
  - **MEDIUM:** Migration `00016` duplicate case-email upgrade crash risk, `00009`/`00014` Down gaps, inconsistent timestamp formats (`time.Time` vs `RFC3339` vs `datetime('now')`), ignored `db.Config` fields (`CacheSizeKiB`, `MmapSizeBytes`, `PRAGMAForeignKeys`), missing schema FKs (`workspace_id` on `00001`/`00002`/`00011`, `sessions.user_id`, `tasks.project_id`, `deals.lead_id`, `email_events.*`, `oauth_*`), zero `CHECK` constraints, `inbound_messages` `UNIQUE(connection_id, uid)` omitting `mailbox`, unused `audit_events` table, missing indexes (`M-26`).
  - **MEDIUM:** Dead/buggy `createFTS5Triggers` fallback in `internal/db/migrate.go` omits `rowid` (safe only because `00008` creates them first with `IF NOT EXISTS`).
  - **LOW:** Unescaped SQL `LIKE` wildcards `%`/`_` (`L-05`), raw `json.Marshal(nil)` writing `"null"` (`L-06`), `PipelineRepository.Default` TOCTOU (`L-07`), `lead_conversion` omits `lead.OwnerID` (`L-07`), inconsistent soft-archive columns (`archived_at` vs `is_archived` vs `revoked_at` vs none).

---

## 11. Frontend Review

- **Structure & Build:** React 19.3.1, TS 7.0.2, Vite 8.3.6, `createBrowserRouter`, all 23 pages lazy-loaded via `React.lazy()`. Zero dead internal routes. **Unused deps:** `@astryxdesign/{cli,core,theme-neutral}`, `@stylexjs/stylex`, `framer-motion` (0 imports). **Duplicate root files:** `base.css`/`tokens.css` diverged from `web/src/` copies. **Dead UI code:** 20/30 exports in `components.tsx` (1,566 lines), 3 unused assets in `web/src/assets/`, unused helpers in `CrmUI`/`WorkUI`/`AutomationUI`, unused `api.ts` methods. `tsconfig.app.json` leaves `noUnusedLocals`/`noUnusedParameters`/`erasableSyntaxOnly` false.
- **Security (solid):** Zero `dangerouslySetInnerHTML`, `innerHTML`, `eval`, `javascript:` URLs, or `localStorage` tokens. Email HTML preview uses `<iframe sandbox="" referrerPolicy="no-referrer">` with strict document CSP. External `target="_blank"` links carry `rel="noopener noreferrer"`. `safeInternalPath` blocks open redirects. Client CSV export escapes formulas.
- **Confirmed bugs:**
  - `LoginPage.tsx:17-21` drops `?next=` from `/oauth/authorize` (`M-03`).
  - `MailInboxPage.tsx:593-601` omits `is_archived: false` in Inbox/Unread and filters "Video & media" client-side per page (`M-24`).
  - Dropdowns silently clamped (`limit: 1000` → 200 on Contacts/Deals; no limit → 25 agents in `McpConnectionsPage`); multi-step Send/Reply creates duplicate drafts on partial failure; `SettingsPage` Restore has no confirmation dialog; `DealsPage` resets filters on URL clean; `WorkflowsPage` calls `crypto.randomUUID()` (fails on HTTP LAN) and maps execution workflow names from current page of 12; page-only client-side sorting; `AgentsPage`/`WebhooksPage` mask errors as empty states; redundant `/auth/me` calls (2–3x per mount); `useAdminData` never wires `AbortController.signal` (`M-25`).
  - Accessibility & minor UI (`L-09`): nested `<button>` inside `<div role="button">` (`EmailsPage:717`, `MailInboxPage:913`), incomplete ARIA tablist (`McpConnectionsPage:379`), mouse-only clickable `<tr>`, non-form drawers disabling Enter/validation, file inputs not reset on cancel/error, `"CalDAV"` false claim on `HomePage.tsx:1442`.

---

## 12. Search Review

SQLite FTS5 powers `/api/v1/search` and `search.global` across 6 tables (`companies`, `contacts`, `leads`, `deals`, `tasks`, `projects`) with parameterized `MATCH` and `"word"*` prefix quoting joined by `AND`. Per-entity `permissions.Authorize(actor, entity+":read")` and `workspace_id` + `archived_at IS NULL` joins are enforced.

**Confirmed defects (`M-07`):**
1. **Cross-entity ranking broken:** All 6 SQL queries return literal `1.0` as score; `sortByScore` is a no-op, so `companies` fill `Limit` and crowd out later entities.
2. **Truncated `Total`:** Computed *after* `allResults[:opts.Limit]`.
3. **SQL `NULL` drops subtitles:** `COALESCE(c.domain || ' ' || c.industry, '')` yields `NULL` when either column is `NULL` (same in contacts/leads).
4. **Silent error swallowing:** DB/FTS errors and unauthorized entity checks `continue` silently (returns empty success even with 0 scopes).
5. **Dead/stale FTS:** `emails_fts` and `workflows_fts` (`00006`) are never queried; archived rows stay in `fts_*` forever (filtered post-`MATCH`); `leads.qualification`, `tags`, `custom_fields`, and company contact fields are unindexed; `00004` falsely claims `external content mode`.
6. **Dead fuzz test:** `FuzzSearchQuery` leaves `Actor` empty, so it executes **0** queries.
7. **Other:** Returned `url` overwrites `/entity/id` with `/api/v1/entity/id`; no `Offset` pagination; `SearchOptions.Workspace` ignored; `SearchHandler` returns `null` on empty `q`.

---

## 13. Security Review

### Automated Static & Vulnerability Scans Executed
- **`go vet ./...`**: PASS (exit 0)
- **`staticcheck ./...`**: PASS (exit 0, 0 findings)
- **`govulncheck ./...`**: **FAIL (exit 3) — 6 reachable Go `1.27.4` standard-library vulnerabilities** (0 third-party module vulnerabilities; all 6 fixed in `go1.27.5`):
  - `GO-2026-7052` — Excessive CPU in `net/http/httputil` ReverseProxy trailers (`http2@go1.27.4`)
  - `GO-2026-7051` — Excessive CPU in IDNA processing (`net/http@go1.27.4`)
  - `GO-2026-7049` — HTTPS proxy HTTP/2 connection pooled under target authority (`net/http@go1.27.4`)
  - `GO-2026-7039` — Small field names pin large `Content-Disposition` headers (`mime/multipart@go1.27.4`)
  - `GO-2026-7038` — Excessive memory from unused JSON decode errors (`encoding/json@go1.27.4`)
  - `GO-2026-7037` — Excessive allocations in media type parsing (`net/http`, `mime/multipart`)
- **`gosec ./...`** (53 findings across 99 files / 25,822 lines; note `docs/security-review-2026-11-10.md` claimed 17):
  - `17 G202 (MED)` / `1 G201 (MED)`: dynamic SQL assembly (reviewed in `internal/repository/*` — all allowlisted identifiers + bound params; **no SQLi**).
  - `8 G104 (LOW)`: unhandled `rows.Close()` / `out.Close()` errors (e.g., `admin_handlers.go:729,733`, `dashboard_insights.go:104,110,129`, `migrate.go:68,74`).
  - `7 G115 (HIGH)`, `6 G124 (MED)`, `3 G304 (MED)`, `2 G117 (MED)`, `2 G120 (MED)`, `1 G103 (LOW)`: integer conversion / cookie / file path / marshaling / form-parse warnings (not individually triaged beyond key checks).
  - `1 G402 (HIGH)` (`internal/service/mail/service.go:675`): **True positive** — `CRM_MAIL_INSECURE_SKIP_VERIFY=1` bypasses `config.Config.Validate()` TLS refusal (`M-20`).
  - `1 G118 (HIGH)` (`internal/mcp/tools.go:1143`): **True positive** — detached `context.Background()` goroutine in `mail.sync` (`H-05`).
  - `2 G101 (HIGH)` (`mail/oauth.go:38`, `repository/agents.go:21`): **False positives** (public Google URLs & SQL column names).
  - `1 G710 (MED)` (`mail_handlers.go:293`): **Mitigated** (allowlisted click target check in `RecordEvent`).
  - `1 G706 (LOW)` (`cmd/imapstub/main.go:140`): dev-only stub.

### Confirmed Security Controls (Working)
- Zero SQL injection; zero DOM XSS; zero `localStorage` tokens; strict `os.OpenRoot` static serving.
- DNS-pinned IP dialing + redirect re-validation + bounded response reader + TLS >= 1.2 on outbound HTTP/IMAP/SMTP (except explicit `CRM_MAIL_INSECURE_SKIP_VERIFY=1`).
- Click tracking open-redirect allowlist enforced (`track_click_test.go`).
- `POST /oauth/register` gated by authenticated human session; PKCE `S256` mandatory; `oauth_consent` cookie double-submit + auto-escaped template.
- Email HTML sandboxed iframe + strict CSP; email header CR/LF rejection + `mail.ParseAddressList` validation.

### Confirmed Security Weaknesses
Covered in Section 19: `C-02`, `H-01`, `H-02`, `H-03`, `H-04`, `H-06`, `H-07`, `H-09`, `H-10`, `H-11`, `H-13`, `M-10`, `M-11`, `M-12`, `M-13`, `M-14`, `M-18`, `M-19`, `M-20`, `L-02`, `L-04`, `L-08`, `L-12`.

---

## 14. Performance and Resource Usage

**Runtime memory and latency measurements: `NOT VERIFIED — NO LIVE RUNTIME BENCHMARK EXECUTED`** (audit-only; no server started, no load test run, no `web/node_modules` for bundle size check).

Documented targets (`< 250 MiB` normal, `< 400 MiB` heavy, `< 500 MiB` ceiling) **cannot be confirmed or refuted** from static inspection alone.

Static performance & resource risks identified:
- **`memtrack` measures `HeapSys`, not OS RSS (`M-22`)**, under-counting stacks, SQLite/mmap, and C/off-heap allocations.
- **Argon2id + mmap headroom:** `passwordSlots` permits 2 concurrent 64 MiB derivations (`128 MiB` transient spikes) alongside `64 MiB` SQLite mmap and `GOMEMLIMIT=400MiB` inside a `512 MiB` Compose limit.
- **Unbounded in-memory maps:** `metrics.mcpCount`/`mcpSum` (`H-09`), `credentialThrottle.byKey` (`M-12`), `agents.keyLimits` (10k cap without eviction, `L-04`).
- **CSV export RAM buffering:** `collectExportPages` buffers up to `100,000` structs before writing byte 1 (`M-18`).
- **Pre-lock upload spike:** `BackupImport` calls `ParseMultipartForm(100<<20)` before acquiring `importMu` (`H-06`).
- **IMAP polling overhead:** Fetches `BODY[]` (up to 4 MiB each × 50 messages = 200 MiB/poll/connection) every 60s even for already-ingested UIDs; no multipart depth/aggregate cap (`M-14`).
- **Frontend:** N+1 HTTP calls in `useWorkNames` (`work-data.ts:12`), up to 5,000-row sequential loads in `loadWorkBoard`/`loadCalendarRange`, un-debounced searches on 6 pages (`L-10`). `React.lazy()` code-splitting is properly implemented on all 23 pages.

---

## 15. Deployment and Self-Hosting Review

- **`Dockerfile`:** 3-stage non-root (`crm:1000`) build, `EXPOSE 8080`, `CRM_ENV=production`. **Defects:** `golang:1.26.0-alpine` vs `go 1.27.4` (`H-14`); unnecessary `gcc/musl-dev/sqlite-dev/sqlite-libs/CGO_ENABLED=1` for pure-Go `modernc.org/sqlite`; redundant `COPY web/dist` in `go-builder` and `COPY db/migrations` in `runtime`; unused `ARG COMMIT`; `chown -R crm:crm /app` lets runtime user overwrite its own binary; `HEALTHCHECK` hits `/health` instead of `/ready` (`L-13`).
- **`docker-compose.yml`:** Loopback-only bindings (`127.0.0.1:{8080,9090,3000,3100}`). **Defects:** fails to boot in production (`C-03`); missing `CRM_OAUTH_ISSUER` → `https://0.0.0.0:8080` (`H-12`); deprecated `version: '3.8'`; unpinned `:latest` / `:alpine` tags; missing `read_only`, `cap_drop: [ALL]`, `no-new-privileges`, `condition: service_healthy`; `GRAFANA_PASSWORD` absent from `.env.example`; no automated backup job (`L-13`).
- **`nginx/conf.d/crm.conf`:** TLS 1.2/1.3, HSTS, `proxy_buffering off`. **Defects:** exposes `/metrics` (`H-10`); single peer-IP rate-limit/login-throttle bucket (`H-11`); `client_max_body_size 10m` blocks 10–50 MiB imports; `return 301 https://$host$request_uri;` reflects untrusted `Host`; HSTS lacks `includeSubDomains`; no `server_tokens off` (`L-13`).
- **`k8s/`:** Correctly uses `replicas: 1`, `strategy: Recreate`, `ReadWriteOnce` PVC, `automountServiceAccountToken: false`, UID 1000. **Defects:** missing `CRM_OAUTH_SECRET` / `CRM_SECURITY_ADMIN_EMAILS` + placeholder non-hex `CRM_ENCRYPTION_KEY` (`C-03`); `kustomization.yaml` strips `crm:` image prefix + unexpanded `${VERSION}` (`H-16`); `PodDisruptionBudget` `minAvailable: 1` blocks node drains (`H-16`); `NetworkPolicy` blocks Prometheus scrape & outbound SMTP/IMAP/HTTPS (`H-15`); hardcoded `storageClassName: fast-ssd` (`L-13`).
- **`monitoring/`:** `crm-overview.json` matches all 7 exported metrics accurately! **Defects:** `prometheus.yml` has only `kubernetes_sd_configs` (broken in Compose), unmounted alerts rule path, 18 dead alert rules referencing non-existent metrics, wrong `namespace`/`pod` labels, `cadvisor` `:10255` over HTTPS, `node-exporter` missing `:9100`, stdout-only logs vs Promtail `/app/logs/*.log` (`H-15`).
- **`Makefile` & `scripts/release.sh`:** `make api` calls nonexistent `api:generate`; `.github/workflows/ci.yml` missing and gitignored; `make migrate` is POSIX-only (`L-14`). `release.sh` fails on missing `mkdir -p`, multi-platform `--load`, `CGO_ENABLED=1` cross-compile, unauthenticated benchmarks, nonexistent `config.example.yaml`, self-hashed checksums (`H-14`).

---

## 16. Documentation Review

Major documentation drift confirmed against source:
- **Embedded SPA claim (FALSE):** `README.md`, `cmd/crm/main.go:3`, `server.go:95`, `Makefile`, `PRD.md`, `Implementaion_Plan.md` claim `web/dist` is embedded; actually disk-served (`I-04`).
- **`.env.example` / `README.md`:** list 4 boot-enforced production vars, omitting `CRM_SECURITY_ADMIN_EMAILS` and `CRM_ENCRYPTION_KEY`; `.env.example:69` falsely calls `CRM_SECURITY_ADMIN_EMAILS` optional; `CRM_OAUTH_ISSUER` undocumented everywhere.
- **`Implementaion_Plan.md` / `PRD.md` / `CHANGELOG.md`:** claim `sqlc`, Vite 5, Go 1.23, Argon2id iterations=3, PWA/service worker, RBAC roles, SSO, 2FA, TanStack Query/Axios/Zustand/Zod, persistent priority/DLQ/retry job queue, K8s HPA, `gosec`/`govulncheck` clean, and 8 missing docs (`Tech.md`, `THREAT_MODEL.md`, etc.).
- **`docs/api-docs.md`:** lists wrong create paths (missing `/create`), 16+ nonexistent endpoints, JWT login response, `X-RateLimit-*` headers, `sk_live_` keys.
- **`docs/admin-guide.md` / `docs/developer-guide.md`:** claim nonexistent `./crm migrate` CLI commands, wrong defaults (`CORS=*`, `COOKIE_SECURE=true`), nonexistent Grafana dashboards, and fictitious `web/src/` layout.
- **`DESIGN.md`:** verbatim auto-extracted Zapier home scrape committed in repo root (`I-02`).
- **`docs/agent-console-ui.md:20`:** says 77 MCP tools (actual: 92). `docs/automation-ui.md:18`: stale claim about missing integration test/logs routes.
- **`docs/security-review-2026-11-10.md` status vs `6394ca5`:** Fixed since then: `CRM_OAUTH_SECRET` & `CRM_SECURITY_ADMIN_EMAILS` required in prod, MCP tool-call logging, webhook secret sealing, integration sync logs, IMAP OAuth/click targets, API key reveal, Go `1.27.4`. Still open: integration `Sync`/`Test` stubs, workflow action stubs, unaudited public auth routes, unvalidated `CRM_ENCRYPTION_KEY` hex format at boot, universal `OwnerScopes()`.
- **`web/AGENTS.md` / `web/GEMINI.md`:** instruct Astryx usage while app uses zero Astryx imports (`I-03`). `web/README.md` is unmodified Vite starter template.

---

## 17. Testing and QA Review

### Commands Executed (Non-Destructive, Cached Go `1.27.4` Toolchain)

| Check | Result | Details |
|---|---|---|
| `go vet ./...` | **PASS** (exit 0) | No issues reported |
| `go test -count=1 ./...` | **PASS** (exit 0) | **186 tests passed across 39 packages** (18 packages with tests passed; 21 packages `[no test files]`) |
| `staticcheck ./...` | **PASS** (exit 0) | 0 issues reported |
| `gosec ./...` | **FAIL** (exit 1) | 53 issues across 99 files (see Section 13 triage) |
| `govulncheck ./...` | **FAIL** (exit 3) | **6 reachable Go `1.27.4` stdlib vulnerabilities** (fixed in `1.27.5`) |
| `go test -race ./...` | **NOT VERIFIED** | `gcc` unavailable on PATH (Windows host) |
| `web`: `typecheck` / `lint` / `build` | **NOT VERIFIED** | `web/node_modules` not installed; audit-only prohibited `npm install` |

**Packages with passing tests (18):** `internal/app` (6.6s), `internal/auth` (9.2s), `internal/config` (2.9s), `internal/db` (8.7s), `internal/httpserver` (11.3s), `internal/jobs` (2.5s), `internal/jsonutil` (3.0s), `internal/mcp` (1.5s), `internal/memtrack` (6.1s), `internal/metrics` (2.7s), `internal/processmetrics` (2.2s), `internal/repository` (11.3s), `internal/security` (4.4s), `internal/service/email` (4.0s), `internal/service/mail` (10.5s), `internal/service/oauth` (5.2s), `internal/service/search` (4.7s), `internal/service/webhooks` (6.6s). *(Remaining 21 packages report `[no test files]`: `cmd/crm`, `cmd/imapstub`, `db/migrations`, `internal/logging`, `internal/model`, `internal/oauthscopes`, `internal/permissions`, `internal/service`, `internal/service/{admin,agents,calendar,companies,contacts,dashboard,deals,integrations,leads,projects,tasks,workflows}`, `internal/uuid`.)*

### Test Quality Weaknesses
- **False-confidence tests:**
  - `internal/repository/lead_conversion_test.go` asserts raw `SELECT COUNT(*)` and never calls `companyRepo.Get`/`contactRepo.Get`/`dealRepo.Get` → missed **`C-01`**.
  - `internal/service/search/fuzz_test.go` never populates `Actor` → executes **0** queries (`M-07`).
  - `internal/mcp/audit_ip_test.go` tests a local copy helper rather than `NewServer` middleware (`L-11`).
  - `internal/httpserver/backup_import_isolation_test.go` (and parts of `backup_import_validation_test.go`, `credential_throttle_test.go`) assert on **source-text strings**, not runtime behavior (`L-11`).
  - `internal/memtrack/memtrack_test.go` logs instead of failing on `RSSBytes == 0` / unchanged `GCCount`.
  - `internal/config/config_test.go` doesn't assert error text mentions `oauth_secret`.
- **Zero test runner in `web/`** (no Vitest/Playwright/Jest).
- **Major untested areas:** 10 of 14 services, 10 of 30 repos, migration `Up`/`Down` + `00016` duplicate case emails, shutdown lifecycle, OAuth HTTP flow + refresh rotation race, `UpdateApiKey` vs `RevokeApiKey` race, MCP tool schemas & `ActorType`, CSV round-trips, `mail.oauth.connect` authz, `BackupImport` end-to-end.

---

## 18. End-to-End Workflow Verification

| Workflow | Status | Verified Path & Exact Failure Point |
|---|---|---|
| **A. Contact creation** | **WORKS (static trace + REST test)** | `ContactsPage` → `POST /api/v1/contacts/create` → CSRF + Session + Audit → `contacts.Service.Create` → `validateEntityReferences` → SQLite → response → UI. *Minor caveats:* `OwnerID` unvalidated (`H-04`); non-form drawer lacks Enter submit; client CSV omits `id`/`custom_fields`. |
| **B. Lead management & conversion** | **BROKEN at post-conversion read (`C-01`)** | Create/Update/Assign/Status work; `POST /api/v1/leads/{id}/convert` executes atomic tx, **but** inserts `NULL` into `companies`/`contacts`/`deals` columns scanned as plain Go `string`, breaking subsequent `Get`/`List` on converted records. Duplicate conversion returns `400` instead of `409`. |
| **C. Deal & pipeline management** | **PARTIALLY BROKEN (`M-04`, `M-08`, `M-09`, `M-18`)** | Create/List/Assign work; moving deal to Won/Lost via `PATCH /api/v1/deals/{id}` **never sets `won_at`/`lost_at`**, dropping won deals from `SalesCycleDays`/`WonThisMonth`/`Revenue`. Archived pipelines still appear. MCP-created pipelines mark Won/Lost as `"open"`. CSV drops `amount`. |
| **D. Agent MCP interaction** | **PARTIALLY BROKEN (`H-01`, `H-02`, `H-03`, `M-02`, `M-13`)** | API-key agent → `/mcp` → stateless Streamable HTTP → tool discovery (92 tools) → shared service → SQLite works for simple schemas (`companies.*`, `contacts.*`, `deals.list`, etc.). **Breaks on:** 10 tools with over-required JSON schemas (`M-02`), `integrations.sync` / non-delay `workflows.execute` stubs, `admin.*` missing `adminEmails` (`H-03`), `mail.oauth.connect` missing scope (`H-02`), OAuth JWT bypassing email approval (`H-01`), no `audit_logs` write (`M-13`). |
| **E. OAuth 2.1 agent authorization** | **PARTIALLY BROKEN (`M-03`, `H-01`, `H-12`, `M-10`)** | Discovery → authenticated DCR → `/oauth/authorize` (PKCE `S256`) → `/oauth/token` → scoped JWT → DB liveness check/revoke exist. **Breaks on:** logged-out browser flow drops `?next=` in `LoginPage.tsx` (`M-03`); Docker/K8s default issuer is `https://0.0.0.0:8080` (`H-12`); OAuth tokens get `ActorType: "user"` (`H-01`); refresh rotation is non-atomic (`M-10`). |
| **F. Search** | **PARTIALLY BROKEN (`M-07`)** | `WorkspaceShell` (debounced 220ms) → `GET /api/v1/search?q=...` → FTS5 `MATCH` → UI works for single-entity hits, **but** hardcoded `1.0` score crowds out later entities, `Total` is post-truncation, SQL `NULL` drops subtitles, errors are swallowed, and `emails_fts`/`workflows_fts` are unused. |
| **G. Application lifecycle** | **PARTIALLY BROKEN (`C-03`, `H-05`)** | Local dev startup/migrations/listen/serve work (`go test` verified). **Breaks on:** Compose/K8s production boot (`C-03`), graceful shutdown closing DB before `jobs`/`mailSvc`/`mail.sync` stop (`H-05`), and potential hang in `jobs.Close()` if `server.Shutdown` errors. |

---

## 19. Confirmed Findings

*Every finding below is verified directly from repository source or executed tool output. Recommendations are separated in Section 20 for non-defect improvements.*

### CRITICAL (3)

#### `C-01` — Lead conversion inserts SQL `NULL`s scanned as plain `string`, crashing `Get`/`List`
- **Severity:** CRITICAL | **Confidence:** CONFIRMED | **Category:** Database / CRM Data Integrity
- **Affected:** `internal/repository/lead_conversion.go:46,64,116`, `internal/repository/companies.go:220-258`, `internal/repository/contacts.go:240-290`, `internal/repository/deals.go:315-380`, `db/migrations/00002_core_schema.sql:6-130`
- **Explanation & Evidence:** `ConvertWithRelations` omits nullable columns (`companies`: `domain, industry, size_band, website, phone, email, address, owner_id`; `contacts`: `owner_id`; `deals`: `source, lost_reason`), inserting SQL `NULL`. `scanCompany`, `scanContact`, and `scanDeal` scan those columns into plain Go `string`, producing `sql: Scan error ... converting NULL to string is unsupported`. (`lead_conversion_test.go` missed it by running raw `SELECT COUNT(*)`.) Same plain-string scan pattern affects nullable columns in `agents.go`, `calendar.go`, `emails.go`, `integrations.go`, `webhooks.go`, and `tasks.go`.
- **Repro:** Convert a lead with `company_name` or `deal_name`, then call `GET /api/v1/companies`, `GET /api/v1/contacts`, or `GET /api/v1/deals`.
- **Impact:** Permanently breaks listing/fetching converted companies, contacts, and deals (and pages displaying them) until rows are manually updated in SQLite.
- **Fix:** Insert `''` (or make columns `NOT NULL DEFAULT ''`) in `ConvertWithRelations` and use `sql.NullString`/`*string` in all repository scan helpers; add repository round-trip assertions to `lead_conversion_test.go`.

#### `C-02` — Open signup + empty `CRM_SECURITY_ADMIN_EMAILS` + `OwnerScopes()` enables full DB exfiltration in non-`production` envs
- **Severity:** CRITICAL | **Confidence:** CONFIRMED | **Category:** Auth / Authorization / Multi-Tenant Isolation
- **Affected:** `internal/httpserver/auth_handlers.go:194`, `internal/auth/auth.go:65-67,413`, `internal/httpserver/admin_handlers.go:588-605,630-671`, `internal/config/config.go:277-304`, `internal/app/app.go:297-299,319-324`
- **Explanation & Evidence:** `POST /api/v1/auth/register` is unconditionally public. `SessionMiddleware` grants every user full `OwnerScopes()` (incl. `admin:read`, `admin:write`). `requireAdminScope` skips the allowlist whenever `len(h.adminEmails) == 0`. `config.Validate()` enforces `admin_emails`, `oauth_secret`, secure cookies, CSRF, and non-localhost CORS only when `strings.EqualFold(c.Server.Env, "production")`. Default `development`, `staging`, or any non-`production` string skips all of these.
- **Repro:** On a `CRM_ENV=development` or `staging` instance without `CRM_SECURITY_ADMIN_EMAILS`, `POST /api/v1/auth/register` → `GET /api/v1/admin/backup/download`.
- **Impact:** Any unauthenticated attacker downloads all workspaces' CRM records, Argon2id hashes, session hashes, token hashes, and sealed credentials. In the same modes, missing `CRM_OAUTH_SECRET` derives the HMAC key from `cfg.Database.Path`.
- **Fix:** Fail closed when `adminEmails` is empty; apply strict production gates to every env outside an explicit `development|local|test` allowlist; add `CRM_ALLOW_REGISTRATION=false` toggle.

#### `C-03` — Production Docker Compose and Kubernetes manifests fail to boot
- **Severity:** CRITICAL | **Confidence:** CONFIRMED | **Category:** Deployment / Configuration
- **Affected:** `docker-compose.yml:20-72`, `k8s/deployment.yaml:44,52,69-70`, `internal/config/config.go:292,305,309`, `cmd/crm/main.go:132-139`
- **Explanation & Evidence:** Production startup requires `CRM_OAUTH_SECRET`, `CRM_SECURITY_ADMIN_EMAILS`, non-empty `CRM_ENCRYPTION_KEY`, and non-localhost CORS. `docker-compose.yml` omits `CRM_OAUTH_SECRET`, `CRM_SECURITY_ADMIN_EMAILS`, `CRM_PUBLIC_URL`, `CRM_OAUTH_ISSUER`, and `env_file: .env`, defaults `CRM_ENCRYPTION_KEY` empty, and hardcodes `https://yourdomain.com`. `k8s/deployment.yaml` omits `CRM_OAUTH_SECRET` and `CRM_SECURITY_ADMIN_EMAILS`, sets `CRM_ENCRYPTION_KEY` to literal `"GENERATE_WITH_OPENSSL_RAND_HEX_32"` (passes `main.go:132` then fails every AES-GCM call in `credentials.go`), and sets CORS to `yourdomain.com` vs Ingress `crm.yourdomain.com`.
- **Repro:** Follow `README.md:166-180` (`cp .env.example .env && docker compose up -d`) or apply `k8s/deployment.yaml`.
- **Impact:** Guaranteed boot failure / `CrashLoopBackOff` on documented production installs.
- **Fix:** Wire `env_file` / explicit required `${VAR:?...}` env entries in Compose and K8s secrets; validate `CRM_ENCRYPTION_KEY` as 64-char hex at boot; align CORS origins with Ingress host.

---

### HIGH (16)

#### `H-01` — OAuth 2.1 MCP access tokens assign `ActorType: "user"`, bypassing human-only email approval gates
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** MCP / Authorization
- **Affected:** `internal/service/oauth/service.go:417-422`, `internal/service/email/service.go:273,322,558`
- **Evidence:** `ValidateAccessToken` returns `ActorType: "user"`. `email.Service.Approve` checks `actor.ActorType != "user"`, while `Send` and `RetryFailed` gate approval checks on `actor.ActorType == "agent"`.
- **Impact:** AI agents authenticating via OAuth 2.1 + PKCE with `emails:send` can approve drafts, send unapproved emails, and retry unapproved failed emails (unlike API-key agents which correctly get `"agent"`).
- **Fix:** Assign `ActorType: "agent"` (or a distinct `"oauth_agent"` type checked by human-only gates) in `ValidateAccessToken`.

#### `H-02` — Missing `integrations:write` authorization on `mail.oauth.connect`
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Authorization / Mail OAuth
- **Affected:** `internal/httpserver/mail_handlers.go:333-353`, `internal/mcp/tools.go:1172-1179`, `internal/service/mail/oauth.go:91-123`
- **Evidence:** None of the REST handler, MCP tool, or `mail.Service.BeginConnect` calls `permissions.Authorize(actor, "integrations:write")`.
- **Impact:** Any authenticated actor (including a zero-scope or read-only agent API key) can insert `mail_oauth_state` rows and generate provider OAuth authorization URLs.
- **Fix:** Enforce `permissions.Authorize(actor, "integrations:write")` (and consider restricting to human sessions) inside `BeginConnect` and both callers.

#### `H-03` — MCP `admin.*` tools and `/api/v1/status` bypass `CRM_SECURITY_ADMIN_EMAILS` and diverge from REST admin scopes
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Authorization / Operator Boundary
- **Affected:** `internal/app/app.go:404`, `internal/mcp/tools.go:980-1055`, `internal/service/admin/service.go`, `internal/repository/admin.go:335-374`
- **Evidence:** `/api/v1/status` checks `permissions.Authorize(actor, "admin:read")` directly instead of `adminHandler.RequireAdminRead`. MCP `admin.*` tools never check `adminEmails` and use weaker/different scopes (`audit:read`, `settings:read/write` returning unmasked values, `workflows:read+integrations:read+agents:read`, `admin:read` exposing global DB schema).
- **Impact:** Non-operator users/tokens in production bypass `CRM_SECURITY_ADMIN_EMAILS` to inspect runtime/DB metadata, audit logs, and unmasked workspace settings.
- **Fix:** Wrap `/api/v1/status` with `RequireAdminRead` and enforce operator allowlist + consistent `admin:read`/`admin:write` gates on MCP `admin.*` tools.

#### `H-04` — `validateEntityReferences` map-key collision bypasses `Task.ProjectID` workspace check (and non-`Company` owner checks missing)
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Data Integrity / Cross-Workspace Isolation
- **Affected:** `internal/repository/references.go:25-70`
- **Evidence:** `refs["projects"] = v.ProjectID` is overwritten by `refs[table] = relatedID` when `Task.RelatedType` is `"project"`/`"projects"`. Also only `*model.Company` adds `refs["users"] = v.OwnerID`; `Contact`, `Lead`, `Deal`, `Project`, `Task.AssigneeID`, and `CalendarEvent.OrganizerID` skip user-workspace validation (contradicting `companies.go`/`owner_reference_test.go` comments).
- **Impact:** Tasks can link to another workspace's project ID; other entities can reference foreign `users.id` values.
- **Fix:** Validate `refs` as a slice of `{table, id}` pairs instead of a map keyed by table name, and validate `OwnerID`/`AssigneeID`/`OrganizerID` on every entity that accepts them.

#### `H-05` — Shutdown race closes SQLite while background jobs, `mailSvc` pollers, and detached `mail.sync` goroutines still run
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Concurrency / Lifecycle
- **Affected:** `internal/app/app.go:365-388`, `internal/jobs/jobs.go:108-120`, `internal/service/mail/service.go:95-120`, `internal/mcp/tools.go:1143`, `cmd/crm/main.go:71,113-118`
- **Evidence:** `jobs.Shutdown` returns on `<-ctx.Done()` without waiting for `<-p.done`; `App.Shutdown`/`Close` never stop `mailSvc` or `memTracker`; `mailSvc.Stop()` has no `WaitGroup`; `mcp/tools.go:1143` launches `mail.sync` with detached `context.Background()` (`gosec` `G118`); `main.go` closes DB before deferred `application.Close()` calls `jobs.Shutdown(context.Background())`, which can also hang forever if `server.Shutdown` fails.
- **Impact:** SQLite closed-DB errors, interrupted writes/OAuth token refreshes, or indefinite exit hang during graceful shutdown/restart.
- **Fix:** Track `mailSvc`/`mail.sync` goroutines with a `WaitGroup` bound to shutdown context, give `jobs.Close()` a bounded wait, stop all workers before `db.Close()`, and call `memTracker.Stop()` with `sync.Once`.

#### `H-06` — `BackupImport` allows cross-workspace FK linking, UUID probing, untrusted schema eval, and pre-lock DoS
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Security / Database
- **Affected:** `internal/httpserver/admin_handlers.go:676-898`
- **Evidence:** `PRAGMA defer_foreign_keys = ON` checks only global PK existence (not `workspace_id`); PKs copied verbatim leak cross-tenant UUID collisions; uploaded SQLite attached without `PRAGMA trusted_schema = OFF` or `integrity_check`; `r.ParseMultipartForm(100 << 20)` executes *before* `<-h.importMu` (no `r.Context().Done()` select); `importDSN` omits URL escaping; `wal_checkpoint(FULL)` error ignored.
- **Impact:** Cross-tenant record linkage and UUID probing by authorized importers (unauthenticated in non-prod via `C-02`), concurrent upload RAM spikes, and expanded SQLite parser attack surface.
- **Fix:** Set `PRAGMA trusted_schema = OFF`, run `PRAGMA quick_check`, verify every imported FK stays inside `actor.WorkspaceID` (or remap IDs), acquire `importMu` with context before parsing multipart (lower memory threshold), and escape `importDSN` with `url.URL`.

#### `H-07` — Workflow `executeDelay` blocks worker-pool goroutines up to 24 hours (DoS)
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Availability / DoS
- **Affected:** `internal/service/workflows/service.go:238,354-374`
- **Evidence:** `executeDelay` blocks the executing `jobs.Pool` worker goroutine with `time.NewTimer(duration)` for up to `24h`. Default pool has 8 workers (`docker-compose.yml:42`). No cancel endpoint exists; `exec.Status == "cancelled"` check is dead code.
- **Impact:** 8 authenticated `POST /api/v1/workflows/{id}/execute` calls with `duration: "24h"` starve all background workers (including email delivery) for 24 hours.
- **Fix:** Schedule delayed steps via persistent timer/re-enqueue instead of blocking a worker goroutine, and add an execution cancellation API.

#### `H-08` — `isAuthError` matches substring `"no "`, permanently disabling OAuth mail connections on transient errors
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Reliability / Mail Sync
- **Affected:** `internal/service/mail/service.go:498-503`
- **Evidence:** `strings.Contains(msg, "no ")` triggers on `"no such host"`, `"no route to host"`, `"no mailbox"`, `"no oauth tokens stored"`.
- **Impact:** Temporary DNS/network blips permanently disable connected OAuth mailboxes until manually re-enabled.
- **Fix:** Check typed IMAP/SMTP response codes or explicit auth phrases (e.g., `"authentication failed"`, `"invalid credentials"`, `"bad credentials"`) instead of `"no "`.

#### `H-09` — Unbounded Prometheus label cardinality in `RecordMCPToolCall`
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Availability / Memory DoS
- **Affected:** `internal/metrics/metrics.go:47-63,185-190`, `internal/mcp/server.go:169-178,196-198`
- **Evidence:** `r.mcpCount` and `r.mcpSum` insert `tool + "|" + status` with no cap (unlike `requestCount`, capped at 512), using raw client-supplied `p.Name` even for nonexistent tools. `SplitN(k, "|", 2)` also corrupts labels if `tool` contains `"|"`.
- **Impact:** Any authenticated MCP client sending random tool names grows process memory indefinitely and bloats `/metrics`.
- **Fix:** Only record known registered tool names (bucket unknown names under `"unknown"`), cap map cardinality, and use a struct key `{tool, status}` instead of `"|"` concatenation.

#### `H-10` — Unauthenticated `/metrics` endpoint exposed publicly through Nginx and K8s Ingress
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Security / Information Disclosure
- **Affected:** `internal/app/app.go:399`, `nginx/conf.d/crm.conf:15-23`, `k8s/deployment.yaml:207-216`
- **Evidence:** `/metrics` uses `HandleFuncNoAuth` with no IP filter; neither Nginx nor K8s Ingress blocks `/metrics`.
- **Impact:** Internet users can read Go runtime stats, uptime, route patterns, job counters, and MCP tool names/counts/latencies.
- **Fix:** Block `/metrics` in Nginx and K8s Ingress (or serve metrics on a separate internal listener port).

#### `H-11` — Shared single-IP rate-limit and login-throttle bucket behind Nginx
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Availability / Deployment
- **Affected:** `nginx/conf.d/crm.conf:18-20`, `internal/security/security.go:244`, `internal/httpserver/auth_handlers.go:82,106`
- **Evidence:** Backend intentionally ignores `X-Forwarded-For`, so behind Nginx every client appears as Nginx's single container IP for both global rate limiting (`100 RPS / 200 burst`) and login throttling (`1/s, burst 5`).
- **Impact:** One unauthenticated attacker hitting `/api/v1/auth/login` can lock out every legitimate user from logging in or using the API. Audit logs also attribute all requests to Nginx's IP.
- **Fix:** Add explicit trusted-proxy CIDR configuration (`CRM_TRUSTED_PROXIES`) so `X-Forwarded-For` is parsed strictly from trusted proxy hops, and add `limit_req_zone` at Nginx.

#### `H-12` — `oauthIssuer` defaults to `https://0.0.0.0:8080` in Docker/K8s
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** OAuth 2.1 / Deployment
- **Affected:** `internal/app/app.go:310-317`, `Dockerfile:73`, `docker-compose.yml:27-28,60`, `k8s/deployment.yaml:24-25,52`
- **Evidence:** When `CRM_OAUTH_ISSUER` is empty, `oauthIssuer = scheme + "://" + cfg.HTTP.Addr()`. Containers bind `0.0.0.0:8080` with `SessionCookieSecure=true`, yielding `https://0.0.0.0:8080`.
- **Impact:** OAuth discovery metadata and JWT `iss`/`aud` claims advertise an unroutable address, breaking RFC 8414/9728 OAuth 2.1 clients.
- **Fix:** Default `oauthIssuer` from `CRM_PUBLIC_URL` and require one of `CRM_OAUTH_ISSUER`/`CRM_PUBLIC_URL` in production.

#### `H-13` — Six reachable Go `1.27.4` standard-library vulnerabilities (`govulncheck`)
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Dependencies / Security
- **Affected:** `go.mod:3` (`go 1.27.4`) — call traces in `internal/security/httpclient.go`, `internal/service/webhooks/service.go`, `internal/httpserver/admin_handlers.go`, `internal/httpserver/oauth_handlers.go`, `internal/jsonutil/jsonutil.go`, `internal/service/oauth/service.go`, `cmd/crm/main.go`.
- **Evidence:** `govulncheck ./...` (exit 3) reported `GO-2026-7052`, `GO-2026-7051`, `GO-2026-7049`, `GO-2026-7039`, `GO-2026-7038`, `GO-2026-7037` — all in Go `1.27.4` stdlib, all fixed in **`go1.27.5`** (0 third-party vulnerabilities).
- **Impact:** CPU/memory DoS vectors in HTTP/2, IDNA, `mime/multipart`, and `encoding/json`, plus HTTPS proxy HTTP/2 pooling bug.
- **Fix:** Upgrade `go.mod`, CI, and `Dockerfile` to Go `1.27.5` (or newer).

#### `H-14` — `Dockerfile` Go `1.26.0` vs `go.mod` `1.27.4`, and broken `scripts/release.sh`
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Build / Release Engineering
- **Affected:** `Dockerfile:21`, `go.mod:3`, `scripts/release.sh:10,83,96-169,206,229,250,284,299-332`
- **Evidence:** `Dockerfile` pins `golang:1.26.0-alpine` (fails offline against `go 1.27.4`). `release.sh` omits `mkdir -p "${DIST_DIR}/public"` (`set -euo pipefail`), runs `docker buildx --platform linux/amd64,linux/arm64 --load` (always invalid), cross-compiles with `CGO_ENABLED=1` without cross-CC, runs unauthenticated benchmarks, greps `"FAIL"` falsely, references missing `config.example.yaml`, risks self-hashing `checksums-*.txt`, and installs tools via `go install ...@latest`.
- **Impact:** Offline container builds fail and `scripts/release.sh` cannot produce a release.
- **Fix:** Pin `Dockerfile` to `golang:1.27.5-alpine` with `CGO_ENABLED=0`; repair `release.sh` steps (or replace with minimal CI release workflow).

#### `H-15` — Monitoring, logging, and K8s NetworkPolicy pipeline is largely non-functional
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Observability / Infrastructure
- **Affected:** `internal/logging/logging.go:26`, `monitoring/promtail-config.yml:18`, `monitoring/prometheus.yml:14-72`, `monitoring/alerts.yml`, `docker-compose.yml:119-121,144`, `k8s/deployment.yaml:249-271`
- **Evidence:** App logs only to `os.Stdout` (Promtail tails empty `/app/logs/*.log`). Compose Prometheus has only `kubernetes_sd_configs`, never mounts alerts rules, has no Alertmanager, and `GRAFANA_PASSWORD` is absent from `.env.example`. `alerts.yml` references 18 metrics that do not exist in `internal/metrics/metrics.go` plus mismatched `namespace`/`pod` labels. K8s `NetworkPolicy` blocks Prometheus scraping from `monitoring` namespace AND blocks outbound SMTP (465/587), IMAP (993), and HTTPS (443 for webhooks/OAuth/integrations).
- **Impact:** Zero Promtail logs, broken Compose Prometheus, 18 dead alerts, and broken outbound email/IMAP/webhooks in K8s.
- **Fix:** Use container stdout logging driver (drop `/app/logs` volume), add Compose static scrape target + mount alerts, align `alerts.yml` with exported metrics, and allow K8s egress (443/465/587/993) + `monitoring` ingress on 8080.

#### `H-16` — `k8s/kustomization.yaml` corrupts image name, leaves `${VERSION}` unexpanded, and PDB blocks node drains
- **Severity:** HIGH | **Confidence:** CONFIRMED | **Category:** Kubernetes Deployment
- **Affected:** `k8s/kustomization.yaml:12-28`, `k8s/deployment.yaml:95,98,107,123,227-236`
- **Evidence:** `replacements` overwrites `containers.[name=crm].image` with raw `data.CRM_SERVER_VERSION`, stripping `crm:`. Neither Kustomize nor K8s expands `${VERSION}` (invalid label value). `PodDisruptionBudget` sets `minAvailable: 1` with `replicas: 1`.
- **Impact:** Invalid K8s image/labels and blocked cluster maintenance/node drains.
- **Fix:** Use Kustomize `images:` transform (or `envsubst` before apply), valid label values, and remove or adjust PDB for single-replica StatefulSet/Deployment.

---

### MEDIUM (26)

#### `M-01` — OpenAPI spec declares wrong `POST` create paths (`405`), no `securitySchemes`, and misses ~65+ routes
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** API / Documentation
- **Affected:** `api/openapi/openapi.yaml:60-591`, `internal/app/app.go:392-581`
- **Evidence:** Spec uses `POST /api/v1/{entity}` instead of `/api/v1/{entity}/create`; zero `securitySchemes`; missing query filters, schemas, error codes, and ~65+ routes (full list in Section 7).
- **Impact:** Generated SDKs/clients hit `405` on create and cannot discover most endpoints.
- **Fix:** Regenerate/update `openapi.yaml` from actual routes and add `securitySchemes` + CI spec validation.

#### `M-02` — 10 MCP tools have broken JSON input schemas (plus 2 inverse mismatches & `steps[]` over-required)
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** MCP / Schemas
- **Affected:** `internal/mcp/tools.go:1066-1078,1181-1220,830-833`, `internal/service/{admin,email,leads,calendar,webhooks}/service.go`, `internal/model/model.go:295-301`
- **Evidence:** Missing `omitempty` tags cause `go-sdk@v1.8.0` (`tool.go:409-424`) to reject valid calls omitting optional fields on: `admin.settings.set`, `emails.create`, `emails.templates.apply`, `emails.templates.create`, `inbox.list`, `inbox.mark`, `leads.convert`, `mail.connections.create`, `mail.connections.update`, `workflows.execute` (and `steps[]` in `workflows.{create,update}`). Inversely, `calendar_events.create` omits required `end_time` and `webhooks.create` omits required `secret`.
- **Impact:** Standard MCP clients constructing minimal valid requests fail schema validation with `IsError: true`.
- **Fix:** Add `omitempty` to optional struct fields, split `mailConnectionCreateArgs`/`UpdateArgs`, and remove `omitempty` from `end_time`/`secret` (or handle defaults).

#### `M-03` — `LoginPage.tsx` drops `?next=` from `/oauth/authorize`
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Frontend / OAuth 2.1
- **Affected:** `web/src/LoginPage.tsx:17-21`, `internal/httpserver/oauth_handlers.go:170`
- **Evidence:** Backend redirects to `/login?next=<encoded>`; `LoginPage` reads only `location.state?.from`.
- **Impact:** Logged-out users initiating OAuth 2.1 land on `/dashboard` instead of returning to `/oauth/authorize`.
- **Fix:** Fall back to `new URLSearchParams(location.search).get('next')` passed through `safeInternalPath`.

#### `M-04` — `deals.Update` never sets `won_at`/`lost_at` (`MoveStage` unused)
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** CRM Business Logic / Dashboard
- **Affected:** `internal/service/deals/service.go:159`, `internal/repository/deals.go:126,169`, `internal/repository/dashboard.go:24`, `internal/repository/dashboard_insights.go:96,143`
- **Evidence:** Updating `stage_id` via `PATCH /api/v1/deals/{id}` leaves `won_at` and `lost_at` untouched (`nil`). `MoveStage` has zero callers.
- **Impact:** Deals moved to Won/Lost stages vanish from `WonThisMonth`, `WonLastMonth`, `SalesCycleDays`, and `Revenue`.
- **Fix:** Look up target stage `category` on `Update` and atomically set/clear `won_at`/`lost_at` (and default probability if unset).

#### `M-05` — Dashboard & admin metric inaccuracies (`DashboardTotals`, `DashboardInsights`, `GetAgentStats`)
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Reporting / Data Integrity
- **Affected:** `internal/repository/dashboard.go:19-40`, `internal/repository/dashboard_insights.go:122-125`, `internal/repository/admin.go` (`GetWorkflowStats`, `GetIntegrationStats`, `GetAgentStats`)
- **Evidence:** `DashboardTotals` sums `d.amount` across mixed currencies, integer-truncates `amount*probability/100`, casts `SalesCycleDays` to `INTEGER`, and mixes local/UTC dates. `DashboardInsights` `GROUP BY s.id, currency` emits duplicate stage rows across currencies. `GetWorkflowStats`/`GetIntegrationStats` include archived rows. `GetAgentStats` compares RFC3339 (`'T'`) against `datetime('now')` (`' '`) as TEXT (same-day expired keys appear active).
- **Impact:** Misleading revenue, forecast, stage, and active-key counts.
- **Fix:** Group by currency, use float division and `julianday()`, filter `archived_at IS NULL`, and use UTC consistently.

#### `M-06` — Missing `workspace_id` guards in single-record repos, `UpdateInboundFlags` leak, and `EmailRepository.Delete` deletes non-drafts
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Database / Defense-in-Depth
- **Affected:** `internal/repository/{companies,contacts,leads,deals,projects,tasks,pipelines,calendar,emails,integrations,webhooks,workflows,agents,mail}.go`
- **Evidence:** Single-record `Get`/`Update`/`Archive`/`Delete` SQL omits `AND workspace_id = ?`; list filters omit `workspace_id` when empty string; `Update`/`Archive` ignore `RowsAffected() == 0`; `mail.go:400` `UpdateInboundFlags` calls `GetInbound(ctx, id)` unscoped after ignoring `RowsAffected()`; `emails.go` `Delete` runs `DELETE FROM emails WHERE id = ?` with no `AND status = 'draft'`.
- **Impact:** Weak defense-in-depth if any future caller skips service pre-checks; `EmailRepository.Delete` can delete sent emails and cascade-wipe tracking events if called directly.
- **Fix:** Require non-empty `workspaceID` in repository methods, add `AND workspace_id = ?` and `AND status = 'draft'`/`AND archived_at IS NULL`, and check `RowsAffected()`.

#### `M-07` — Global FTS5 search broken cross-entity ranking, truncated `Total`, `NULL` subtitles, silent errors & dead fuzz test
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Search / FTS5
- **Affected:** `internal/service/search/search.go:69-175`, `internal/service/search/fuzz_test.go`, `internal/db/migrate.go` (`createFTS5Triggers`)
- **Evidence:** Hardcoded literal `1.0` score across all 6 queries; `Total` computed post-slice; `domain || ' ' || industry` collapses on SQL `NULL`; `if err != nil { continue }` swallows errors/unauth; `FuzzSearchQuery` leaves `Actor` empty (0 queries executed); `emails_fts`/`workflows_fts` unused; `createFTS5Triggers` omits `rowid` (dead fallback today).
- **Impact:** Poor/biased search results, dropped matches for non-company entities, inaccurate totals, and zero fuzz coverage.
- **Fix:** Rank using FTS5 `bm25()`, compute true `Total`, use `CONCAT_WS`/separate `COALESCE`, surface non-auth errors, fix `FuzzSearchQuery` actor, and delete or fix `createFTS5Triggers`.

#### `M-08` — Archived pipelines remain visible, default, and accepted for new deals
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Database / Soft Archive
- **Affected:** `internal/repository/{references,pipelines,deals,dashboard_insights,lead_conversion}.go`, `db/migrations/00010_soft_archive.sql`
- **Evidence:** Queries omit `AND archived_at IS NULL`; `references.go` skips the filter for `"pipelines"` with a stale comment claiming it lacks the column.
- **Impact:** Archived pipelines continue appearing in API/MCP lists and can receive converted leads or new deals.
- **Fix:** Add `AND archived_at IS NULL` to pipeline queries and remove the `"pipelines"` exception in `references.go`.

#### `M-09` — MCP `pipelines.create` hardcodes `Category: "open"` for all stages including Won/Lost
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** MCP / Business Logic
- **Affected:** `internal/mcp/tools.go:1367-1375,1405-1413`
- **Evidence:** Default `Won` (100%) and `Lost` (0%) stages are inserted with `Category: "open"` instead of `"won"`/`"lost"`.
- **Impact:** Corrupts open-pipeline value, win-rate, and won/lost reporting for MCP-created pipelines.
- **Fix:** Accept optional `category` (`open|won|lost`) in `pipelineStageArg` and set `"won"`/`"lost"` on defaults.

#### `M-10` — Non-atomic OAuth 2.1 refresh token rotation race & `DeleteClient` cleanup gap
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** OAuth 2.1 / Security
- **Affected:** `internal/service/oauth/service.go:296-313`, `internal/repository/oauth.go:150-169`
- **Evidence:** `refresh` reads then revokes without a transaction or `RowsAffected()` check (ignoring revoke error). `DeleteClient` skips tx, ignores delete error, and leaves `oauth_authorization_codes`.
- **Impact:** Concurrent refresh requests mint two valid token pairs from one single-use refresh token.
- **Fix:** Atomically consume refresh tokens (`UPDATE ... WHERE revoked_at IS NULL AND julianday(expires_at) > julianday('now')`) and verify `RowsAffected() == 1`; wrap `DeleteClient` in a tx deleting codes too.

#### `M-11` — `UpdateApiKey` lost-update race & `RotateApiKey` missing revoked check
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Security / Concurrency
- **Affected:** `internal/service/agents/service.go:431,479`, `internal/repository/agents.go:272-295`
- **Evidence:** `ApiKeyRepository.Update` writes stale `revoked_at` and `key_sealed` unconditionally; `UpdateKeySealed` omits `AND revoked_at IS NULL`.
- **Impact:** Concurrent `UpdateApiKey` + `RevokeApiKey` can resurrect a revoked key; concurrent `UpdateApiKey` + `RotateApiKey` reverts `key_sealed` while leaving new `hash`/`prefix`.
- **Fix:** Exclude `revoked_at`/`key_sealed` from `Update` and add `AND workspace_id = ? AND revoked_at IS NULL` to both statements.

#### `M-12` — Unbounded `credentialThrottle`, global-first lockout, and non-cancellable `passwordSlots`
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Availability / DoS
- **Affected:** `internal/httpserver/auth_handlers.go:49-83`, `internal/auth/password.go:27`
- **Evidence:** `byKey` has no max entry cap (15-min idle sweep only); `t.global.Allow()` runs before per-email/per-IP limits; `passwordSlots` channel send has no `ctx.Done()` select.
- **Impact:** Unauthenticated attacker can bloat throttle memory with random emails, exhaust the global bucket to block all logins, or park HTTP goroutines on `passwordSlots` past `RequestTimeout`.
- **Fix:** Check per-identity/per-IP limits first, cap `byKey` with eviction, and select on `ctx.Done()` in `passwordSlots`.

#### `M-13` — MCP mutations omitted from `audit_logs`, and public auth routes unaudited
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Audit / Compliance
- **Affected:** `internal/httpserver/audit_middleware.go:79,95-111`, `internal/mcp/server.go:191-215`, `internal/app/app.go:390-392`
- **Evidence:** `AuditMiddleware` skips `/api/v1/mcp` and `/mcp`, and auth routes (`/login`, `/register`, `/logout`) sit on `publicMux`. `mcp_tool_calls` logs tool/status/duration/IP only (no args or resource IDs).
- **Impact:** No unified audit record of CRM mutations performed by AI agents or authentication events (brute force, signup, logout).
- **Fix:** Emit `audit_logs` entries for mutating MCP tools (redacting secrets) and auth events (login success/failure, register, logout).

#### `M-14` — Mail OAuth lacks PKCE/`CRM_PUBLIC_URL` validation, reflects raw error, and poller races `SyncNow`
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Mail / OAuth / Concurrency
- **Affected:** `internal/service/mail/oauth.go:83-120,279`, `internal/httpserver/mail_handlers.go:363`, `internal/service/mail/service.go:95-120,455-510`
- **Evidence:** No PKCE on Google OAuth; unset `CRM_PUBLIC_URL` yields relative redirect URI; `OAuthCallback` reflects raw `error_description`/`error` query params; `PollAll` and `PollWorkspace` can refresh/poll the same connection concurrently; `UpdateConnection` uses `bool` (not `*bool`) so `UseTLS` cannot be turned off.
- **Impact:** OAuth flow fragility, possible rotated refresh-token clobbering, and duplicate IMAP fetches (up to 200 MiB/poll/conn).
- **Fix:** Add PKCE, validate `CRM_PUBLIC_URL`, map callback errors through `safeMailOAuthError`, and serialize polls/refreshes per connection ID.

#### `M-15` — Email engagement tracking defects (`parseNullTime`, non-atomic `RecordEvent`, `EnsureTracking` race, `RewriteLinks`)
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Mail Tracking / Data Integrity
- **Affected:** `internal/repository/mail.go:408-411,510-546`, `internal/service/mail/service.go:893,990`, `internal/security/security.go:570`
- **Evidence:** `RecordEvent` writes raw `time.Time` while `parseNullTime` parses only `RFC3339Nano` (timestamps likely decode as `nil` — exact driver format `NEEDS VERIFICATION`); no tx around event insert + counter update; no dedup or row cap (unauthenticated storage flood per valid token); `EnsureTracking` ignores `created` bool on `INSERT OR IGNORE`; `RewriteLinks` drops `href="` on unclosed quote and skips single-quoted/uppercase/`&amp;` links.
- **Impact:** Lost open/click timestamps, divergent counters, broken rewritten links, and unbounded event-table growth.
- **Fix:** Store `RFC3339Nano` strings, wrap `RecordEvent` in a tx with event cap/dedup, re-read token when `created == false`, and parse HTML links with `golang.org/x/net/html`.

#### `M-16` — Webhook event dispatch unimplemented, secret fallback bug, plaintext without key, ignores allowed CIDRs
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Webhooks / Security
- **Affected:** `internal/service/webhooks/service.go:48-74,109,254,309-368`
- **Evidence:** Zero `Dispatch`/`Emit` method exists and no domain service imports `webhooks`; `Test` never calls `RecordTrigger`; `sealSecret` stores plaintext when `encryptionKey == ""`; `unsealSecret` silently returns ciphertext on decrypt error (signing `X-Webhook-Signature` with ciphertext); allows `http://`; hardcodes `SSRFAllowedCIDRs: []string{}`.
- **Impact:** Webhooks never fire on CRM events, and key rotation silently corrupts HMAC signatures.
- **Fix:** Return error on missing key/decrypt failure, honor `CRM_SECURITY_SSRF_ALLOWED_CIDRS`, and either implement domain-event dispatch or clearly mark webhooks as test-only.

#### `M-17` — Integration `Sync`/`Test` are stubs and SSRF validation only inspects `config["urls"]`
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Integrations / Security
- **Affected:** `internal/service/integrations/service.go:219-307`
- **Evidence:** `Sync` and `Test` always return `ErrNotConfigured` (501); `validateSyncURLs` checks only `config["urls"]` (`[]any`), ignoring `url`/`endpoint`/`base_url`/`webhook_url` and JSON errors.
- **Impact:** Integration sync/test cannot succeed; future adapters risk SSRF on non-`urls` config keys.
- **Fix:** Validate URLs recursively across config fields and document/hide non-functional sync actions until implemented.

#### `M-18` — CSV export/import silently drops `deals.amount` & `leads.lead_score`, corrupts lists, buffers 100k rows, returns `500` on `ErrScopeDenied`
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Data Integrity / Import-Export
- **Affected:** `internal/httpserver/export_handlers.go:50-249,347-379`
- **Evidence:** `NewDealsExportHandler` omits `amount`; `NewLeadsExportHandler` omits `lead_score`; all 7 omit `id`/`custom_fields`; `tags`/`attendee_ids` export via `%v` (`[a b]`) then split on `,`; `ExportCSV` returns `500` instead of `403` on `ErrScopeDenied` and writes JSON errors into CSV stream after 200 OK headers; `ImportCSV` has no row cap, commits partial rows before returning `422` with only `lastErr`, and performs no duplicate checks.
- **Impact:** Silent data loss on deal/lead CSV round-trips and partial inconsistent imports.
- **Fix:** Add missing fields, serialize lists with `,`/JSON, stream export rows, map `ErrScopeDenied` to `403`, and return structured per-row import errors.

#### `M-19` — Email `parseAddresses` breaks quoted commas, stuck `queued` rows on enqueue failure, unlocked `SetJobPool`
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Email / Reliability
- **Affected:** `internal/service/email/service.go:306-346,545-579,754,769,807`
- **Evidence:** `parseAddresses` splits on `,` (breaking `"Doe, Jane" <j@x>`); `Send`/`RetryFailed` persist `"queued"` before `enqueueEmail` with no rollback on error; `buildMessage` omits Content-Transfer-Encoding; `SetJobPool` lacks `s.mu` lock.
- **Impact:** Delivery failures for quoted display names and permanently stuck `queued` emails when the pool is full or nil.
- **Fix:** Use `mail.ParseAddressList` in `parseAddresses`, revert `"queued"` (or enqueue before commit/reconcile on boot), add quoted-printable/base64 encoding, and lock `SetJobPool`.

#### `M-20` — `CRM_MAIL_INSECURE_SKIP_VERIFY=1` bypasses config TLS check; `CrossOriginMiddleware` gated on `CSRFEnabled`; overbroad `Bearer ` CSRF skip
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Security Middleware
- **Affected:** `internal/service/mail/service.go:89-90,675`, `internal/app/app.go:337-348`, `internal/security/security.go:516,526-528`
- **Evidence:** `CRM_MAIL_INSECURE_SKIP_VERIFY=1` bypasses `config.Config.Validate()`'s unconditional refusal of disabled TLS verification (`gosec` `G402`). `CrossOriginMiddleware` is registered inside `if cfg.Security.CSRFEnabled` (contradicting comments). `CSRFMiddleware` skips validation on *every* route with case-sensitive prefix `"Bearer "` (REST routes ignore Bearer auth, while lowercase `"bearer "` fails MCP POST with cookies).
- **Impact:** Weakened TLS/origin guarantees under non-default env flags and brittle mixed-auth CSRF handling.
- **Fix:** Move `CrossOriginMiddleware` outside `if cfg.Security.CSRFEnabled`, restrict the Bearer CSRF skip strictly to `/mcp` and `/api/v1/mcp` (case-insensitive), and validate mail TLS flag in `config.Validate()`.

#### `M-21` — Production config validation gaps & 7 unused security config fields
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Configuration / Security
- **Affected:** `internal/config/{config.go,environment.go,runtime_environment.go,security_config.go}`, `cmd/crm/main.go:132`
- **Evidence:** `os.LookupEnv` treats `""` as invalid instead of default; prod CORS blocks only `http://localhost` and `http://127.0.0.1` (allows `https://localhost`, `[::1]`, `0.0.0.0`); `OAuthSecret` allows 1-char strings; `CRM_ENCRYPTION_KEY` hex length unchecked at boot; `OAuthIssuer` unvalidated; `HTTPClientTimeout`, `HTTPClientMaxResponseSize`, `HTTPClientAllowedCIDRs`, `IdempotencyKeyHeader`, `IdempotencyTTL`, `AuditLogMaxSize`, and `AuditLogMaxEntries` are parsed/validated/documented but never wired.
- **Impact:** Operators believe documented limits/settings apply when they are ignored; weak secrets/localhost origins slip past prod validation.
- **Fix:** Enforce 32-byte minimum `OAuthSecret`, 64-char hex `CRM_ENCRYPTION_KEY`, proper URL host check for localhost CORS, skip empty env strings, and wire or remove dead config fields.

#### `M-22` — `memtrack` reports `HeapSys` as `RSSBytes` instead of OS RSS
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Observability / Memory
- **Affected:** `internal/memtrack/memtrack.go:50-54,74-77,176-201`, `internal/httpserver/admin_handlers.go:366-385`
- **Evidence:** `getRSS()` returns `m.HeapSys`, ignoring stacks, runtime overhead, SQLite, and mmap — even though `internal/processmetrics` already reads OS `VmRSS`/`WorkingSetSize`. `Start` panics on `interval <= 0`, `Stop` panics on double-close, and `CheckMemoryBudget` treats `0` samples as healthy.
- **Impact:** Admin memory view and budget comparisons under-report actual process memory footprint.
- **Fix:** Reuse `internal/processmetrics.Read()` inside `memtrack`, guard `interval <= 0`, wrap `Stop()` in `sync.Once`.

#### `M-23` — `jobs.Pool` counts only panics as `failed`, drops queued jobs on cancel, and `Submit` is a no-op
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Background Workers
- **Affected:** `internal/jobs/jobs.go:52-74,95-97`
- **Evidence:** `task.run(p.ctx)` returns nothing so errors increment `completed`; `p.ctx.Err() != nil` silently skips queued items (leaving workflow executions `"running"` in DB); `Submit()` enqueues an empty closure and discards error; panic log omits value/stack.
- **Impact:** Operators see zero `crm_jobs_failed_total` during mass email/workflow failures, and cancelled jobs strand DB rows.
- **Fix:** Return `error` from job funcs to increment `failed`, mark skipped queued jobs failed/cancelled, remove dead `Submit()`, and log panic value/stack.

#### `M-24` — `MailInboxPage` shows archived messages in Inbox/Unread and filters "Video & media" per page
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Frontend / Mail
- **Affected:** `web/src/MailInboxPage.tsx:593-604`, `internal/httpserver/mail_handlers.go:204`, `internal/repository/mail.go:353`
- **Evidence:** `const isArchived = folder === 'archived' ? true : undefined;` omits `is_archived: false` for Inbox/Unread, and backend filters only when non-nil. `"video"` filters only the current 25-row page client-side against unfiltered totals.
- **Impact:** Archived mail clutters Inbox/Unread and `"Video & media"` shows misleading empty/total counts.
- **Fix:** Pass `is_archived: false` for Inbox/Unread and move media filtering server-side.

#### `M-25` — Frontend pagination, state, safety, and LAN-HTTP defects
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Frontend / UX Reliability
- **Affected:** `web/src/ContactsPage.tsx:119`, `web/src/DealsPage.tsx:84-89,185,194,214`, `web/src/McpConnectionsPage.tsx:105`, `web/src/EmailsPage.tsx:119`, `web/src/MailInboxPage.tsx:217,318`, `web/src/SettingsPage.tsx:76-100,355`, `web/src/WorkflowsPage.tsx:139,204,451`, `web/src/{AgentsPage,WebhooksPage}.tsx`
- **Evidence:** Dropdowns request `limit: 1000` (clamped to 200) or omit limit (clamped to 25 agents); multi-step `create → approve → send` doesn't persist draft ID (retry duplicates drafts); `SettingsPage` Restore executes immediately with no confirmation dialog; `DealsPage` resets filters when `useRecordRoute` cleans URL; `WorkflowsPage` calls `crypto.randomUUID()` (unavailable on plain HTTP LAN) and maps execution workflow names from current page of 12; table sorting operates only on current 25-row page; `AgentsPage`/`WebhooksPage` mask fetch errors as empty states.
- **Impact:** Silent record truncation, duplicate email drafts, accidental workspace wipe on single click, broken workflow step creation over LAN HTTP, and misleading UI state.
- **Fix:** Add search-backed selectors, persist draft ID across send retries, add `ConfirmDialog` before Restore, separate route filter init from `useRecordRoute`, add fallback UUID helper, pass `sort`/`order` to API, and render error states explicitly.

#### `M-26` — `BackupDownload` torn-snapshot risk, `PasswordChange` leaves OAuth/API keys active, and MCP transport/filter/logging/doc-parity gaps
- **Severity:** MEDIUM | **Confidence:** CONFIRMED | **Category:** Backup / Auth / MCP / Security Hygiene
- **Affected:** `internal/httpserver/admin_handlers.go:630-671`, `internal/auth/change_password.go:17`, `internal/httpserver/auth_handlers.go:150,160,231,241`, `internal/config/security_config.go:20,57`, `internal/app/app.go:779-802`, `internal/mcp/tools.go:841-947`, `internal/logging/logging.go:22-35`, `internal/db/migrate.go` & `db/migrations/00016_security_hardening.sql`
- **Evidence (grouped distinct operational issues — see notes in Sections 5, 8, 9, 10):**
  - *(Backup)* `BackupDownload` discards `wal_checkpoint(FULL)` `busy`/`logFrames` values and streams raw DB file with no `Cache-Control: no-store`.
  - *(Account recovery)* `ChangePassword` revokes other browser sessions but leaves `oauth_access_tokens` (30d refresh) and `api_keys` active; `Login`/`Register` return raw session token in JSON alongside `HttpOnly` cookie.
  - *(MCP edge cases)* CORS `AllowHeaders` omits `MCP-Protocol-Version`, `Mcp-Session-Id`, `Last-Event-ID`; stale cookie on `/mcp` blocks OAuth discovery (401 without `WWW-Authenticate`); relative `resource_metadata`; `err.Error()` echoed in `WWW-Authenticate`; no per-OAuth-token rate limit; `workflows.executions.list` drops `status` and `integrations.list`/`webhooks.list` drop `query`.
  - *(Logging)* `internal/logging` redaction helpers (`Redact`, `RedactAttr`, `SafeError`) are dead code (never wired into `slog.New`).
  - *(Migrations & schema)* `00016` runs `CREATE UNIQUE INDEX idx_users_email_lower` with no pre-check for duplicate case-colliding emails; `00009`/`00014` Down gaps; mixed timestamp formats (`time.Time`, `RFC3339`, `RFC3339Nano`, `datetime('now')`); ignored `db.Config` fields (`CacheSizeKiB`, `MmapSizeBytes`, `PRAGMAForeignKeys`); missing FKs (`workspace_id` on `00001`/`00002`/`00011`, `sessions.user_id`, `tasks.project_id`, `deals.lead_id`, `email_events.*`, `oauth_*`), zero `CHECK` constraints, `inbound_messages` `UNIQUE(connection_id, uid)` omitting `mailbox`, unused `audit_events` table, missing indexes.
- **Impact:** Torn backups, incomplete credential revocation on password change, broken cross-origin MCP clients, upgrade failures on duplicate-email DBs, and inconsistent timestamp filtering.
- **Fix:** Use `VACUUM INTO` + `no-store` for backups; revoke OAuth tokens on password change & omit JSON `token`; add MCP CORS headers/full `resource_metadata`/dropped filters; wire `RedactAttr` into `slog`; add preflight dedup & standardize on `RFC3339Nano` UTC.

---

### LOW (14)

- **`L-01`** — `metrics.statusWriter` lacks `Unwrap()`, `Flush()`, `Hijack()`, double-`WriteHeader` guard; `metrics.Handler` uses Go `%q` instead of Prometheus label escaping (`internal/metrics/metrics.go:71-86,160-191`). **CONFIRMED.**
- **`L-02`** — OAuth 2.1 hardening deviations: non-loopback `http://` redirect URIs allowed, plaintext `oauth_authorization_codes.code`, no `/oauth/token` throttle, `client_secret_post` accepted despite metadata, non-constant-time PKCE compare, no JWT header `alg`/`typ` check, `oauth_consent` missing `|| r.TLS != nil`, `/oauth/revoke` unauthenticated (`internal/service/oauth/service.go`, `internal/httpserver/oauth_handlers.go`). **CONFIRMED.**
- **`L-03`** — Query-param parsing ignores errors in list handlers (`?is_client=invalid` → `false`, invalid `limit`/`offset` → `0`); `email-templates/{id}` routes unknown HTTP methods to `GetTemplate`; `LeadHandler.Convert` returns `400` instead of `409` (`internal/httpserver/handlers.go:71-80`, `internal/app/app.go:446`, `internal/httpserver/lead_handlers.go:135-145`). **CONFIRMED.**
- **`L-04`** — `agents.keyLimits` caps at 10k without eviction and mutates shared `"overflow"` limiter rate; `RevealApiKey`/`RotateApiKey`/key-write methods omit service-layer `ActorType == "user"` check (`internal/service/agents/service.go:404,431,628-645`). **CONFIRMED.**
- **`L-05`** — Unescaped SQL `LIKE` wildcards (`%`, `_`) in list filters across 13 repos; no SQLi (bound params) (`internal/repository/*`). **CONFIRMED.**
- **`L-06`** — Minor Go/repo hygiene: `App.New` partial-init cleanup & no JSON panic recovery; `json.Marshal(nil)` writes `"null"` (`calendar.go`, `oauth.go`); bare slices vs `Page[T]` (`integrations`, `webhooks`, `workflow-executions`); `jsonutil.Decode` lacks `r.Body == nil` guard; `MaxRequestBodySize` (10 MiB) > `jsonutil.MaxBodyBytes` (8 MiB); double `"incoming request"` log & raw tracking tokens/hashes logged in `r.URL.Path`; `CORSMiddleware` skips security headers/rate limit on `OPTIONS`; `AuditMiddleware` stores `ip:port`, misses `{hash}` param, slices UA by bytes, logs generic `"post"` (`internal/httpserver/*`, `internal/repository/*`). **CONFIRMED.**
- **`L-07`** — Duplicate detection bugs (`contacts.go` ignores `firstName`/`lastName`; `leads.go` skips phone when email set; `lead_conversion` skips dup checks and omits `lead.OwnerID`); `PipelineRepository.Default` TOCTOU (`internal/repository/{contacts,leads,lead_conversion,pipelines}.go`). **CONFIRMED.**
- **`L-08`** — Missing validation & security header gaps: `CalendarEvent.MeetingURL` lacks scheme check; `Company`/`Contact`/`Lead` email formats & status enums unvalidated (`leads.Update` can set/revert `"converted"`); CSP uses `'unsafe-inline'` + broad `connect-src 'self' https:` + no HSTS in Go (`internal/security/security.go:199-215`); static AES-256-GCM AAD `"crm-integration-v1"` without key rotation/ID (`internal/security/credentials.go:33,63`); `auth.Register` ignores `h.options.MaxAge` and logs user workspace name (`internal/auth/auth.go:299`); `VerifyArgon2` ignores trailing `fmt.Sscanf` chars; `isPrivateIP` omits 6to4/Teredo/RFC 8215; `OwnerBootstrap` omits `TrimSpace`/4096-byte cap. **CONFIRMED.**
- **`L-09`** — Frontend accessibility & minor defects: nested `<button>` inside `<div role="button">` (`EmailsPage:717`, `MailInboxPage:913`), incomplete ARIA tablist (`McpConnectionsPage:379`), mouse-only clickable `<tr>`, non-form drawers, un-reset file inputs on cancel/error, `IntegrationsPage`/`WebhooksPage` hide failure details, `AdministrationPage` labels `system` as `User`, `AgentsPage` claims key `"shown once"` despite reveal button, `DashboardPage` hardcodes `'USD'` fallback & duplicate Share button handlers, `InboundReader` keeps forwarded body on Reply, `TasksPage` shows raw IDs, `dashboard-data.ts` `recordUrl` drops IDs on 6 types, `CrmUI:466` uses `<a href>` instead of `<Link>`, `HomePage:1442` falsely claims `CalDAV`, `useAdminData` unwired `AbortController.signal`, 3 duplicate raw `fetch` CSRF helpers (`web/src/*`). **CONFIRMED.**
- **`L-10`** — Frontend performance & hygiene: un-debounced searches on 6 pages, N+1 calls in `useWorkNames`, 5,000-row sequential loads, 2–3x redundant `/auth/me` calls per mount, unchecked `items` nullability, unused deps (`@astryxdesign/*`, `@stylexjs/stylex`, `framer-motion`), 20/30 dead `components.tsx` exports, unused `web/src/assets/*`, diverged root `base.css`/`tokens.css`, `tsconfig.app.json` loose flags, circular type import `api.ts:3`. **CONFIRMED.**
- **`L-11`** — Weak/misleading tests: `audit_ip_test.go` tests local helper instead of middleware; `backup_import_isolation_test.go` + parts of `backup_import_validation_test.go`/`credential_throttle_test.go` grep source text; `memtrack_test.go` logs instead of failing; `config_test.go` omits error text check; `server_test.go` skips status check on `/%2e%2e/secret.txt`. **CONFIRMED.**
- **`L-12`** — `internal/security/httpclient.go:20,34` `InsecureSkipVerify` field is silently ignored (fail-closed/safe, misleading API); `internal/app/app.go:534` stale `(public for monitoring)` comment; `internal/mcp/tools.go:97,105,134,143,155,165` inconsistent `*.delete` naming (hard-delete vs soft-archive) & empty `{}` `StructuredContent` (`internal/mcp/tools.go:532`). **CONFIRMED.**
- **`L-13`** — Container & Nginx hardening gaps: `CGO_ENABLED=1` + `gcc/sqlite-dev/sqlite-libs` bloat, redundant `COPY web/dist` (`go-builder`) & `COPY db/migrations` (`runtime`), unused `ARG COMMIT`, `chown -R crm:crm /app` lets app overwrite its binary, `HEALTHCHECK` hits `/health` instead of `/ready`, Compose deprecated `version: '3.8'` / floating tags / missing `read_only` + `cap_drop` + `no-new-privileges` + `service_healthy`, Nginx `client_max_body_size 10m` vs 50 MiB backend + `Host` redirect reflection + missing `includeSubDomains`/`server_tokens off`, K8s `storageClassName: fast-ssd`, no automated backups (`Dockerfile`, `docker-compose.yml`, `nginx/conf.d/crm.conf`, `k8s/deployment.yaml`). **CONFIRMED.**
- **`L-14`** — `Makefile` & `scripts`: `make api` references nonexistent `web` script `api:generate`; `.github/workflows/ci.yml` missing & gitignored (`.gitignore:45`); `make migrate` is POSIX-only, hardcodes port 8080, can orphan child server, leaves `data/credentials.key`; `make frontend` uses `npm install` instead of `npm ci`; `cmd/imapstub` unsynchronized `mm.Messages` (`Makefile`, `.gitignore`, `cmd/imapstub/main.go`). **CONFIRMED.**

### INFORMATIONAL (6)

- **`I-01`** — `response.json` at repo root is a stray committed JSON-RPC `tools/list` dump (exact 92-tool match, zero secrets).
- **`I-02`** — `DESIGN.md` at repo root is a verbatim auto-extracted Zapier home scrape (`2026-11-08`).
- **`I-03`** — `web/AGENTS.md` / `web/GEMINI.md` mandate Astryx/StyleX rules contradicted by the actual codebase (0 Astryx imports).
- **`I-04`** — `web/dist` is disk-served (`os.OpenRoot("web/dist")`), contradicting embedded-SPA claims in `README.md`, `main.go`, `server.go`, `Makefile`, `PRD.md`, and `Implementaion_Plan.md`.
- **`I-05`** — Widespread docs drift across `README.md`, `.env.example`, `PRD.md`, `Implementaion_Plan.md`, `CHANGELOG.md`, and `docs/*.md` (summarized in Section 16; `web/README.md` is Vite starter boilerplate).
- **`I-06`** — `gosec` reports 2 `G101` false positives (`mail/oauth.go:38`, `repository/agents.go:21`), 1 mitigated `G710` (`mail_handlers.go:293`), and 1 dev-stub `G706` (`cmd/imapstub/main.go:140`).

---

## 20. Recommended Improvements (Non-Defect / Architecture)

1. **Per-user RBAC & workspace scoping:** Replace universal `OwnerScopes()` with persisted user roles (`owner`, `admin`, `member`, `viewer`) so multi-user self-hosted teams don't rely solely on `CRM_SECURITY_ADMIN_EMAILS`.
2. **True single-binary embedding (optional):** Either add `//go:embed all:web/dist` to match the single-binary promise, or update docs/Makefile/Dockerfile to state `web/dist` ships beside the binary.
3. **Structured audit & observability:** Route logs strictly to stdout, emit Prometheus histograms for HTTP/MCP latency, expose `/metrics` on an internal-only port, and add a correlation/request ID across REST, MCP, jobs, and `audit_logs`.
4. **Durable job queue & domain event bus:** Back jobs, delayed workflow steps, and webhook deliveries with a SQLite table (`status`, `run_at`, `attempts`, `max_attempts`, `last_error`) so restarts don't drop work and webhooks/workflows gain real event triggers.
5. **Frontend test suite & shared data layer:** Add Vitest + React Testing Library for auth/OAuth redirects, CRM forms, CSV export, and Inbox filtering; consolidate `/auth/me` into an AuthContext; remove unused deps and dead `components.tsx` exports.
6. **CI workflow:** Commit an un-ignored CI pipeline running `go vet`, `go test -race`, `staticcheck`, `govulncheck`, `web` `typecheck`/`lint`/`build`, and `openapi.yaml` route parity verification.
7. **Core CRM roadmap gaps:** Build `activities`/`notes` repositories + timeline API and a unified Customer 360 endpoint/view if part of product scope.

### Recommended Remediation Priority

1. **Immediate (before any production or shared exposure):** `C-01`, `C-02`, `C-03`, `H-01`, `H-02`, `H-03`, `H-10`, `H-13`, `H-14` (Dockerfile Go `1.27.5`).
2. **Next (stability, correctness, and hardening):** `H-04`, `H-05`, `H-06`, `H-07`, `H-08`, `H-09`, `H-11`, `H-12`, `H-15`, `H-16`.
3. **Then (API, MCP, data, and UI fidelity):** `M-01`–`M-26`, prioritizing `M-02`, `M-03`, `M-04`, `M-06`, `M-07`, `M-08`, `M-09`, `M-10`, `M-11`, `M-18`, `M-24`, `M-25`.
4. **Cleanup & hygiene:** `L-01`–`L-14`, `I-01`–`I-05`.

---

## 21. Unverified Areas

| Area | Status | Reason |
|---|---|---|
| `go test -race ./...` | `NOT VERIFIED` | `gcc` unavailable on PATH (Windows host) |
| Frontend `typecheck`, `oxlint`, `vite build`, bundle size | `NOT VERIFIED` | `web/node_modules` not installed; read-only audit prohibited `npm install` |
| Runtime memory targets (<250 / <400 / <500 MiB) & latency | `NOT VERIFIED` | No live server/load benchmark run during audit-only session |
| Docker build / Compose / K8s runtime deployment | `NOT VERIFIED` | No container runtime / cluster verification performed |
| Live interactive browser QA & visual CSS contrast/layout | `NOT VERIFIED` | Browser not launched; no UI/screenshot QA run |
| Live SMTP/IMAP/Google OAuth external delivery | `NOT VERIFIED` | No external provider credentials or test mailboxes |
| Exact `modernc.org/sqlite v1.60.1` `time.Time` bind format in `EmailTracking` (`M-15`) | `NEEDS VERIFICATION` | Static analysis strongly indicates `+0000 UTC` mismatch vs `RFC3339Nano`, not executed directly |
| Go 1.27 `ServeMux` `404` vs `405` on method-constrained routes in `server.go:191-200` | `NEEDS VERIFICATION` | Not executed against live HTTP requests |
| FTS5 tokenizer behavior on pure punctuation / embedded NUL queries | `NEEDS VERIFICATION` | `FuzzSearchQuery` executes 0 queries (`M-07`) |
| `scripts/release.sh` & `monitoring/loki-config.yml` compactor execution | `NOT VERIFIED` | Static inspection only |
| Remaining `gosec` findings (7 `G115`, 6 `G124`, 3 `G304`, 2 `G117`, 2 `G120`, 1 `G103`) | `NOT VERIFIED` | Counted from JSON output; not individually triaged line-by-line |
| `docs/images/*.png` contents | `NOT VERIFIED` | Confirmed files exist; images not visually inspected |

---

## 22. Overall Technical Assessment

TORQ CRM is **not yet production-ready as shipped**, primarily due to three critical blockers (`C-01` lead-conversion NULL scan crash, `C-02` non-production open-signup full-DB exfiltration, and `C-03` broken Compose/K8s boot configs) alongside serious OAuth/MCP authorization gaps (`H-01`–`H-03`), six reachable Go `1.27.4` stdlib vulnerabilities (`H-13`), and broken monitoring/K8s manifests (`H-15`, `H-16`).

At the same time, **the underlying architecture and security primitives are genuinely strong** for a modular-monolith self-hosted CRM: clean Go layering, shared REST/MCP services, parameterized SQL with zero SQLi, solid Argon2id/session/AES-GCM/SSRF/iframe-sandbox foundations, stateless MCP transport, 186 passing Go tests, clean `go vet`, and clean `staticcheck`. Fixing the Critical and High findings is targeted and well-scoped — once addressed (and `web/` tests, OpenAPI parity, and monitoring are brought into sync with actual code), TORQ CRM has a sound foundation for production self-hosting.

---

## 23. Remediation Status (Phase 2 — Verified 2026-12-27)

All actionable Critical, High, Medium, Low, and Informational findings were fixed across 130 modified/deleted tracked files (`+3350 / -4292` lines) plus `internal/mcp/tools_test.go`, without committing or pushing changes.

### Key Fixes Applied
- **Go toolchain & dependency security (`H-13`, web CVEs):** Upgraded `go.mod`, `Dockerfile`, and `scripts/release.sh` to Go `1.27.5` (`govulncheck`: `0` vulnerabilities). Removed 5 unused frontend dependencies (`@astryxdesign/*`, `@stylexjs/stylex`, `framer-motion`; 142 packages removed) and ran `npm audit fix` (`npm audit`: `0` vulnerabilities, fixing `vite` `GHSA-p4f5-76q4-ffq7` critical + `postcss-selector-parser` moderate + 4 high transitive vulns).
- **Database, conversion & search (`C-01`, `H-04`, `M-04`, `M-07`, `M-08`, `L-01`):** Fixed lead-conversion `NULL` text inserts and `sql.NullString` scans, workspace-scoped updates, `Task.ProjectID` ref overwrite (`references.go` slice), archived-pipeline exclusion, deal stage transition metadata/`WonAt`/`LostAt`, `LIKE` escaping, FTS5 `bm25()` ranking + true `Total` + error propagation + active `FuzzSearchQuery`.
- **Auth, OAuth, MCP & security (`C-02`, `H-01`, `H-02`, `H-03`, `H-05`, `H-06`, `H-07`, `H-08`, `H-09`, `M-02`, `M-09`, `M-10`, `M-13`, `M-14`, `M-20`, `M-21`, `M-26`, `L-02`, `L-11`, `L-12`):**
  - Strict non-local config gates (`OAuthSecret >= 32`, `AdminEmails`, non-loopback HTTPS CORS, forbid `CRM_MAIL_INSECURE_SKIP_VERIFY`, default `AllowRegistration=false` & `SessionCookieSecure=true`).
  - OAuth JWT `ActorType: "agent"`, `alg`/`typ` checks, SHA-256 auth-code hashing, atomic refresh rotation, loopback-only `http://` redirect URIs, `DeleteClient` transactional cleanup, per-token rate limiting on `/mcp`, `RevokeWithClientAuth`.
  - MCP `mail.oauth.connect` `integrations:write` authz, `admin.*` `requireOperator` allowlist + multi-user fail-closed check, `bgCtx`/`pollWG` graceful shutdown for `mail.sync`, redacted `audit_logs` on mutating tools, socket-peer-only audit IP (no `X-Forwarded-For` fallback), registered tool-name bucketing in Prometheus metrics, `pipelines.create` `won`/`lost` categories, optional `omitempty` tool schemas, fixed `isAuthError` false positives, webhook fail-closed secret sealing/unsealing, recursive integration SSRF URL check, atomic `VACUUM INTO` backups + `trusted_schema(OFF)` + cross-workspace FK validation on restore.
  - Wired all new setters, `SecurityHeadersMiddlewareWithOptions`, `CrossOriginMiddleware` outside `CSRFEnabled`, `CSRFConfig` `CookieSameSite`/`SessionCookieName`, `AuditMiddlewareWithOptions`, `/api/v1/status` `RequireAdminRead`, and clean shutdown order (`mailSvc`, `mcpServer`, `memTracker`, `jobs`, `srv`, `db`) in `internal/app/app.go`.
  - Added regression tests covering `C-01`, `C-02`, `H-01`, `H-02`, `H-03`, `H-08`, `H-09`, `M-09`, `M-16`, `M-20`, `M-21`, `L-02`, and `L-11`.
- **Frontend (`M-03`, `M-24`, `M-25`, `L-09`, `L-10`):** Fixed `LoginPage` `?next=` fallback, `MailInboxPage` `is_archived: false` + Reply clear + nested button semantics, draft-ID persistence across retries in `EmailsPage`/`MailInboxPage`, `SettingsPage` restore `ConfirmDialog` + file-input reset, `DealsPage` filter preservation on `useRecordRoute`, `AgentsPage`/`WebhooksPage` error states + debounced search + failure reasons, `IntegrationsPage` `last_error`, `McpConnectionsPage` ARIA tablist + `limit: 200` agents, `WorkflowsPage` HTTP-safe UUID fallback + full lookup map, `AdministrationPage` `system`/null actor label, `DashboardPage` default currency, `TasksPage` `recordUrl` links, `CrmUI` `<Link>`, `HomePage` removed `CalDAV`, `api.ts` removed circular type import & bodyless `Content-Type`, `admin-data.ts` `AbortSignal`, `work-data.ts` null-safe items.
- **DevOps, monitoring, OpenAPI & docs (`C-03`, `H-10`–`H-12`, `H-14`–`H-16`, `L-13`, `L-14`, `M-01`, `I-01`–`I-05`):** Updated `Dockerfile` (`golang:1.27.5-alpine`, `CGO_ENABLED=0`, `/ready` healthcheck), `docker-compose.yml` (hardened container, `env_file`, required secrets, `alerts.yml` mount, `service_healthy`), `nginx/nginx.conf` & `nginx/conf.d/crm.conf` (deny `/metrics`, `50m`, `server_tokens off`, HSTS `includeSubDomains`, `limit_req_zone`, fixed Host redirect), `k8s/deployment.yaml` & `k8s/kustomization.yaml` (secrets, Ingress `/metrics` block, `images:` transform, PDB `maxUnavailable: 1`, NetworkPolicy monitoring/outbound ports, `securityContext`), `monitoring/prometheus.yml`/`alerts.yml`/`promtail-config.yml`/`README.md` (real exported metrics only, Compose scrape target), `.env.example`, `Makefile`, `scripts/release.sh`, `api/openapi/openapi.yaml` (all 108 live routes + `securitySchemes` + `/create` POST paths), `README.md`, `cmd/crm/main.go`, `CHANGELOG.md`, `docs/*`. Removed stray `response.json`, `DESIGN.md`, root `base.css`/`tokens.css`, and unused `web/src/assets/{hero.png,react.svg,vite.svg}`.

### Final Verification Results (2026-12-27)
| Check | Result |
|---|---|
| `go vet ./...` (`go1.27.5`) | PASS (`exit 0`) |
| `go test -count=1 ./...` (`go1.27.5`) | PASS (`194` passed across `39` packages, `exit 0`) |
| `staticcheck ./...` (`go1.27.5`) | PASS (`exit 0`) |
| `govulncheck ./...` (`go1.27.5`) | PASS (`No vulnerabilities found`, `exit 0`) |
| `CGO_ENABLED=0 go build ./cmd/crm` | PASS (`exit 0`) |
| `gosec -include=G402,G118,G101,G710,G706,G103,G104,G124,G120,G117,G304 ./...` | `G104`: `8 → 0`, `G118`: `1 → 0`; `20` remaining findings are config-gated/mitigated/FP (`45` total incl. allowlisted SQL concat) |
| `npm ci` (`web/`) | PASS (`exit 0`) |
| `npm audit` (`web/`) | PASS (`found 0 vulnerabilities`) |
| `npm run typecheck` (`tsc -b`) | PASS (`exit 0`) |
| `npm run lint` (`oxlint`) | PASS (`0 errors`, `76 warnings`, `exit 0`) |
| `npm run build` (`vite build`) | PASS (`5.27s`, `exit 0`) |

### Not Verified / Residual Risk
- `go test -race ./...`: NOT RUN (`gcc`/CGO toolchain unavailable in this Windows environment).
- Runtime Docker build, `docker compose up`, Kubernetes apply/NetworkPolicy enforcement, Nginx proxy behavior, and live external SMTP/IMAP/OAuth providers: NOT RUN (static manifest/code fixes verified only).
- Frontend interactive E2E/browser visual tests: NOT RUN (no browser test runner configured in `web/package.json`).
- Remaining `gosec` notices (`G402` gated to local env, `G202`/`G201` allowlisted SQL builders, `G101`/`G117`/`G103`/`G124`/`G120`/`G304`/`G710`/`G706`) and `76` pre-existing `oxlint` warnings were intentionally not silenced with blanket ignores.
