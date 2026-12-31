# Monitoring stack

Optional `monitoring` compose profile (`docker compose --profile monitoring up`):

- Prometheus scrapes the CRM pod annotations (`prometheus.io/path: /metrics`, port 8080)
  in Kubernetes, or `crm:8080` directly via `prometheus.yml`'s `crm-compose` job. Locally, add
  a `static_configs` target of `host.docker.internal:8080` if scraping the host build.
- Grafana is provisioned with the Prometheus and Loki datasources in
  `grafana/datasources/` and the dashboard in `grafana/dashboards/crm/`.
- Loki + Promtail: TORQ CRM writes structured JSON logs to stdout/stderr; mount
  your container runtime log source when enabling Promtail log shipping.
- Alert rules live in `alerts.yml` and are mounted at `/etc/prometheus/rules/alerts.yml`
  in `docker-compose.yml`.

## TLS certs

The `nginx` service mounts `./certs:/etc/nginx/certs:ro`. Provide
`certs/fullchain.pem` and `certs/privkey.pem` (e.g. from certbot/Let's Encrypt)
before starting the proxy, or remove the nginx service.
