# Security Policy

## Supported Versions

TORQ CRM has not yet published a tagged GitHub Release. Security fixes are applied to the `master` branch and will apply to the latest released minor series once `v0.1.0` is published.

| Version | Supported |
| --- | --- |
| `master` (pre-release) | Yes |
| `v0.1.x` (planned) | Yes, once released |

## Reporting a Vulnerability

**Do not open a public GitHub issue for security vulnerabilities.**

Please report suspected vulnerabilities privately using GitHub Private Vulnerability Reporting:

- https://github.com/Siddu-lingampelli/agent-crm/security/advisories/new

*(Maintainer note: verify Private Vulnerability Reporting is enabled under GitHub repository **Settings → Code security**.)*

If private reporting is unavailable, open a minimal issue asking for a private contact channel **without** including exploit details, proofs of concept, or sensitive data.

### What to include

- Affected commit SHA, branch, or release tag.
- Affected component (for example: REST API, auth/session/CSRF, OAuth 2.1, MCP server, IMAP/SMTP sync, webhooks, backup import, or frontend).
- Clear reproduction steps or a minimal proof of concept.
- Expected impact and any suggested mitigation.

### What to expect

TORQ CRM is maintained as an open-source project without a formal 24/7 SLA. Maintainers aim to:

1. Acknowledge valid reports on a best-effort basis within a few business days.
2. Reproduce and assess severity.
3. Develop and verify a fix before public disclosure.
4. Coordinate disclosure timing and credit reporters who wish to be acknowledged.

## Security Boundaries & Safe Testing

- Only test against your own local or self-hosted instance. Do not probe third-party deployments.
- Never include real passwords, API keys, OAuth secrets, `CRM_ENCRYPTION_KEY`, session cookies, or customer data in reports.
- In production (`CRM_ENV=production`), TORQ CRM refuses to boot unless `CRM_OAUTH_SECRET` (32+ chars), `CRM_ENCRYPTION_KEY`, `CRM_SECURITY_ADMIN_EMAILS`, `CRM_SECURITY_SESSION_COOKIE_SECURE=true`, `CRM_SECURITY_CSRF_ENABLED=true`, and valid non-localhost HTTPS `CRM_SECURITY_CORS_ORIGINS` are configured. See [README.md](README.md#configuration) and [`.env.example`](.env.example).

## Historical Reviews

- [Security Review (2026-11-10)](docs/security-review-2026-11-10.md)
