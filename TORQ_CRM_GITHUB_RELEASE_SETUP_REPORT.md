# TORQ CRM — GitHub Release & Versioning Setup Report

Date: 2026-12-28  
Repository: `https://github.com/Siddu-lingampelli/agent-crm` (default branch: `master`, public)

No commits, pushes, Git tags, or GitHub Releases were created. All pre-existing uncommitted work (`web/src/*` edits and deleted `TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md`) was preserved untouched. Zero backend, database, API, OpenAPI, Dockerfile, Makefile, or `scripts/release.sh` files were modified.

---

## 1. Initial Repository State Observed

- **Branch & History:** Single branch `master` (`69` commits total, oldest `4c67b3a`, latest `a66988f`).
- **Git Tags & Releases:** `0` local tags, `0` remote tags, `0` GitHub Releases.
- **GitHub API Metadata:** `private: false`, `default_branch: master`, `stargazers_count: 0`, `forks_count: 0`, `open_issues_count: 0`, `license.spdx_id: NOASSERTION`.
- **`.github/` Directory:** Missing, and explicitly ignored by line 45 of `.gitignore` (`.github/`), originally untracked in commit `3efd7a9`.
- **Version Drift Found (left unmodified per safety scope):**
  - `internal/config/config.go` (`Server.Version`): `0.1.0`
  - `internal/mcp/server.go` (`mcp.Implementation.Version`): `0.1.0`
  - `api/openapi/openapi.yaml` (`info.version`): `0.1.0`
  - `web/package.json` (`version`): `0.0.0`
  - Previous `CHANGELOG.md`: listed `## [1.0.0] - 2026-11-08` despite no Git tag or GitHub Release existing
- **`LICENSE` Check:** Contains Apache 2.0 text, except Section 8 (`LICENSE:148`) reads `"deliberate faithless acts"` instead of the standard Apache 2.0 wording `"deliberate and grossly negligent acts"`. That wording mismatch is likely why GitHub reports `license.spdx_id: NOASSERTION`. `LICENSE` was left unchanged pending maintainer review.

---

## 2. Files Created and Modified

### Created

| File | Purpose |
| --- | --- |
| `.github/workflows/ci.yml` | Pull request / `master` CI for Go backend (`vet`, `test -race`, `build`) and React/Vite frontend (`typecheck`, `lint`, `build`). |
| `.github/workflows/release.yml` | Tag-triggered (`v*`) SemVer validation, full verification, cross-platform builds, SHA-256 checksums, changelog extraction, and GitHub Release publishing. |
| `.github/release.yml` | Native GitHub auto-generated release-notes categories (`Breaking Changes`, `Added`, `Changed`, `Fixed`, `Security`, `Documentation`, `Other Changes`). |
| `CONTRIBUTING.md` | Dev setup, `master` branching, Conventional Commits, PR checklist, SemVer policy, and 6-step release process. |
| `SECURITY.md` | Vulnerability reporting via GitHub Private Vulnerability Reporting, supported versions table, safe testing guidelines. |
| `TORQ_CRM_GITHUB_RELEASE_SETUP_REPORT.md` | This report. |

### Modified

| File | Diff | Summary |
| --- | --- | --- |
| `.gitignore` | `-1` line | Removed `.github/` so GitHub Actions workflows and release config can be tracked by Git. |
| `CHANGELOG.md` | `+55 / -29` (approx.; `git diff --stat`: `84` lines changed) | Adopted Keep a Changelog 1.1.0, recorded real post-`2026-11-08` commits under `[Unreleased]`, relabeled the untagged `2026-11-08` milestone honestly as `Pre-release Baseline (2026-11-08 — untagged)`, and linked `[Unreleased]` to `commits/master`. |
| `README.md` | `+25 / -1` (`git diff --stat`: `26` lines changed) | Added GitHub Release, CI, Stars, and Last Commit badges (linked License badge to `LICENSE`), added `Versioning & Releases` and `Contributing & Security` sections, updated TOC. Changed Stars badge link from `/stargazers` (HTTP 404) to repo root. |

---

## 3. Versioning Strategy Established

- **Scheme:** Semantic Versioning (`MAJOR.MINOR.PATCH`) using annotated Git tags `vMAJOR.MINOR.PATCH` (plus optional prerelease/build metadata such as `v0.1.0-rc.1`).
- **Recommended Initial Release Version:** **`v0.1.0`**
  - Matches existing default version `0.1.0` in `internal/config/config.go`, `internal/mcp/server.go`, and `api/openapi/openapi.yaml`.
  - Avoids inventing a published `v1.0.0` release history where no tag exists.
  - Fits SemVer `0.x.y` semantics while API, MCP schemas, and frontend stabilize toward `1.0.0`.
- **Single Source of Truth:** Git tag (`vMAJOR.MINOR.PATCH`) drives build metadata via `-ldflags` (`main.version`, `main.buildID`, `main.gitSHA`), already wired in `cmd/crm/main.go`, `Dockerfile`, `docker-compose.yml`, `scripts/release.sh`, and now `.github/workflows/release.yml`.
- **Static Fallbacks:** Reconciled during step 2 of the release checklist in `CONTRIBUTING.md`.

---

## 4. Badge Configuration (`README.md`)

| Badge | URL | Verified Result (2026-12-28) |
| --- | --- | --- |
| Release | `https://img.shields.io/github/v/release/Siddu-lingampelli/agent-crm?include_prereleases&label=release` | HTTP `200` SVG (`release: no releases found`) |
| CI | `https://github.com/Siddu-lingampelli/agent-crm/actions/workflows/ci.yml/badge.svg?branch=master` | HTTP `404` (**expected** until `.github/workflows/ci.yml` is pushed to `master`) |
| Stars | `https://img.shields.io/github/stars/Siddu-lingampelli/agent-crm?style=flat` | HTTP `200` SVG (links to repo root; `/stargazers` returned `404`) |
| Last Commit | `https://img.shields.io/github/last-commit/Siddu-lingampelli/agent-crm/master` | HTTP `200` SVG (`last commit: today`) |
| License | `https://img.shields.io/badge/License-Apache%202.0-blue.svg` → `LICENSE` | HTTP `200` SVG (kept static because GitHub API returns `NOASSERTION` due to `LICENSE:148`) |
| Stack badges (6) | Go `1.27+`, React `19`, TypeScript `7.0`, SQLite `WAL + FTS5`, Docker `Ready`, MCP `Streamable HTTP` | All HTTP `200` SVG |

Link target checks:
- `https://github.com/Siddu-lingampelli/agent-crm/releases` → HTTP `200`
- `https://github.com/Siddu-lingampelli/agent-crm/commits/master` → HTTP `200`
- `https://github.com/Siddu-lingampelli/agent-crm/security/advisories/new` → HTTP `200`
- `https://github.com/Siddu-lingampelli/agent-crm/stargazers` → HTTP `404` (replaced with repo root URL)

---

## 5. GitHub Actions Workflows

### `.github/workflows/ci.yml`

- **Triggers:** `push` (`master`), `pull_request` (`master`), `workflow_dispatch`.
- **Permissions:** `contents: read`.
- **Concurrency:** cancels superseded runs per workflow/ref.
- **Jobs:**
  - `backend` (`ubuntu-latest`, `timeout-minutes: 15`): `actions/checkout@v4`, `actions/setup-go@v5` (`go-version-file: go.mod`, cache enabled), `go vet ./...`, `go test -race -count=1 ./...`, `go build -o bin/crm ./cmd/crm`.
  - `frontend` (`ubuntu-latest`, `timeout-minutes: 10`, `working-directory: web`): `actions/checkout@v4`, `actions/setup-node@v4` (Node `24`, npm cache keyed on `web/package-lock.json`), `npm ci`, `npm run typecheck`, `npm run lint`, `npm run build`.

### `.github/workflows/release.yml`

- **Trigger:** `push: tags: ["v*"]`.
- **Permissions:** `contents: write`.
- **Security:** Tag string is passed via `env:` (never interpolated directly inside `run:` shell commands); prerelease tags containing `-` automatically receive `--prerelease`; existing releases abort rather than silently overwriting.
- **Steps:**
  1. Strict SemVer regex validation on `github.ref_name`.
  2. Refuse if release already exists (`gh release view`).
  3. Set up Go (`go-version-file: go.mod`) and Node `24`.
  4. Run `go vet ./...` and `go test -race -count=1 ./...`.
  5. Run `npm ci`, `npm run typecheck`, `npm run lint`, `npm run build`.
  6. Cross-compile with `CGO_ENABLED=0` and `-trimpath -ldflags "-s -w -X 'main.version=...' -X 'main.buildID=...' -X 'main.gitSHA=...'"` and bundle `web/dist/`, `.env.example`, `LICENSE`, `README.md`, `CHANGELOG.md`:
     - `torq-crm-<ver>-linux-amd64.tar.gz`
     - `torq-crm-<ver>-linux-arm64.tar.gz`
     - `torq-crm-<ver>-darwin-arm64.tar.gz`
     - `torq-crm-<ver>-windows-amd64.zip`
  7. Generate `checksums.txt` (`sha256sum`).
  8. Extract matching `## [X.Y.Z]` section from `CHANGELOG.md` (excluding footer compare links); fall back to `--generate-notes` (configured by `.github/release.yml`) if absent.
  9. Publish with built-in `gh release create` (zero third-party release action dependencies).

### Note on Existing `scripts/release.sh`

`scripts/release.sh` was left intact for local release-candidate runs. Note it requires optional external tools (`govulncheck`, `gosec`, `staticcheck`, `docker buildx`, `syft`, `cosign`, `hey`) that are not configured in the lightweight GitHub Actions CI/release workflows.

---

## 6. Verification Results

| Check | Result | Notes |
| --- | --- | --- |
| PyYAML parse & schema check (`.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.github/release.yml`) | **PASS** | Valid mappings, expected triggers/jobs/categories, no raw `github.ref_name` in `run:`. |
| SemVer regex self-check | **PASS** | `10/10` valid/invalid tag test cases passed. |
| Changelog section extractor regex self-check | **PASS** | Footer `[tag]: url` reference links excluded cleanly. |
| Relative Markdown links & anchors (`README.md`, `CHANGELOG.md`, `CONTRIBUTING.md`, `SECURITY.md`) | **PASS** | Zero broken local file or heading anchor links. |
| `git check-ignore -v .github/workflows/ci.yml .github/workflows/release.yml .github/release.yml` | **PASS** | Exit `1` — none are ignored after updating `.gitignore`. |
| Backend files untouched check | **PASS** | Zero changes under `cmd/`, `internal/`, `db/`, `api/`, `k8s/`, `nginx/`, `monitoring/`, `scripts/`, `Dockerfile`, `docker-compose.yml`, `go.mod`, `go.sum`, `Makefile`. |
| External badge SVGs | **10/11 HTTP 200, 1 HTTP 404** | Only `ci.yml/badge.svg` returned `404` (expected until pushed to `master`). |
| Go tests / build locally | **NOT VERIFIED** | `go` is not on the default Windows PowerShell `PATH`; CI runs them on `ubuntu-latest`. |
| GitHub Actions live execution | **NOT VERIFIED** | Nothing committed, pushed, or tagged. |
| `web/` typecheck/lint/build | **Not re-run** | Zero `web/` files were modified in this task. |

---

## 7. Remaining Manual GitHub & Repo Configuration

1. **Review `.gitignore` change:** Confirm tracking `.github/` is desired (it was ignored in `3efd7a9`).
2. **Fix `LICENSE:148` (optional, legal confirmation):** Replace `"deliberate faithless acts"` with standard Apache 2.0 `"deliberate and grossly negligent acts"` if you want GitHub to detect `Apache-2.0` instead of `NOASSERTION` and enable a dynamic license badge.
3. **Enable Private Vulnerability Reporting:** In GitHub → **Settings → Code security**, confirm Private Vulnerability Reporting is enabled (matches the URL in `SECURITY.md`).
4. **Configure Branch Protection on `master`:** Require pull requests and the `Backend (Go)` and `Frontend (Web)` CI status checks before merging.
5. **Reconcile `docs/developer-guide.md` (optional follow-up):** Currently references `main` instead of `master`, uses `v1.2.0` examples, and mentions `sqlc`/`oapi-codegen`/`mockery`.
6. **Check `web/src/*` uncommitted work:** Decide whether to commit the existing UI consistency edits before or separately from this release-setup commit.
7. **Note on `git status`:** `TORQ_CRM_COMPLETE_TECHNICAL_AUDIT.md` remains deleted in the working tree as found; decide whether to restore or commit its deletion.

---

## 8. Exact Commands to Create and Publish the First Release (`v0.1.0`)

*(Not executed. Run only after reviewing changes, committing `web/` work as desired, and pushing this setup to `master`.)*

```sh
# 1. Commit and push the release/CI setup files (review git status first)
git add .gitignore .github CHANGELOG.md README.md CONTRIBUTING.md SECURITY.md TORQ_CRM_GITHUB_RELEASE_SETUP_REPORT.md
git commit -m "chore(release): add SemVer policy, community docs, and GitHub Actions workflows"
git push origin master

# 2. Wait for the CI workflow on master to pass, then prepare v0.1.0:
#    - Move items from [Unreleased] to [0.1.0] - YYYY-MM-DD in CHANGELOG.md
#    - Add footer compare links in CHANGELOG.md:
#      [Unreleased]: https://github.com/Siddu-lingampelli/agent-crm/compare/v0.1.0...HEAD
#      [0.1.0]: https://github.com/Siddu-lingampelli/agent-crm/releases/tag/v0.1.0
#    - Set web/package.json "version" to "0.1.0"
#    - Confirm internal/config/config.go, internal/mcp/server.go, api/openapi/openapi.yaml are "0.1.0"

git add CHANGELOG.md web/package.json
git commit -m "chore(release): prepare v0.1.0"
git push origin master

# 3. Create annotated tag
git tag -a v0.1.0 -m "TORQ CRM v0.1.0"
git show --no-patch v0.1.0

# 4. Push tag to trigger .github/workflows/release.yml
git push origin v0.1.0

# 5. Monitor release workflow & inspect published release
gh run watch
gh release view v0.1.0
```
