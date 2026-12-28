# Contributing to TORQ CRM

Thank you for contributing to **TORQ CRM** (`agent-crm`). All contributions are licensed under the [Apache License 2.0](LICENSE).

## Prerequisites

- **Go:** `1.27.5` (matching `go.mod`)
- **Node.js:** `24+` and **npm**
- **Git:** `2.40+`
- **Make:** optional (convenience targets in `Makefile`)

## Local Development Setup

```sh
git clone https://github.com/Siddu-lingampelli/agent-crm.git
cd agent-crm
```

Start the Go backend (defaults to `127.0.0.1:8080`, SQLite at `data/crm.db`, `CRM_ENV=development`):

```sh
go run ./cmd/crm
```

In a second terminal, start the Vite dev server (proxies `/api`, `/oauth`, `/mcp`, `/.well-known`, and `/assets` to `http://127.0.0.1:8080`):

```sh
cd web
npm ci
npm run dev
```

Optionally set `CRM_OWNER_EMAIL` and `CRM_OWNER_PASSWORD` on first run to bootstrap an owner account, or register through `/signup`.

## Branching & Commits

- Default branch: `master`
- Create short-lived branches from `master`:
  - `feat/<short-name>` — new features
  - `fix/<short-name>` — bug fixes
  - `docs/<short-name>` — documentation
  - `chore/<short-name>` — tooling, CI, or maintenance
- Use [Conventional Commits](https://www.conventionalcommits.org/):
  - Format: `<type>(<optional-scope>): <concise summary>`
  - Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `chore`, `build`, `ci`
  - Mark breaking changes with `!` (e.g., `feat(api)!: rename field`) or a `BREAKING CHANGE:` footer.

## Project Guidelines

- Keep REST API handlers and MCP tools sharing the same `internal/service/*` business logic.
- Follow existing Go formatting (`go fmt ./...`) and keep changes scoped to the task.
- Reuse shared frontend primitives and design tokens in `web/src/tokens.css` rather than introducing duplicate styles.
- Never commit secrets, `.env` files, `credentials.key`, TLS keys, or SQLite database files (`*.db`, `*.db-wal`, `*.db-shm`).
- Add or update tests and documentation (including `api/openapi/openapi.yaml` when API behavior changes) alongside code changes.

## Verification Before Opening a Pull Request

Run all checks that match the files you changed:

```sh
# Backend
go fmt ./...
go vet ./...
go test -race -count=1 ./...
go build -o bin/crm ./cmd/crm

# Frontend
cd web
npm run typecheck
npm run lint
npm run build
```

Or run `make test` to execute both `test-go` and `test-web`.

## Pull Request Checklist

- [ ] Changes stay focused and match existing architecture and conventions.
- [ ] Backend tests, `go vet`, and build pass (if backend or shared files changed).
- [ ] Frontend `typecheck`, `lint`, and `build` pass (if `web/` changed).
- [ ] Documentation and `CHANGELOG.md` (`[Unreleased]`) updated for user-facing changes.
- [ ] No secrets, tokens, local DB files, or unrelated edits included.
- [ ] Security-sensitive issues are **not** posted publicly — see [SECURITY.md](SECURITY.md).

## Versioning Policy

TORQ CRM follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html) (`MAJOR.MINOR.PATCH`) using Git tags formatted as `vMAJOR.MINOR.PATCH`:

- **Pre-1.0 (`0.x.y`):** Initial public development. Minor bumps (`0.x.0`) may include breaking API, MCP tool, or schema changes; patch bumps (`0.0.x`) cover backward-compatible fixes and small improvements.
- **Stable (`1.0.0+`):**
  - `MAJOR`: incompatible REST API, MCP tool schema, config, or migration changes.
  - `MINOR`: backward-compatible new features.
  - `PATCH`: backward-compatible bug fixes, security fixes, and performance improvements.
- **Pre-releases:** use SemVer suffixes such as `v0.1.0-rc.1`.
- **Single source of truth:** Git tags (`vMAJOR.MINOR.PATCH`) inject `main.version` at build time via `-ldflags` in `Dockerfile`, `scripts/release.sh`, and `.github/workflows/release.yml`.

## Release Process

Only maintainers with push access to `master` and tags should cut releases.

### 1. Update the changelog

Move entries from `## [Unreleased]` in `CHANGELOG.md` into a new dated section `## [X.Y.Z] - YYYY-MM-DD`, clearly grouping items under:

- **Added** — new features
- **Changed** — behavior, performance, or configuration changes
- **Fixed** — bug fixes
- **Security** — vulnerability fixes and hardening
- **Breaking Changes** — incompatible API, MCP, config, or migration changes

Update the compare links at the bottom of `CHANGELOG.md` once the previous tag exists.

### 2. Update version strings

Update default/static version references so they match the tag (without the leading `v`):

- `internal/config/config.go` (`Server.Version`)
- `internal/mcp/server.go` (`mcp.Implementation.Version`)
- `api/openapi/openapi.yaml` (`info.version`)
- `web/package.json` (`version`)

Commit the changelog and version update on `master` (e.g., `chore(release): prepare vX.Y.Z`) and push `master` so CI runs cleanly first.

### 3. Create an annotated Git tag

```sh
git tag -a vX.Y.Z -m "TORQ CRM vX.Y.Z"
```

Verify the tag points to the intended commit:

```sh
git show --no-patch vX.Y.Z
```

### 4. Push the tag

```sh
git push origin vX.Y.Z
```

Pushing a `v*` tag triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which validates SemVer format, runs backend and frontend verification, builds cross-platform archives (`linux/amd64`, `linux/arm64`, `darwin/arm64`, `windows/amd64`), generates `checksums.txt`, and publishes a GitHub Release.

### 5. Review and finalize GitHub Release notes

Check the generated release at `https://github.com/Siddu-lingampelli/agent-crm/releases`. Confirm notes clearly distinguish **Added**, **Changed**, **Fixed**, **Security**, and **Breaking Changes**, and edit the draft/release notes if extra upgrade or migration instructions are needed.

### 6. Verify release assets and CI

- Confirm the `CI` workflow on `master` and the `Release` workflow on tag `vX.Y.Z` both pass.
- Confirm all platform archives and `checksums.txt` are attached.
- Verify a checksum locally after downloading (`sha256sum -c checksums.txt` or `Get-FileHash`).
- Smoke-test one downloaded archive (confirm `/health` reports the expected `version`).
