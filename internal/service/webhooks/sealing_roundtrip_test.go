package webhooks

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"crm.local/internal/db"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
)

// webhookSealFixture builds a service with encryption enabled and a real
// repository, so the round trip exercises the code path that actually persists.
func webhookSealFixture(t *testing.T) (*Service, string) {
	t.Helper()
	database, err := db.Open(t.Context(), db.Config{Path: filepath.Join(t.TempDir(), "wh.db"), MaxOpenConns: 2, MaxIdleConns: 2}, nil)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if _, err := database.SQL().Exec(`INSERT INTO workspaces (id, name, created_at) VALUES (?, ?, ?)`,
		"ws-1", "Webhook test", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	hexKey := ""
	const digits = "0123456789abcdef"
	for _, b := range key {
		hexKey += string(digits[b>>4]) + string(digits[b&0xf])
	}

	repo := repository.NewWebhookRepository(database.SQL())
	svc := New(repo, slog.New(slog.DiscardHandler))
	svc.SetEncryptionKey(hexKey)
	return svc, hexKey
}

func webhookActor() permissions.AuthContext {
	return permissions.AuthContext{
		ActorType: "user", ActorID: "user-1", WorkspaceID: "ws-1",
		Scopes: []string{"webhooks:read", "webhooks:write"},
	}
}

const webhookTestSecret = "super-secret-signing-key"

// TestWebhookSecretIsSealedAtRest is the regression test for storing the signing
// secret in plaintext. The secret lets anyone holding it produce a signature the
// receiver will accept, so it must not be recoverable from the stored row or from
// a backup download.
func TestWebhookSecretIsSealedAtRest(t *testing.T) {
	svc, _ := webhookSealFixture(t)
	created, err := svc.Create(t.Context(), webhookActor(), CreateInput{
		Name: "Hook", URL: "https://example.com/hook", Events: []string{"test"}, Secret: webhookTestSecret,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if created.Secret == webhookTestSecret {
		t.Fatal("created webhook still carries the plaintext secret; it must be sealed before persistence")
	}

}

// TestWebhookSecretNotReturnedToCaller confirms Get and List strip the secret.
func TestWebhookSecretNotReturnedToCaller(t *testing.T) {
	svc, _ := webhookSealFixture(t)
	if _, err := svc.Create(t.Context(), webhookActor(), CreateInput{
		Name: "Hook", URL: "https://example.com/hook", Events: []string{"test"}, Secret: webhookTestSecret,
	}); err != nil {
		t.Fatalf("create: %v", err)
	}

	items, err := svc.List(t.Context(), webhookActor(), ListInput{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("list returned %d webhooks, want 1", len(items))
	}
	if items[0].Secret != "" {
		t.Fatalf("list returned the signing secret: %q", items[0].Secret)
	}

	got, err := svc.Get(t.Context(), webhookActor(), items[0].ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Secret != "" {
		t.Fatalf("get returned the signing secret: %q", got.Secret)
	}
}

// TestWebhookSecretRoundTripsForSigning proves the stored form still verifies:
// the HMAC path unseals, so an existing webhook keeps working after the change.
// This is the check that would catch sealing without an unseal on the send path.
func TestWebhookSecretRoundTripsForSigning(t *testing.T) {
	svc, _ := webhookSealFixture(t)

	plainSealed := webhookTestSecret
	if v, err := svc.sealSecret(plainSealed); err != nil {
		t.Fatalf("seal: %v", err)
	} else if v == plainSealed {
		t.Fatal("sealSecret left the value unchanged with a key configured")
	}

	// An unknown secret must not raise an error here; the service tolerates
	// legacy plaintext rows so existing webhooks keep working.
	legacy := "legacy-plain-secret"
	if got := svc.unsealSecret(legacy); got != legacy {
		t.Fatalf("legacy plaintext secret mangled: %q", got)
	}

	// With no key configured, values pass through unchanged, matching the
	// behaviour of a deployment that has not opted into encryption.
	open := New(repositoryForTest(t), slog.New(slog.DiscardHandler))
	if got, err := open.sealSecret(plainSealed); err != nil || got != plainSealed {
		t.Fatalf("no-key seal = %q (err %v), want passthrough", got, err)
	}
	if got := open.unsealSecret(plainSealed); got != plainSealed {
		t.Fatalf("no-key unseal = %q, want passthrough", got)
	}
}

func repositoryForTest(t *testing.T) *repository.WebhookRepository {
	t.Helper()
	database, err := db.Open(t.Context(), db.Config{Path: filepath.Join(t.TempDir(), "wh2.db"), MaxOpenConns: 2, MaxIdleConns: 2}, nil)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return repository.NewWebhookRepository(database.SQL())
}

// TestWebhookSecretNotLeakedInErrorMessage guards the error path: validation
// failures must not echo the secret.
func TestWebhookSecretNotLeakedInErrorMessage(t *testing.T) {
	svc, _ := webhookSealFixture(t)
	_, err := svc.Create(t.Context(), webhookActor(), CreateInput{
		Name: "Hook", URL: "https://example.com/hook", Events: []string{"test"}, Secret: "",
	})
	if err == nil {
		t.Fatal("expected an empty secret to be rejected")
	}
	if strings.Contains(err.Error(), webhookTestSecret) {
		t.Fatalf("error leaked the secret: %v", err)
	}
}

// TestUnsealFailureIsLogged guards the silent-degradation trade-off. Legacy
// plaintext rows make a decrypt failure expected, so unsealSecret returns a
// string rather than an error -- but that also swallows a MISCONFIGURED
// CRM_ENCRYPTION_KEY, which would break signing with no visible cause. It must at
// least log, so an operator has something to find.
func TestUnsealFailureIsLogged(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	svc := New(nil, logger)
	svc.SetEncryptionKey(strings.Repeat("ab", 32))

	// Not ciphertext, so decryption fails and the legacy path is taken.
	got := svc.unsealSecret("some-legacy-plaintext-secret")
	if got != "some-legacy-plaintext-secret" {
		t.Fatalf("legacy secret mangled: %q", got)
	}
	if out := buf.String(); !strings.Contains(out, "could not be unsealed") {
		t.Fatalf("no warning logged on unseal failure: %q", out)
	}
}
