# Changelog

All notable changes to **TORQ CRM** (`agent-crm`) will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

> **Release status:** No Git tag or GitHub Release has been published yet.
> The planned first tagged release is **`v0.1.0`**, matching the current
> default version in `internal/config/config.go`, `internal/mcp/server.go`,
> and `api/openapi/openapi.yaml`. See [CONTRIBUTING.md](CONTRIBUTING.md#release-process)
> for the release policy and checklist.

## [Unreleased]

### Added

- **Core CRM & Data Management:** Shared CRM views for Companies, Contacts, Leads, and Deals with card/table/board layouts, native editors, per-entity CSV import/export, SQLite `.db` backup download and restore, and a custom 404 page.
- **Email Inbox & Tracking:** IMAP mailbox connections with auto-linking, Gmail OAuth connect flow, and email open/click engagement tracking tokens.
- **MCP & OAuth 2.1:** Embedded Streamable HTTP endpoint at `/mcp` (plus `/api/v1/mcp`), OAuth 2.1 + PKCE with metadata discovery and Dynamic Client Registration, unauthenticated MCP discovery, pipeline MCP tools, and per-tool observability metrics.
- **Agents, API Keys & Users:** Self-service user signup with isolated per-account workspaces, API key reveal/rotate/revoke/delete workflows, permanent Agent deletion, and Agent disable/restore actions.
- **Workspace UI & Brand:** TORQ branding, redesigned homepage and auth pages, soft charcoal sidebar/navbar, Eye Protection warm-tint mode, global toast notification system, and CRM dashboard metrics bar.
- **Project & Release Readiness:** Apache 2.0 `LICENSE`, complete `README.md` with screenshots and MCP client config, `CONTRIBUTING.md`, `SECURITY.md`, GitHub Actions CI and tag-based release workflows, and `.github/release.yml` release-note categories.

### Changed

- **Performance:** Reduced idle RAM usage through default startup `GOMEMLIMIT`, runtime config tuning, and password hashing adjustments (`a66988f`).
- **Mail Providers:** Removed the Outlook mail provider from the inbox (`6064bea`).
- **Runtime Toolchain:** Upgraded project Go version to `1.27.5`.
- **MCP Endpoint:** Standardized primary MCP Streamable HTTP endpoint path to `/mcp` (`8636858`).

### Fixed

- **Audit Remediation (`7067495`):** Resolved audit findings across Go backend, MCP server, web frontend, OpenAPI spec, Docker, Kubernetes, and documentation.
- **CRM & Mail Fixes:** Fixed card/board pagination, lead source/priority filtering, mixed-currency summaries, stale search responses, partial bulk archive reporting, empty-list CSV Export/Import button state, OAuth callback provider lookup, Agent Console `/api/v1/mcp` session auth and StrictMode abort handling, MCP schema required fields, and 404 narrow-screen overflow.
- **Database & Tests:** Fixed SQLite `journal_mode` persistence, rate-limiter fuzz test config initialization, search fuzz test sqlite driver import, `gosec` SQL allowlist annotations, `staticcheck` findings, and memory leak detection test.

### Security

- Restricted `/api/v1/admin/*` endpoints and MCP admin tools to named operator emails (`CRM_SECURITY_ADMIN_EMAILS`).
- Enforced SSRF private-IP blocking on IMAP hosts and webhook/integration URLs at create and update time, plus port range validation.
- Sealed webhook signing secrets and API keys at rest; stopped returning raw webhook secrets on reads; throttled API-key reveal/rotate.
- Isolated backup imports from the pooled connection and database directory, and validated imported SQLite schemas.
- Scoped manual mail sync, mail credential reads, and company `owner_id` validation to the caller's workspace.
- Refused production boot with credentialed localhost CORS and missing required security configuration.
- Bounded stored workflow trigger payloads to 64 KiB and recorded socket peer IP (not untrusted `X-Forwarded-For`) on MCP audit rows.
- Hardened CSRF protection, IMAP STARTTLS certificate handling, and production `.env` tracking guard.

### Breaking Changes

- None published yet (first tagged release pending).

## Pre-release Baseline (2026-11-08 — untagged)

> Internal milestone recorded prior to public GitHub release setup. **Not** a published Git tag or GitHub Release.

- **Foundation & Core Domain:** SQLite schema, Goose migrations, core CRM entities, and indexes.
- **API & HTTP Server:** REST API, OpenAPI specification, middleware chain, and idempotency support.
- **Frontend SPA:** React 19, TypeScript, Vite, and Tailwind CSS workspace.
- **Authentication & Authorization:** Argon2id password hashing, session cookies, CSRF double-submit, RBAC, and API keys.
- **Background Jobs:** Bounded worker pool with priority queue, retries/backoff, and DLQ.
- **Integrations & Extensibility:** Webhooks, MCP server, and IMAP/SMTP email support.
- **Observability:** Prometheus `/metrics`, `/health`, `/ready`, and structured logging.
- **Security Hardening:** SSRF guards, rate limiting, secure HTTP client, and credential encryption.
- **Memory & Performance:** `MemoryTracker`, budget tiers, `GOMEMLIMIT`, and leak tests.
- **Deployment Assets:** Multi-arch build script, Dockerfile, Docker Compose, Kubernetes manifests, monitoring stack, and guides.

[Unreleased]: https://github.com/Siddu-lingampelli/agent-crm/commits/master
