# TORQ CRM (`agent-crm`)

[![Release](https://img.shields.io/github/v/release/Siddu-lingampelli/agent-crm?include_prereleases&label=release)](https://github.com/Siddu-lingampelli/agent-crm/releases)
[![CI](https://github.com/Siddu-lingampelli/agent-crm/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/Siddu-lingampelli/agent-crm/actions/workflows/ci.yml)
[![Stars](https://img.shields.io/github/stars/Siddu-lingampelli/agent-crm?style=flat)](https://github.com/Siddu-lingampelli/agent-crm)
[![Last Commit](https://img.shields.io/github/last-commit/Siddu-lingampelli/agent-crm/master)](https://github.com/Siddu-lingampelli/agent-crm/commits/master)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)

![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![TypeScript](https://img.shields.io/badge/TypeScript-7.0-3178C6?logo=typescript&logoColor=white)
![SQLite](https://img.shields.io/badge/SQLite-WAL%20%2B%20FTS5-003B57?logo=sqlite&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-Ready-2496ED?logo=docker&logoColor=white)
![MCP](https://img.shields.io/badge/MCP-Streamable%20HTTP-6E56CF)

A self-hosted, modular-monolith CRM built with **Go**, **React + TypeScript**, and **SQLite (FTS5)** — designed for both human teams and AI agents via an integrated **Model Context Protocol (MCP)** server with **OAuth 2.1 + PKCE**.

> **Core principle:** Single process, single database, zero external runtime dependencies (serves built `web/dist` assets from disk).

---

## Table of Contents

- [Features](#features)
- [Screenshots](#screenshots)
- [Architecture](#architecture)
- [Tech Stack](#tech-stack)
- [Quick Start](#quick-start)
  - [Prerequisites](#prerequisites)
  - [Local Development](#local-development)
  - [Single-Binary Production Build](#single-binary-production-build)
  - [Docker Compose Deployment](#docker-compose-deployment)
  - [Kubernetes Deployment](#kubernetes-deployment)
- [Configuration](#configuration)
- [MCP & AI Agent Integration](#mcp--ai-agent-integration)
- [Testing & Verification](#testing--verification)
- [Project Structure](#project-structure)
- [Documentation](#documentation)
- [Versioning & Releases](#versioning--releases)
- [Contributing & Security](#contributing--security)
- [License](#license)

---

## Features

- **Core CRM Entities:** Manage **Companies**, **Contacts**, **Leads** (with one-click conversion to Contact + Company + Deal), **Deals** across customizable **Pipelines & Stages**, **Tasks**, **Projects**, and **Calendar Events**.
- **Full-Text Search (FTS5):** Fast global search across all CRM records via `/api/v1/search` and the `search.global` MCP tool.
- **Email & Inbox Sync:**
  - Outbound email drafts, approval workflow, templates, and SMTP delivery (or fallback to connected mailbox credentials).
  - Inbound **IMAP** mailbox sync and provider OAuth connections (`/api/v1/mail/*`, `/api/v1/inbox/*`).
  - Open and click engagement tracking (`/t/o/{token}`, `/t/c/{token}`).
- **Automation & Extensibility:**
  - **Workflows** with execution history (`/api/v1/workflows/*`).
  - **Webhooks** with test delivery (`/api/v1/webhooks/*`).
  - **Integrations** with AES-256-GCM credential sealing and sync logs (`/api/v1/integrations/*`).
- **CSV Import/Export & Backups:** Per-entity CSV import/export for Companies, Contacts, Leads, Deals, Tasks, Projects, and Calendar Events, plus full workspace database backup/restore (`/api/v1/admin/backup/download`, `/api/v1/admin/backup/import`).
- **Embedded MCP Server:** Streamable HTTP MCP endpoint (`/mcp` and `/api/v1/mcp`) with OAuth 2.1 discovery (`/.well-known/oauth-protected-resource`, `/.well-known/oauth-authorization-server`), Dynamic Client Registration (`/oauth/register`), and Authorization Code + PKCE (`/oauth/authorize`, `/oauth/token`, `/oauth/revoke`).
- **Security & Observability:**
  - Session cookies + CSRF double-submit (`X-CSRF-Token`), CORS, token-bucket rate limiting, SSRF private-IP blocking, and audit logging.
  - Operator allowlist (`CRM_SECURITY_ADMIN_EMAILS`) for privileged `/api/v1/admin/*` endpoints.
  - Built-in `/health`, `/ready`, and Prometheus `/metrics` endpoints with Grafana dashboards in `monitoring/`.

---

## Screenshots

### CRM Dashboard
![TORQ CRM Dashboard](docs/images/dashboard.png)

### Leads Management
![TORQ CRM Leads](docs/images/leads.png)

---

## Architecture

One Go process (`cmd/crm`) serves everything:

```text
┌─────────────────────────────────────────────────────────────┐
│                        TORQ CRM (Go)                        │
│                                                             │
│  ├── Built React SPA (web/dist, served from disk)           │
│  ├── REST API (/api/v1/*)                                   │
│  ├── MCP Streamable HTTP (/mcp, /api/v1/mcp)                │
│  ├── OAuth 2.1 Server (/oauth/*, /.well-known/*)            │
│  ├── Background Worker Pool (jobs, mail sync, webhooks)     │
│  ├── Observability (/health, /ready, /metrics)              │
│  └── SQLite + WAL + FTS5 (data/crm.db, Goose migrations)    │
└─────────────────────────────────────────────────────────────┘
```

---

## Tech Stack

- **Backend:** Go (`1.27.5`), `modernc.org/sqlite` (pure-Go SQLite with WAL & FTS5), `pressly/goose/v3` (migrations), `modelcontextprotocol/go-sdk`, `emersion/go-imap` & `emersion/go-message`, `golang.org/x/time`
- **Frontend:** React 19, TypeScript, Vite 8, Tailwind CSS, Anime.js, Lucide Icons, `oxlint`
- **Infrastructure:** Docker multi-stage build, Nginx reverse proxy, Prometheus & Grafana, Kubernetes manifests (`k8s/`)

---

## Quick Start

### Prerequisites

- **Go** (`1.27.5` as declared in `go.mod`)
- **Node.js** (v24+ recommended) and **npm**
- **Make** (optional, for convenience targets)

### Local Development

1. **Start the Go backend** (defaults to `127.0.0.1:8080`, SQLite at `data/crm.db`, `CRM_ENV=development`):

   ```sh
   go run ./cmd/crm
   ```

   *(Optional)* Set `CRM_OWNER_EMAIL` and `CRM_OWNER_PASSWORD` on first run to automatically bootstrap the initial owner account, or register via the UI.

2. **Start the Vite frontend dev server** in a second terminal:

   ```sh
   cd web
   npm install
   npm run dev
   ```

   Vite proxies `/api`, `/oauth`, `/mcp`, `/.well-known`, and `/assets` to `http://127.0.0.1:8080`.

### Single-Binary Production Build

Build the frontend and Go binary (`bin/crm` serves `web/dist` from disk):

```sh
make build
```

This produces `bin/crm` (or `bin/crm.exe` on Windows). Run it with your production environment variables configured:

```sh
./bin/crm
```

### Docker Compose Deployment

1. **Create your `.env` file** from the template:

   ```sh
   cp .env.example .env
   ```

2. **Set required production variables** in `.env`:
   - `CRM_OWNER_EMAIL` & `CRM_OWNER_PASSWORD` (bootstraps the first user)
   - `CRM_OAUTH_SECRET` (`openssl rand -hex 32`)
   - `CRM_ENCRYPTION_KEY` (`openssl rand -hex 32`)
   - `CRM_PUBLIC_URL` (e.g., `https://crm.example.com`)
   - `CRM_SECURITY_CORS_ORIGINS` (matching your frontend origin)
   - `CRM_SECURITY_ADMIN_EMAILS` (comma-separated operator emails)

3. **Start the stack** (CRM only — add `--profile nginx` to include bundled Nginx):

   ```sh
   docker compose up -d
   # Or with bundled Nginx:
   # docker compose --profile nginx up -d
   ```

   To also start **Prometheus** (`127.0.0.1:9090`) and **Grafana** (`127.0.0.1:3000`):

   ```sh
   docker compose --profile monitoring up -d
   ```

### Kubernetes Deployment

Kubernetes manifests and Kustomize configuration are provided in `k8s/`. See [k8s/README.md](k8s/README.md) for rendering `${VERSION}`, `${BUILD_ID}`, and `${GIT_SHA}` placeholders and configuring `crm-secrets`.

---

## Configuration

See [`.env.example`](.env.example) for all supported environment variables and defaults.

When `CRM_ENV` is set to `production` or any non-local environment (anything other than `development`, `local`, or `test`), the server enforces strict startup checks and **refuses to boot** unless all of the following are set:

- `CRM_OAUTH_SECRET` (at least 32 characters; HMAC key for JWT access tokens)
- `CRM_ENCRYPTION_KEY` (64-character hex-encoded 32-byte AES-256-GCM key)
- `CRM_SECURITY_ADMIN_EMAILS` (comma-separated operator allowlist)
- `CRM_SECURITY_SESSION_COOKIE_SECURE=true`
- `CRM_SECURITY_CSRF_ENABLED=true`
- `CRM_SECURITY_CORS_ORIGINS` (non-localhost HTTPS origins when credentials are allowed)

Key optional/operational variables:

| Variable | Description | Default |
|---|---|---|
| `CRM_HTTP_HOST` / `CRM_HTTP_PORT` | Bind address and port | `127.0.0.1` / `8080` |
| `CRM_DATABASE_PATH` | SQLite database file path | `data/crm.db` |
| `CRM_ENCRYPTION_KEY` | AES-256-GCM key for integration/mail credentials | Auto-generated locally in dev |
| `CRM_PUBLIC_URL` | External base URL for OAuth callbacks & email tracking | — |
| `CRM_SECURITY_ADMIN_EMAILS` | Comma-separated operator allowlist for `/api/v1/admin/*` | — |
| `CRM_SMTP_HOST` / `CRM_SMTP_PORT` | Outbound SMTP relay (falls back to connected IMAP mailbox) | `587` |
| `CRM_UPDATER_URL` / `CRM_UPDATER_TOKEN` | Optional host-side `torq-updater` endpoint and 32+ char token (see [`docs/one-click-update.md`](docs/one-click-update.md)) | — |

---

## MCP & AI Agent Integration

TORQ CRM exposes an embedded **MCP Streamable HTTP** server at:

- `POST /mcp` (and `/api/v1/mcp`)

![TORQ CRM MCP Connections](docs/images/mcp-connections.png)

Supported authentication methods:
1. **OAuth 2.1 + PKCE** (with RFC 8414 / RFC 9728 metadata discovery and Dynamic Client Registration)
2. **Bearer Token / API Key**
3. **Browser Session Cookie**

### Copy-Paste MCP Client Config

For MCP clients that connect via Streamable HTTP with an API key (generated from **Administration → MCP connections** or **Agents & API**):

```json
{
  "mcpServers": {
    "torq-crm": {
      "url": "http://127.0.0.1:8080/mcp",
      "headers": {
        "Authorization": "Bearer YOUR_CRM_API_KEY"
      }
    }
  }
}
```

> For OAuth 2.1 clients, point your client to `http://127.0.0.1:8080/mcp` (or `https://your-domain/mcp`) and it will automatically discover the OAuth endpoints via `/.well-known/oauth-protected-resource` and `/.well-known/oauth-authorization-server`.

Exposed MCP tool groups include:
- `companies.*`, `contacts.*`, `leads.*` (`list`, `get`, `create`, `update`, `archive`, `convert`)
- `deals.*`, `pipelines.*` (`list`, `create`, `stages`)
- `tasks.*`, `projects.*`, `calendar_events.*`
- `search.global`
- `emails.*`, `emails.templates.*`, `mail.oauth.*`, `inbox.*`
- `workflows.*`, `integrations.*`, `webhooks.*`
- `admin.audit_logs.list`, `admin.settings.*`, `admin.schema.get`, `admin.stats.get`

---

## Testing & Verification

Run the full test suite (Go tests + frontend typecheck, lint, and build):

```sh
make test
```

Individual targets:

```sh
make test-go     # Run Go unit & integration tests (go test ./...)
make test-web    # Run TypeScript check, oxlint, and Vite production build
make lint        # Run go vet ./...
make fmt         # Run go fmt ./...
make migrate     # Apply migrations to a scratch DB and run PRAGMA integrity_check
```

---

## Project Structure

```text
.
├── api/openapi/         # OpenAPI specification (openapi.yaml)
├── cmd/
│   ├── crm/             # Main application entrypoint
│   ├── imapstub/        # Local IMAP stub for testing
│   └── updater/         # Host-side one-click updater daemon
├── db/migrations/       # Goose SQLite migrations (00001–00018)
├── docs/                # User, Admin, Developer, API, and UI guides
├── internal/
│   ├── app/             # Application wiring, routing, pipelines
│   ├── auth/            # Password hashing, sessions, owner bootstrap
│   ├── config/          # Environment & security configuration
│   ├── db/              # SQLite connection pool, WAL, migrations
│   ├── httpserver/      # REST handlers, CSRF/audit middleware
│   ├── jobs/            # Bounded background worker pool
│   ├── mcp/             # MCP Streamable HTTP server & tool definitions
│   ├── metrics/         # Prometheus metrics exporter
│   ├── repository/      # Data access layer
│   ├── security/        # Rate limiting, SSRF guard, encryption
│   └── service/         # Domain business logic (CRM, mail, OAuth, workflows)
├── k8s/                 # Kubernetes deployment & kustomize manifests
├── monitoring/          # Prometheus & Grafana provisioning
├── nginx/               # Nginx reverse proxy & TLS config
├── scripts/             # Release scripts
└── web/                 # React + TypeScript + Vite frontend
```

---

## Documentation

- [Product Requirements (PRD)](PRD.md)
- [Implementation Plan](Implementaion_Plan.md)
- [OpenAPI Specification](api/openapi/openapi.yaml)
- [Developer Guide](docs/developer-guide.md)
- [User Guide](docs/user-guide.md)
- [Admin Guide](docs/admin-guide.md)
- [API Docs](docs/api-docs.md)
- [Security Review](docs/security-review-2026-11-10.md)
- [Changelog](CHANGELOG.md)

---

## Versioning & Releases

TORQ CRM follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html) (`MAJOR.MINOR.PATCH`) with annotated Git tags (`vMAJOR.MINOR.PATCH`).

- No GitHub Release has been published yet; the planned first tagged release is **`v0.1.0`**.
- Pushing a `v*` tag triggers automated cross-platform builds (`linux/amd64`, `linux/arm64`, `darwin/arm64`, `windows/amd64`), SHA-256 checksums, and GitHub Release creation via [`.github/workflows/release.yml`](.github/workflows/release.yml).
- See [CHANGELOG.md](CHANGELOG.md) for unreleased changes and [CONTRIBUTING.md](CONTRIBUTING.md#release-process) for the step-by-step release checklist.

---

## Contributing & Security

- Read [CONTRIBUTING.md](CONTRIBUTING.md) for local setup, commit conventions, PR checks, and the release process.
- Report security vulnerabilities privately following [SECURITY.md](SECURITY.md) — do not open public issues for security bugs.

---

## License

This project is licensed under the [Apache License 2.0](LICENSE).
