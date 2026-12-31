# TORQ CRM — Complete Feature, Functionality & Integration Status Report

- **Repository:** `https://github.com/Siddu-lingampelli/agent-crm`
- **Audited Ref:** `master` @ `e2fc01a`
- **Date:** 2026-12-31
- **Companion Audit:** [TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md](file:///a:/claude%20code/clones/agent-crm/TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md)
- **Mode:** Read-only verification (no source code changed)

## Status Legend

| Badge | Meaning |
|---|---|
| `WORKING` | Implemented end-to-end; verified in source & tests with no blocking bug |
| `WORKING (ISSUES)` | Usable end-to-end, but has specific bugs/caveats listed |
| `PARTIAL` | Core path exists, important pieces missing or incomplete |
| `STUB / NOT WORKING` | UI/API/tool exists, but execution returns `ErrNotConfigured` or never fires |
| `BROKEN` | Fails unconditionally at runtime in current code |
| `NOT IMPLEMENTED` | Absent or schema-only (no service/API/UI) |
| `NOT VERIFIED` | Needs live VPS, external credentials, or runtime load test |

---

## 1. Quick Summary

- **What works well today:** Core CRM CRUD (Companies, Contacts, Leads, Deals, Tasks, Projects, Calendar), global FTS5 search, owner auth (Argon2id + sessions + CSRF), OAuth 2.1 + PKCE, MCP server (`91/92` tools usable; `mail.oauth.connect` broken), Agent API keys, Gmail/IMAP OAuth settings & REST connect flow, outbound SMTP (via `/send`), open/click tracking, Audit Log, System Health, Backup download, One-Click Updater (host-side systemd), GitHub Releases / What's New UI, Docker Compose production hardening, and Linux CI (`-race` passing).
- **What is broken right now:**
  1. MCP `mail.oauth.connect` (`MCP-01`) — fails at callback (missing `mail_oauth_state` cookie).
  2. `AgentConsolePage` (`FE-01`) — reconnects on every tool click and Disconnect.
  3. `ToastContainer` (`FE-02`) — error/success toasts hidden behind native `<dialog>.showModal()` backdrops.
  4. Outbox `ComposeEditor` (`FE-03`) — edits made after partial `approve -> send` failure are silently discarded on retry.
  5. Inbox `InboundReader` top-toolbar `Reply` (`FE-04`) — keeps stale Forward draft/approved IDs.
  6. `k8s/kustomization.yaml` (`OPS-01`) — generates invalid literal `"${VERSION}"` Kubernetes label.
  7. `mail.Service.UpdateConnection` (`SEC-01`) — **security defect**: changing `imap_host` without re-entering credentials leaks stored password/token to the new host.
- **What is stubbed / not really working yet:**
  1. **Workflows engine** — only `delay` (`<=30s`) executes; all 6 actions, `condition`, `webhook`, `mcp_call` return `ErrNotConfigured`; no automatic triggers (`API-01`).
  2. **Outgoing webhooks** — manual **Test** button works, but CRM events never trigger webhook deliveries (`API-02`).
  3. **Generic integrations (`Sync` & `Test`)** — CRUD + sealed credentials work, but `Sync` and `Test` always return `501 ErrNotConfigured` (`API-08`).
  4. **Email `Approve` button** — marks email `queued` without enqueuing delivery; requires a second `Send` call (`API-03`).
  5. **Admin stubs** — `admin/workflows`, `admin/integrations`, CPU/disk/network metrics return empty/zero (`API-05`).
- **What is not implemented at all:** Standalone `notes` & `activities`, `Customer 360`, `attachments`, `saved_views`, dedicated record-detail routes (`/companies/:id`, etc.), Outlook/Microsoft 365 OAuth, CalDAV, SSO, multi-role RBAC, 2FA/TOTP, PWA/offline mode, custom report builder, template variable interpolation, `sqlc`.

---

## 2. Core CRM Modules

| Feature | Status | UI Route | REST | MCP | What Works / What Is Wrong |
|---|---|---|---|---|---|
| **Companies** | `WORKING (ISSUES)` | `/companies` | Full CRUD + CSV | 5 tools | Works end-to-end. Issues: page-only sort (`FE-06`), custom `size_band`/`status` lost on edit (`FE-07`), no URL/email JS check with `noValidate` (`FE-18`), null-unsafe `items` (`FE-09`), timestamp `CreatedFrom` bug (`DB-01`), unbounded non-tx CSV (`DB-02`), MCP `list` omits `is_client` (`MCP-08`). |
| **Contacts** | `WORKING (ISSUES)` | `/contacts` | Full CRUD + CSV | 5 tools | Works end-to-end. Issues: `FindDuplicate` unused on create & no status enum check (`API-12`), `Create` logs 4xx at `ERROR` (`API-12`), inactive/>1,000 companies missing in picker (`FE-07`), page-only sort (`FE-06`), CSV/timestamp caveats (`DB-01`, `DB-02`). |
| **Leads** | `PARTIAL` | `/leads` | Full CRUD + convert + CSV | 6 tools | Atomic TX conversion (`lead -> company/contact/deal`) works. Issues: `Create` allows `status:"converted"`; `Update` allows non-status edits on converted leads; `Convert` defaults omitted `amount` to `0`, skips currency uppercasing, omits created `contact_id`/`deal_id` (`API-06`); custom select loss (`FE-07`); `KanbanBoard` empty option sends `""` (`FE-11`). |
| **Deals** | `PARTIAL` | `/deals` | Full CRUD + CSV | 5 tools | Pipeline board + CRUD work. Issues: empty `pipeline_id`/`stage_id` returns HTTP `500` FK error (`API-04`); `Update` skips currency uppercasing (`API-11`); `Create` ignores `StageMeta` error (`MCP-08`); `Summary`/`MoveStage` repo methods unexposed; inactive/>1,000 company/contact picker loss (`FE-07`); `KanbanBoard` empty move (`FE-11`). |
| **Pipelines & Stages** | `PARTIAL` | Inside `/deals` | `GET /api/v1/pipelines` only | 3 tools | Read-only in REST/UI; `pipelines.create` is MCP-only (`MCP-07`). No service layer (direct repo). `pipelines.create` does not trim name and silently coerces invalid `category` to `"open"`. `pipelines.list` omits stages. |
| **Tasks** | `WORKING (ISSUES)` | `/tasks` | Full CRUD + complete + CSV | 6 tools | Good overall with server-side sorting, board view (5,000 cap), and `recordUrl` links. Issues: `created_by` accepted in OpenAPI/CSV but ignored (`API-12`); CSV cancel leaves file input set (`FE-16`); MCP `list` omits 11 filters/sort (`MCP-08`); drops `AbortSignal` (`FE-14`). |
| **Projects** | `WORKING (ISSUES)` | `/projects` | Full CRUD + CSV | 5 tools | Good overall with server-side sorting. Issues: CSV cancel leaves file input set (`FE-16`); MCP `list` omits 5 filters/sort (`MCP-08`); drops `AbortSignal` (`FE-14`); unbounded non-tx CSV (`DB-02`). |
| **Calendar** | `PARTIAL` | `/calendar` | Full CRUD + CSV | 5 tools | CRUD + date views work. Issues: `UpdateInput` omits `related_type`/`related_id` — cannot relink after create (`API-12`); `CommunicationsHeader` hides import success banner (`FE-05`); related record shown as plain text, not link (`FE-20`); MCP `delete` soft-archives (`MCP-08`). |

---

## 3. Communications, Email & Mail Integrations

| Feature / Integration | Status | Evidence / What Works / What Is Wrong |
|---|---|---|
| **Google OAuth (Gmail)** | `WORKING (ISSUES)` | Provider ID `"google"` registered in `internal/service/mail/oauth.go:65-75` (`https://mail.google.com/` scope). **Settings UI** saves encrypted Client ID/Secret in `mail_oauth` settings category (falls back to env vars). **REST connect flow** (`MailHandler.BeginOAuthConnect` → `OAuthCallback`) binds `mail_oauth_state` HttpOnly cookie + DB state + PKCE S256. Issues: **MCP `mail.oauth.connect` is `BROKEN` (`MCP-01`)**; PKCE verifiers live only in memory and silently drop above 1,000 (`SEC-07`); `RefreshAccessToken` runs unlocked full-row update (`BE-01`); live Google round-trip is **`NOT VERIFIED`** (needs real Google Cloud credentials + matching redirect URI). |
| **Microsoft / Outlook OAuth** | `NOT IMPLEMENTED` | Only `"google"` exists in `providerList` (`internal/service/mail/oauth.go:65-75`). |
| **Generic IMAP Mailbox Sync** | `WORKING (ISSUES)` | Works via `go-imap` with SSRF pinned-IP dial, TLS 1.2+/STARTTLS, AES-256-GCM password sealing, 60s background poll, and `INSERT OR IGNORE` dedup. Issues: **`SEC-01` High** (`UpdateConnection` allows `imap_host` swap without re-entering password); `SyncNow` spawns untracked goroutine (`BE-02`); `connLocks` never pruned (`INFO-04`). Live IMAP host sync is **`NOT VERIFIED`** without live creds (local `imapstub` dev server exists). |
| **SMTP Outbound Mail** | `WORKING (ISSUES)` | Env SMTP or workspace mailbox fallback (`mailSvc.SMTPConfigForWorkspace`) with SSRF pinned-IP dial & TLS 1.2+. Issues: `SMTPConfigForWorkspace` stops at first enabled OAuth connection, shadowing usable password-auth mailboxes (`BE-07`); `smtpAllowedCIDRs` ignores `CRM_SECURITY_HTTP_CLIENT_ALLOWED_CIDRS` (`BE-06`). Live SMTP send is **`NOT VERIFIED`**. |
| **Outbound Emails (Draft / Approve / Send / Retry)** | `PARTIAL` | Draft CRUD, human-only approval (`ActorType == "user"`), async send queue, and failed retry work. **Issues:** `Approve` marks `queued` without enqueuing delivery (`API-03`); canceled context can strand rows in `sending`/`queued` with no restart reconciliation (`BE-03`); `ComposeEditor` keeps fields editable after partial `approve -> send` (`FE-03`); `emails.retry` returns `{result}` in MCP vs `{retried}` in REST (`MCP-08`). |
| **Email Templates** | `PARTIAL` | CRUD + apply-to-draft work. No variable interpolation (e.g., `{{first_name}}` not substituted). Empty MCP `emails.templates.list` returns JSON `null` (`MCP-04`). |
| **Video Mail Embeds** | `WORKING` | Supports `loom`, `youtube`, `vimeo`, and `mp4` with strict host allowlist + `SAFE_MEDIA_ID` regex. |
| **Email Open / Click Tracking** | `WORKING (ISSUES)` | Pixel `/t/o/{token}.gif` and click redirect `/t/c/{token}?u=...` enforce exact per-email `AllowedTargets` allowlist (empty = closed), ignore `X-Forwarded-For`, and cap events at 10,000/email. Issue: trailing slash in `CRM_PUBLIC_URL` emits `//t/o/` and `//t/c/` double slashes causing 301s (`BE-04`). |
| **Mail Inbox (Read / Reply / Forward / Archive / Link)** | `WORKING (ISSUES)` | Sandboxed HTML preview (`<iframe sandbox="" referrerPolicy="no-referrer">` + CSP), sync button, flag updates. Issues: **top-toolbar `Reply` retains stale Forward draft IDs (`FE-04`)**; `UpdateInboundFlags` skips workspace ref check & cannot clear links (`API-07`); `video` folder filters only current page (`FE-08`); sender hidden `<640px` (`FE-20`). |

---

## 4. Automation, Webhooks & External Integrations

| Feature / Integration | Status | Evidence / What Works / What Is Wrong |
|---|---|---|
| **Workflows & Automation Engine** | `STUB / NOT WORKING` | CRUD, step ordering UI, and execution log storage work. **Execution:** only `delay` (`0..30s`) runs. All 6 actions (`create_task`, `assign_owner`, `add_note`, `update_field`, `create_email_draft`, `notify`), `condition`, `webhook`, and `mcp_call` return `service.ErrNotConfigured` (`API-01`). **Triggers:** `schedule`, `event`, and `webhook` triggers never fire automatically. Also: MCP `workflows.execute` bypasses 64 KiB `trigger_data` cap (`MCP-02`); empty executions return JSON `null` (`MCP-04`). |
| **Outgoing Webhooks** | `PARTIAL` | CRUD, AES-256-GCM secret sealing, and manual **Test** (`POST /api/v1/webhooks/{id}/test` with SSRF-safe HMAC-signed HTTP request) work. **CRM event delivery is NOT implemented** — no domain service dispatches webhooks (`API-02`). Also: `sealSecret` runs before non-blank check and target 5xx maps to HTTP `500` (`API-10`); legacy plaintext `unsealSecret` fallback (`SEC-10`); no page clamp after delete (`FE-10`). |
| **Third-Party Integrations (HubSpot, Slack, etc.)** | `STUB / NOT WORKING` | CRUD, custom provider labels, sealed credentials, and sync-log read UI work. **`Sync` and `Test` always log failed and return `501 ErrNotConfigured` (`API-08`)** — no external provider adapters exist (only Google OAuth for mail is implemented). Also: `integrationFilters` omits `escapeLike` (`DB-07`); `UpdateCredentials` reads `os.Getenv("CRM_ENCRYPTION_KEY")` directly (`API-08`). |

---

## 5. AI Agent, MCP Server & OAuth 2.1

| Feature | Status | Evidence / What Works / What Is Wrong |
|---|---|---|
| **MCP Streamable HTTP Server** | `WORKING (ISSUES)` | Mounted at `/mcp` and `/api/v1/mcp` (`go-sdk v1.8.0`, `Stateless: true, JSONResponse: true`). 92 registered tools (55 mutating, 37 read-only), 89 sharing service layer directly with REST. Issues: `mail.oauth.connect` broken (`MCP-01`), raw internal errors exposed (`MCP-03`), `workflows.execute` no 64 KiB cap (`MCP-02`), fake `total`/`null` slices (`MCP-04`), audit attribution gaps & `remotePeerIP` ignoring `TrustedProxies` (`MCP-05`), `search.global` missing `entities`/`total`/`search:read` (`MCP-06`), `pipelines.*` direct repo (`MCP-07`). |
| **Agent Console (`/agent-console`)** | `BROKEN` | `catalog`/`connect` depend on `selectedTool?.name`, so clicking any tool or **Disconnect** triggers a fresh `initialize` + `tools/list` reconnect loop (`FE-01`). |
| **Agents & Scoped API Keys** | `WORKING (ISSUES)` | CSPRNG 192-bit keys, SHA-256 hashed + AES-256-GCM revealable, expiration/revocation/rotation, per-key & per-agent rate limits, strict scope intersection with parent agent, human-only key issuance/reveal/rotate/update/delete. Issues: non-key mutations (`UpdateAgent` non-`rate_limit`, `Archive`/`Delete`/`Restore`, `RevokeApiKey`) skip `ActorType == "user"` check (`SEC-11`); `AgentsPage` loses custom `provider`/scopes & caps lookup at 200 (`FE-07`); no page clamp after delete (`FE-10`); non-tx `AgentRepository.Delete` (`DB-08`). |
| **OAuth 2.1 + PKCE Server** | `WORKING (ISSUES)` | Discovery (`/.well-known/*`), CSRF-protected `/oauth/register`, cookie-bound `/oauth/authorize` (`S256` PKCE, loopback HTTP only, blocks `admin:*`), single-use `/oauth/token` (HS256 JWT + opaque refresh), `/oauth/revoke`. Issues: no `family_id` replay chain revocation (`SEC-02`); `ChangePassword` leaves pending auth codes valid & `/oauth/revoke` only revokes presented hash (`SEC-03`); `allowOAuthToken` rate limit resets on refresh (`SEC-04`); in-memory consent map eviction (`SEC-07`). |

---

## 6. Search, Dashboard, Import/Export & Backup

| Feature | Status | Evidence / What Works / What Is Wrong |
|---|---|---|
| **Global FTS5 Search** | `WORKING (ISSUES)` | `Ctrl+K` modal searches 6 entities (`companies`, `contacts`, `leads`, `deals`, `tasks`, `projects`) with per-entity scope checks, workspace isolation, and `useRecordRoute` deep links. Issues: cross-table raw `-bm25()` sorting, `total` capped at `6 * limit`, archived rows linger in `fts_*`, dead `emails_fts`/`workflows_fts` triggers, `limit > 50` resets to `10` (`DB-05`), punctuation-only edge case. |
| **Dashboard KPIs & Insights** | `PARTIAL` | Real SQLite aggregations by currency (no page-cap truncation). Issues: `recent_activity` always `[]`, `color` always `""`, top KPIs omit `currency`, duplicate `stage_id`s per currency (`API-11`), attention pills show `0` while loading/errored (`FE-20`), bar chart links lack `aria-label` (`FE-20`). |
| **CSV Export** | `WORKING (ISSUES)` | Formula neutralization (`=`, `@`, non-numeric `+`/`-`). Issues: silently truncates at 100,000 rows (`DB-02`); UI buttons export only the currently loaded page (except `AuditPage`, labeled `"Export page"`) (`FE-21`). |
| **CSV Import** | `PARTIAL` | Works for valid small CSVs. Issues: no `http.MaxBytesReader` body limit, non-transactional partial commits on error, invalid numbers/bools silently become `nil`/`0`/`false`, formula-escape `'` not stripped on round-trip (`DB-02`); UI cancel button doesn't clear `fileInputRef` (`FE-16`); `/calendar` hides success message (`FE-05`). |
| **SQLite Backup Download** | `WORKING (ISSUES)` | Atomic `VACUUM INTO ?`, operator-only (`admin:write` + human session + allowlist). Note: exports full multi-tenant DB including password/session/token hashes (`SEC-09`). |
| **SQLite Backup Import / Restore** | `PARTIAL` | Dedicated single-conn handle, `trusted_schema(OFF)`, `integrity_check`, table allowlist, workspace check, user-ID rewrite, atomic TX. Issues: no `http.MaxBytesReader` (`DB-02`); deletes parent tables before child tables causing partial-backup `CASCADE`/`SET NULL`; only restores 10 tables (omits `calendar_events`, `emails`, `email_templates`, `workflows`, `workflow_executions`); skips polymorphic `related_id` checks on `tasks`/`notes`/`activities`; omits `r.Context()` (`DB-03`). |

---

## 7. Security, Auth, Admin & Observability

| Feature | Status | Evidence / What Works / What Is Wrong |
|---|---|---|
| **Owner Auth (Login / Signup / Logout / Change Password)** | `WORKING (ISSUES)` | Argon2id (64 MiB, 2-slot cap, dummy check for unknown email), SHA-256 session cookies (`HttpOnly`, `SameSite=Lax`, `Secure` in prod), `CrossOriginProtection` + constant-time CSRF. Issues: `ChangePassword` leaves pending OAuth codes valid (`SEC-03`); IP-independent email throttle + shared `"overflow"` bucket (`SEC-06`); `auth.login_failed` only logged when user exists (`SEC-11`); sign-out error hidden in collapsed/mobile sidebar (`FE-15`). |
| **Audit Log** | `WORKING (ISSUES)` | Socket peer IP on MCP, `context.WithoutCancel`, 64 KiB create-body capture, redacted query paths, good UI with shareable filters. Issues: `OldValues`/`NewValues` always `"{}"` (no diffs, `API-12`); `logging.Redact` regex misses `access_token=`, `refresh_token=`, `client_secret=`, `id_token=`, bare `enc:v1:`, JWTs (`SEC-05`); MCP attribution gaps (`MCP-05`). |
| **Admin API (`/api/v1/admin/*`)** | `PARTIAL` | Auth/health/audit/agents/backup/deployment/settings work. **`admin/workflows` & `admin/integrations` return empty; `admin/metrics` CPU/disk/net hardcoded `0`; `admin/schema` omits index columns/FKs (`API-05`).** |
| **System Health & Prometheus `/metrics`** | `WORKING (ISSUES)` | `/health`, `/ready`, `/system` (pauses polling when tab hidden, handles 503 payloads), 512-key bounded `/metrics`. Issue: `/metrics` has no auth in Go (must be blocked by reverse proxy; Nginx/K8s rules exist) (`SEC-08`); `memtrack.sample` reallocates every ~1,000 ticks (`BE-11`); `admin/metrics` zeros (`API-05`). |
| **Release Feed / What's New / Announcements** | `WORKING (ISSUES)` | 30m GitHub Releases auto-check with ETag + bundled `CHANGELOG.md` fallback + dismissible per-tag banner. Issue: `512 KiB` cap & raw-byte UTF-8 truncation (`BE-09`). |

---

## 8. Deployment, Updater, Containers & CI/CD

| Component | Status | Evidence / What Works / What Is Wrong |
|---|---|---|
| **Dockerfile & Docker Compose** | `WORKING (ISSUES)` | Non-root UID 1000, `read_only: true`, `cap_drop: ALL`, `no-new-privileges:true`, loopback `127.0.0.1:8080`, `:?` fail-fast secrets, `512M` limit, `nginx` gated by `--profile nginx`. Issues: unconditional `${VERSION:-dev}`/`${BUILD_ID:-unknown}`/`${GIT_SHA:-unknown}` clobbers `-ldflags` (`OPS-02`); unpinned base/`:latest` monitoring images, unhardened `nginx`/monitoring, broad Promtail mount (`OPS-07`). |
| **One-Click Updater (`cmd/updater`)** | `WORKING (ISSUES)` | Bearer constant-time auth, dirty-tree check, `saveRollbackTag` pinned *before* `git merge` and `docker compose build` (with matching-ID `imageRef` fallback + preflight fail-fast), `git reset --keep` before rollback `up -d --no-deps`, blank build-log skip, mount verification, mutex. Issues: `osRunner.Stream` ignores `sc.Err()` / 256 KiB cap (`OPS-04`); no `ListenAddr` validation / TLS (`OPS-05`); systemd runs `root`, `TimeoutStopSec=300` < `20m` (`OPS-06`); minor `u.redact` race & branch check (`OPS-13`); `DeploymentHandler.Update` swallows bad JSON (`BE-10`); `DeploymentPage` poll race (`FE-12`). **VPS binary rebuild/restart is `NOT VERIFIED`.** |
| **Kubernetes / Kustomize (`k8s/`)** | `BROKEN` | `k8s/kustomization.yaml` injects invalid literal `"${VERSION}"` label (`OPS-01`); `crm-secrets` ships empty `stringData` (`OPS-03`); overbroad RFC 1918 `CRM_TRUSTED_PROXIES`, egress `to: []`, deprecated `configuration-snippet` (`OPS-09`). |
| **Nginx (`nginx/`)** | `WORKING (ISSUES)` | `server_tokens off`, TLS 1.2/1.3, HSTS, exact `location = /metrics` 403. Issues: missing `limit_req_status 429;`, error-page security headers, literal `crm.example.com` (`OPS-12`). |
| **Monitoring (`monitoring/`)** | `PARTIAL` | Alerts and Grafana dashboard match metric names. Issues: `prometheus.yml` mixes K8s SD jobs & nonexistent `alertmanager:9093` into Compose; Loki `auth_enabled: false` (`OPS-11`); Promtail scrapes all host containers (`OPS-07`). |
| **GitHub Actions CI & Release** | `WORKING (ISSUES)` | CI run `52915974962` on `e2fc01a` **PASS** (Go vet, `-race` test, build; Web typecheck, lint, build). `release.yml` bundles Linux `torq-updater` + checksums + SemVer guard. Issues: mutable `@v7` action tags & no `govulncheck` / approval gate (`OPS-08`). |
| **Local Release Script (`scripts/release.sh`)** | `PARTIAL` | Defects & drift vs `release.yml`: unauth benchmarks leak `SERVER_PID` and write `data/crm.db`, omits `torq-updater`, mismatched archive/checksum names, duplicate `:latest` tarball, raw JSON manifest (`OPS-10`). |
| **Documentation** | `PARTIAL` | `LICENSE` clean (Apache 2.0), `one-click-update.md` mostly accurate (line 26 stale). `README.md`, `monitoring/README.md`, `PRD.md`, `Implementaion_Plan.md`, `docs/{admin,api,developer,user}-guide.md`, and `TORQ_CRM_GITHUB_RELEASE_SETUP_REPORT.md` have stale claims (`DOC-01`). |

---

## 9. Frontend Routes Status (All 26 Routes in `web/src/App.tsx`)

| Route | Status | Key Note |
|---|---|---|
| `/` (`HomePage`) | `WORKING (ISSUES)` | Reduced-motion interval / tier redraw polish (`FE-20`). |
| `/login` | `WORKING` | Open-redirect guarded via `safeInternalPath`. |
| `/signup` | `WORKING (ISSUES)` | `noValidate` skips email format check (`FE-18`). |
| `/administration` | `WORKING` | Redirects to `/admin`. |
| `/activity` | `WORKING` | Redirects to `/audit` preserving query/hash. |
| `/admin` | `WORKING (ISSUES)` | Health payload handles 503; drops `AbortSignal` (`FE-14`). |
| `/dashboard` | `WORKING (ISSUES)` | `0` pills on load/error, check icon on copy error, bar `aria-label` (`FE-20`). |
| `/leads` | `WORKING (ISSUES)` | Page-only sort, null-unsafe `items`, custom select loss, hidden dialog toast, `KanbanBoard` empty move. |
| `/deals` | `WORKING (ISSUES)` | Same CRM caveats + inactive picker loss + cleared amount/prob `0`. |
| `/contacts` | `WORKING (ISSUES)` | Same CRM caveats + inactive company loss + untrimmed inputs. |
| `/companies` | `WORKING (ISSUES)` | Same CRM caveats + `size_band`/`status` custom loss + no URL/email check. |
| `/tasks` | `WORKING (ISSUES)` | Server sort works; CSV cancel ref (`FE-16`); drops `signal`. |
| `/projects` | `WORKING (ISSUES)` | Server sort works; CSV cancel ref (`FE-16`); drops `signal`. |
| `/inbox` | `WORKING (ISSUES)` | **Toolbar `Reply` stale Forward ID (`FE-04`)**; page-only `video` filter (`FE-08`); hidden sender `<640px`. |
| `/outbox` | `WORKING (ISSUES)` | **`ComposeEditor` discards edits after approve (`FE-03`)**; redundant refetch on templates tab. |
| `/calendar` | `WORKING (ISSUES)` | **Import success banner invisible (`FE-05`)**; related record plain text. |
| `/agent-console` | `BROKEN` | **Auto-reconnect loop on tool click & Disconnect (`FE-01`)**. |
| `/workflows` | `PARTIAL` | UI good, backend executes only `delay` (`API-01`). |
| `/integrations` | `PARTIAL` | UI good, backend `Sync`/`Test` return `501` (`API-08`). |
| `/webhooks` | `PARTIAL` | UI/test work, CRM events never dispatch (`API-02`); no page clamp (`FE-10`). |
| `/agents` | `WORKING (ISSUES)` | Custom provider/scopes loss, 200 cap (`FE-07`), no page clamp (`FE-10`). |
| `/mcp-connections` | `WORKING (ISSUES)` | `t.user_id.slice` unguarded, `regScopes` not reset, raw `fetch` missing 401 redirect. |
| `/audit` | `WORKING (ISSUES)` | Strong UI; drops `AbortSignal` (`FE-14`). |
| `/system` | `WORKING (ISSUES)` | Pauses when hidden, handles 503; drops `signal` on metrics/queues. |
| `/deployment` | `WORKING (ISSUES)` | Polling lacks seq/abort guard & retry cap (`FE-12`); `role="log"` flood risk. |
| `/settings` | `WORKING (ISSUES)` | Google OAuth card + backup/restore work; raw `fetch` lacks 401 redirect; no `.db` cancel button. |
| `*` (`NotFoundPage`) | `WORKING` | Clean 404 screen. |

---

## 10. Not Implemented / Schema-Only Features

- Standalone `notes` & `activities` (tables exist in `00002_core_schema.sql:191-218`; no model/repo/service/API/UI).
- `audit_events` (legacy table superseded by `audit_logs`).
- `attachments` & `saved_views` (tables exist in `00002_core_schema.sql:271-294`; unused).
- `Customer 360` unified record view & dedicated detail routes (`/companies/:id`, `/contacts/:id`, `/leads/:id`, `/deals/:id`).
- Microsoft / Outlook OAuth, CalDAV sync, SSO, multi-role RBAC, 2FA/TOTP, PWA/offline manifest & service worker, custom report builder, duplicate merge UI, `sqlc`, email template variable interpolation, automated frontend test suite.

---

## 11. Not Verified (Needs Live Environment / Credentials / Tools)

- Live VPS deployment status (`https://siddu-crm.duckdns.org`), running `crm` container version, and host `torq-updater` version.
- Real Google Cloud OAuth consent/token refresh + Gmail IMAP/SMTP round-trip.
- Real external SMTP server delivery and pixel/click tracking from external mail clients.
- Runtime RAM/CPU/throughput targets (`<250 / <400 / <500 MiB`).
- Visual/pixel browser QA at desktop and mobile widths.
- `govulncheck` vulnerability scan (not installed locally) and local `-race` (no `gcc`, **verified PASS in Linux CI run `52915974962`**).

---

## 12. Shortest Priority Fix List

1. **Security & Broken Runtime Flows (Fix First):** `SEC-01` (IMAP host swap), `MCP-01` (`mail.oauth.connect`), `FE-01` (`AgentConsolePage`), `FE-02` (dialog toast visibility), `FE-03` (`ComposeEditor`), `FE-04` (`InboundReader` `Reply`), `OPS-01` (`k8s/kustomization.yaml`).
2. **Core Reliability & Data Integrity:** `API-03` (`email.Approve`), `DB-01` (timestamps), `DB-02` (upload limits + tx `ImportCSV` + export truncation), `DB-03` (backup restore order + 5 missing tables), `API-04` (deal empty pipeline/stage), `API-06` (lead convert), `API-07` (`UpdateInboundFlags`), `BE-01`–`BE-04`, `SEC-05`, `OPS-02`–`OPS-06`.
3. **Truth-in-Advertising / Automation:** Implement or clearly gate/label `API-01` (workflows), `API-02` (webhook dispatch), `API-05` (admin stubs), and `API-08` (integrations `Sync`/`Test`).
