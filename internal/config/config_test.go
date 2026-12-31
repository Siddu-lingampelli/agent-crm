package config

import (
	"strings"
	"testing"
	"time"
)

func TestEnvironmentOverridesAreApplied(t *testing.T) {
	t.Setenv("CRM_HTTP_READ_TIMEOUT", "7s")
	t.Setenv("CRM_DATABASE_MAX_OPEN_CONNS", "7")
	t.Setenv("CRM_JOBS_WORKERS", "3")
	t.Setenv("CRM_SECURITY_SESSION_MAX_AGE", "2h")
	t.Setenv("CRM_SECURITY_CORS_ORIGINS", "http://localhost:5173, http://localhost:5174")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTP.ReadTimeout != 7*time.Second || c.Database.MaxOpenConns != 7 || c.Jobs.Workers != 3 || c.Security.SessionMaxAge != 2*time.Hour || c.Security.CORSAllowedOrigins[1] != "http://localhost:5174" {
		t.Fatalf("ignored overrides: %+v", c)
	}
}
func TestInvalidSecurityOverridesFail(t *testing.T) {
	for _, name := range []string{"CRM_SECURITY_CSRF_ENABLED", "CRM_SECURITY_RATE_LIMIT_RPS", "CRM_SECURITY_SESSION_MAX_AGE", "CRM_HTTP_READ_TIMEOUT"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "invalid")
			if _, err := Load(); err == nil {
				t.Fatal("invalid override silently accepted")
			}
		})
	}
}
func TestIPv6Address(t *testing.T) {
	if got := (HTTP{Host: "::1", Port: 8080}).Addr(); got != "[::1]:8080" {
		t.Fatal(got)
	}
}

func TestProductionFailsClosedOnMissingOAuthSecret(t *testing.T) {
	t.Setenv("CRM_ENV", "production")
	t.Setenv("CRM_SECURITY_SESSION_COOKIE_SECURE", "1")
	t.Setenv("CRM_SECURITY_CSRF_ENABLED", "true")
	t.Setenv("CRM_SECURITY_HTTP_CLIENT_SKIP_VERIFY", "false")
	t.Setenv("CRM_OAUTH_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("production started without CRM_OAUTH_SECRET: it would silently derive a low-entropy JWT key from the database path")
	}
}

func TestProductionAcceptsExplicitOAuthSecret(t *testing.T) {
	t.Setenv("CRM_ENV", "production")
	t.Setenv("CRM_SECURITY_SESSION_COOKIE_SECURE", "1")
	t.Setenv("CRM_SECURITY_CSRF_ENABLED", "true")
	t.Setenv("CRM_SECURITY_HTTP_CLIENT_SKIP_VERIFY", "false")
	t.Setenv("CRM_OAUTH_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("CRM_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	t.Setenv("CRM_PUBLIC_URL", "https://crm.example.com")
	t.Setenv("CRM_SECURITY_ADMIN_EMAILS", "owner@example.com")
	// The CORS default is the Vite dev origin set and it pairs with credentialed
	// requests, so production must name the real frontend origin.
	t.Setenv("CRM_SECURITY_CORS_ORIGINS", "https://crm.example.com")
	if _, err := Load(); err != nil {
		t.Fatalf("production refused a complete config: %v", err)
	}
}

func TestProductionRejectsMissingAdminEmails(t *testing.T) {
	t.Setenv("CRM_ENV", "production")
	t.Setenv("CRM_SECURITY_SESSION_COOKIE_SECURE", "1")
	t.Setenv("CRM_SECURITY_CSRF_ENABLED", "true")
	t.Setenv("CRM_SECURITY_HTTP_CLIENT_SKIP_VERIFY", "false")
	t.Setenv("CRM_OAUTH_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("CRM_SECURITY_CORS_ORIGINS", "https://crm.example.com")
	t.Setenv("CRM_SECURITY_ADMIN_EMAILS", "")
	if _, err := Load(); err == nil {
		t.Fatal("production started without CRM_SECURITY_ADMIN_EMAILS")
	}
}

// TestProductionRejectsLocalhostCORSWithCredentials pins the new refusal: the
// default origin set is the dev server, so a deployment that never overrides it
// would silently trust the dev origin with credentials.
func TestProductionRejectsLocalhostCORSWithCredentials(t *testing.T) {
	t.Setenv("CRM_ENV", "production")
	t.Setenv("CRM_SECURITY_SESSION_COOKIE_SECURE", "1")
	t.Setenv("CRM_SECURITY_CSRF_ENABLED", "true")
	t.Setenv("CRM_SECURITY_HTTP_CLIENT_SKIP_VERIFY", "false")
	t.Setenv("CRM_OAUTH_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("CRM_SECURITY_CORS_ORIGINS", "http://localhost:5173,https://crm.example.com")
	_, err := Load()
	if err == nil {
		t.Fatal("production started with a credentialed localhost CORS origin")
	}
	if !strings.Contains(err.Error(), "localhost") {
		t.Fatalf("error = %v, want it to name the offending origin", err)
	}
}

func TestNonLocalStagingEnforcesStrictSecurityGates(t *testing.T) {
	t.Setenv("CRM_ENV", "staging")
	t.Setenv("CRM_OAUTH_SECRET", "short-secret")
	t.Setenv("CRM_SECURITY_ADMIN_EMAILS", "ops@example.com")
	t.Setenv("CRM_SECURITY_CORS_ORIGINS", "https://staging.example.com")
	if _, err := Load(); err == nil {
		t.Fatal("staging accepted short CRM_OAUTH_SECRET")
	}

	t.Setenv("CRM_OAUTH_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("CRM_SECURITY_CORS_ORIGINS", "https://localhost:5173")
	if _, err := Load(); err == nil {
		t.Fatal("staging accepted credentialed https://localhost CORS origin")
	}

	t.Setenv("CRM_SECURITY_CORS_ORIGINS", "https://[::1]:5173")
	if _, err := Load(); err == nil {
		t.Fatal("staging accepted credentialed IPv6 loopback CORS origin")
	}

	t.Setenv("CRM_SECURITY_CORS_ORIGINS", "https://staging.example.com")
	t.Setenv("CRM_MAIL_INSECURE_SKIP_VERIFY", "true")
	if _, err := Load(); err == nil {
		t.Fatal("staging accepted CRM_MAIL_INSECURE_SKIP_VERIFY=true")
	}

	t.Setenv("CRM_MAIL_INSECURE_SKIP_VERIFY", "false")
	t.Setenv("CRM_HTTP_READ_TIMEOUT", "")
	t.Setenv("CRM_ENCRYPTION_KEY", "short")
	t.Setenv("CRM_PUBLIC_URL", "https://staging.example.com")
	if _, err := Load(); err == nil {
		t.Fatal("staging accepted invalid CRM_ENCRYPTION_KEY")
	}

	t.Setenv("CRM_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	t.Setenv("CRM_OAUTH_ISSUER", "")
	t.Setenv("CRM_PUBLIC_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("staging accepted missing CRM_OAUTH_ISSUER and CRM_PUBLIC_URL")
	}

	t.Setenv("CRM_PUBLIC_URL", "https://staging.example.com")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("staging rejected valid config with empty optional duration: %v", err)
	}
	if cfg.Security.AllowRegistration {
		t.Fatal("non-local staging should default AllowRegistration to false")
	}
	if !cfg.Security.SessionCookieSecure {
		t.Fatal("non-local staging should default SessionCookieSecure to true")
	}
}

func TestUpdaterConfigValidation(t *testing.T) {
	t.Setenv("CRM_UPDATER_URL", "http://127.0.0.1:9099")
	t.Setenv("CRM_UPDATER_TOKEN", "too-short")
	if _, err := Load(); err == nil {
		t.Fatal("expected short CRM_UPDATER_TOKEN to fail")
	}

	t.Setenv("CRM_UPDATER_URL", "http://user:pass@127.0.0.1:9099")
	t.Setenv("CRM_UPDATER_TOKEN", "0123456789abcdef0123456789abcdef")
	if _, err := Load(); err == nil {
		t.Fatal("expected updater URL with credentials to fail")
	}

	t.Setenv("CRM_UPDATER_URL", "http://host.docker.internal:9099/")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid updater config, got %v", err)
	}
	if cfg.Deployment.UpdaterURL != "http://host.docker.internal:9099" {
		t.Fatalf("expected trailing slash trimmed, got %q", cfg.Deployment.UpdaterURL)
	}
	if cfg.Deployment.GitHubRepo != "Siddu-lingampelli/agent-crm" {
		t.Fatalf("expected default github repo, got %q", cfg.Deployment.GitHubRepo)
	}
}
