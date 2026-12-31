# One-Click Update Setup (VPS + Caddy + Docker Compose)

TORQ CRM includes a **Deployment** admin screen (`/deployment`) that lets named operators (`CRM_SECURITY_ADMIN_EMAILS`) check for updates, trigger safe single-service rollouts, stream sanitized live logs, and monitor automatic rollback.

## Architecture

Because the `crm` container runs non-root with `read_only: true`, `cap_drop: ALL`, and **no Docker socket**, it cannot safely rebuild or restart itself. Instead:

```text
Browser (/deployment)
  ──(Session + CSRF + Admin Allowlist)──► crm container (/api/v1/admin/deployment/*)
  ──(Bearer CRM_UPDATER_TOKEN, host-bridge only)──► torq-updater (VPS host systemd service)
  ──► git fetch / git merge --ff-only / docker compose build crm / docker compose up -d --no-deps crm
  ──► verify http://127.0.0.1:8080/ready + volume mounts + read-only Caddy check
```

Because `torq-updater` runs **outside** Docker, it stays alive while the `crm` container restarts. The browser automatically reconnects and resumes streaming the remaining logs and final status.

## Safety Guarantees

- **No destructive commands:** never runs `docker compose down -v`, `docker volume rm`, `git reset --hard`, or `git clean`.
- **Clean tree check:** aborts before pulling if tracked files were edited on the VPS (untracked files like `.env` and Caddy configs are ignored).
- **Build before restart:** runs `docker compose build crm` before restarting. If the build fails, the running container is untouched and the checkout reverts via `git reset --keep`.
- **Single-service update:** runs `docker compose up -d --no-deps crm` so Caddy, networks, `.env`, and named volumes (`crm-data`) stay intact.
- **Automatic rollback:** pins the previous running image as `<UPDATER_IMAGE_NAME>:rollback` before `git merge` and `docker compose build`. If `/ready` fails or volume mounts change unexpectedly, the updater re-tags and restarts the previous image and restores the checkout with `git reset --keep`.
- **Secret redaction:** redacts `UPDATER_TOKEN` and secret environment values from captured command output before persisting or streaming logs.
- **Database migrations caveat:** Goose runs forward-only SQLite migrations on startup. Download a `.db` backup from **Settings → Backup & restore** before applying updates that include new migrations.

## VPS Setup

### 1. Build and install `torq-updater`

On a build machine (or the VPS with Go `1.27.5`):

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o torq-updater ./cmd/updater
sudo install -m 0755 torq-updater /usr/local/bin/torq-updater
```

### 2. Configure the host updater

```sh
sudo mkdir -p /etc/torq-updater /var/lib/torq-updater
sudo cp deploy/updater.env.example /etc/torq-updater/updater.env
sudo chmod 0600 /etc/torq-updater/updater.env
# Generate a shared secret (32+ chars):
openssl rand -hex 32
```

Edit `/etc/torq-updater/updater.env`:
- Set `UPDATER_TOKEN` to the generated secret.
- Set `UPDATER_REPO_DIR` to the exact repo path on your VPS (for example `/opt/torq-crm`).
- Set `UPDATER_LISTEN_ADDR` to the IP that `host.docker.internal` resolves to inside the `crm` container (usually `172.17.0.1:9099` on `docker0`; verify after step 4 with `docker compose exec crm getent hosts host.docker.internal`). **Never bind to `0.0.0.0` or expose port 9099 in your firewall/Caddyfile.**
- Set `UPDATER_COMPOSE_FILES` to match the compose file(s) you use for `crm` (if you run a Caddy override file, list `docker-compose.yml,docker-compose.override.yml`).
- Set `UPDATER_CADDY_SERVICE=caddy` (and optionally `UPDATER_CADDY_HEALTH_URL`) for read-only verification after restart.

### 3. Install and start the systemd unit

```sh
sudo cp deploy/torq-updater.service /etc/systemd/system/torq-updater.service
# Update ReadWritePaths if UPDATER_REPO_DIR differs from /opt/torq-crm.
sudo systemctl daemon-reload
sudo systemctl enable --now torq-updater
sudo systemctl status torq-updater
```

Confirm local health:

```sh
curl -sf http://172.17.0.1:9099/health
```

### 4. Wire TORQ CRM `.env`

Add these two variables to your existing CRM `.env` file (without replacing any existing values):

```env
CRM_UPDATER_URL=http://host.docker.internal:9099
CRM_UPDATER_TOKEN=<same secret as UPDATER_TOKEN>
```

Ensure `docker-compose.yml` includes `extra_hosts: ["host.docker.internal:host-gateway"]` (already added to the `crm` service), then recreate only `crm` once:

```sh
docker compose up -d --no-deps crm
```

> **Note:** The optional bundled `nginx` container uses the `nginx` Compose profile (`docker compose --profile nginx up -d`) so default `docker compose up -d` does not collide with host Caddy on ports `80`/`443`. If `UPDATER_REPO_DIR` is owned by a non-root user, configure Git `safe.directory` for `/var/lib/torq-updater`: `sudo env HOME=/var/lib/torq-updater git config --global --add safe.directory /opt/torq-crm`.

### 5. Host Caddy reverse proxy note

Keep your existing Caddyfile unchanged. If you proxy directly to `crm` on `127.0.0.1:8080`, a typical block looks like:

```caddyfile
crm.example.com {
    reverse_proxy 127.0.0.1:8080
    # Never proxy /metrics publicly
    respond /metrics 403
}
```

Caddy is **never** modified or restarted by `torq-updater`.

## Firewall Checklist

- Allow inbound `80`/`443` only for Caddy.
- Block port `9099` externally. When UFW is enabled, allow `9099/tcp` only from the `crm-network` bridge subnet (inspect with `docker network inspect <project>_crm-network --format '{{range .IPAM.Config}}{{.Subnet}}{{end}}'`, then `ufw allow from <subnet> to <UPDATER_LISTEN_IP> port 9099 proto tcp`). Do not rely only on `in on docker0`, because Compose attaches `crm` to its own `br-*` bridge interface.
- Keep `CRM_SECURITY_ADMIN_EMAILS` restricted to trusted operator emails.

## Automatic Checks, What's New & Release Announcements

- **30-minute auto-check:** Both `torq-updater` (`UPDATER_CHECK_INTERVAL`, default `30m`, `0` disables) and the CRM server's GitHub Releases feed (`CRM_GITHUB_REPO`, default `Siddu-lingampelli/agent-crm`, optional `CRM_GITHUB_TOKEN`) poll every 30 minutes using ETag caching.
- **Sidebar badge:** Admins see a `New` pill on **Deployment** and an orange dot on **Administration** whenever newer Git commits or a newer SemVer GitHub Release are available.
- **What's New & announcements:** Logged-in users can open **What's New** from the account menu or `/deployment`. Published GitHub Releases trigger a dismissible announcement banner (per release tag in `localStorage`). When no GitHub Release exists yet, **What's New** displays bundled `CHANGELOG.md` entries honestly without inventing release tags.
- **GitHub Releases integration:** Pushing a `v*` tag triggers `.github/workflows/release.yml`, which extracts the matching `CHANGELOG.md` section, appends auto-generated GitHub PR/commit notes from `.github/release.yml`, builds cross-platform archives + checksums, and publishes the release.
