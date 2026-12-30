# Kubernetes manifests

Set real image tags in `k8s/kustomization.yaml` (or via `kustomize edit set image`)
and populate `crm-secrets` using your secret manager (External Secrets, Sealed
Secrets, or an untracked overlay) before applying:

```sh
cd k8s && kustomize edit set image crm=ghcr.io/yourorg/agent-crm:v0.1.0
kubectl kustomize . | kubectl apply -f -
```

Required secrets in `crm-secrets`:
- `CRM_OWNER_EMAIL` and `CRM_OWNER_PASSWORD` (for initial owner bootstrap)
- `CRM_SECURITY_ADMIN_EMAILS` (comma-separated operator allowlist)
- `CRM_OAUTH_SECRET` (at least 32 characters, e.g. `openssl rand -hex 32`)
- `CRM_ENCRYPTION_KEY` (64 hex chars / 32 bytes, `openssl rand -hex 32`)

Update the Ingress host `crm.yourdomain.com` and TLS secret to match your cluster.
Note: `nginx.ingress.kubernetes.io/configuration-snippet` requires snippet
annotations enabled on ingress-nginx; otherwise restrict `/metrics` at the
network layer instead.

The pod is annotated for Prometheus scraping (`prometheus.io/path: /metrics`,
port 8080); the Go server exposes `/metrics` directly.
