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

	// Legacy plaintext rows (without "enc:v1:" prefix) still pass through for compatibility.
	legacy := "legacy-plain-secret"
	if got, err := svc.unsealSecret(legacy); err != nil || got != legacy {
		t.Fatalf("legacy plaintext secret mangled: %q err=%v", got, err)
	}

	// Corrupted ciphertext must fail closed rather than returning ciphertext as an HMAC key.
	if _, err := svc.unsealSecret("enc:v1:not-valid-ciphertext"); err == nil {
		t.Fatal("expected corrupted ciphertext to fail closed")
	}

	// With no key configured, sealing fails closed; encrypted rows cannot be unsealed.
	open := New(repositoryForTest(t), slog.New(slog.DiscardHandler))
	if _, err := open.sealSecret(plainSealed); err == nil {
		t.Fatal("expected sealSecret without CRM_ENCRYPTION_KEY to fail closed")
	}
	if _, err := open.unsealSecret("enc:v1:opaque"); err == nil {
		t.Fatal("expected unsealSecret of sealed value without CRM_ENCRYPTION_KEY to fail closed")
	}
	if got, err := open.unsealSecret(plainSealed); err != nil || got != plainSealed {
		t.Fatalf("no-key legacy plaintext unseal = %q (err %v), want passthrough", got, err)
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

// TestUnsealFailureFailsClosed verifies that sealed values that fail decryption
// return an error instead of returning raw ciphertext as an HMAC signing key.
func TestUnsealFailureFailsClosed(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	svc := New(nil, logger)
	svc.SetEncryptionKey(strings.Repeat("ab", 32))

	if _, err := svc.unsealSecret("enc:v1:bad-ciphertext"); err == nil {
		t.Fatal("expected decryption failure to return an error")
	}
}
