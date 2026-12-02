package repository

import (
	"context"
	"crm.local/internal/db"
	"path/filepath"
	"testing"
	"time"
)

// TestListEnabledConnectionsForWorkspace pins the scoping rule behind the manual
// mail sync. The background poller polls every connection by design, but a
// "sync now" is a user action and previously reached every tenant's mailboxes,
// which meant other tenants' stored credentials were used on their behalf.
func TestListEnabledConnectionsForWorkspace(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "mailscope.db"), MaxOpenConns: 2, MaxIdleConns: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	now := time.Now().UTC().Format(time.RFC3339)

	for _, ws := range []string{"one", "two"} {
		if _, err := database.SQL().ExecContext(ctx, "INSERT INTO workspaces(id,name,created_at) VALUES(?,?,?)", ws, ws, now); err != nil {
			t.Fatal(err)
		}
	}
	// One enabled connection per workspace, plus a disabled one that must never
	// be returned by either query.
	for _, c := range []struct{ id, ws, enabled string }{
		{"conn-one", "one", "1"},
		{"conn-two", "two", "1"},
		{"conn-off", "one", "0"},
	} {
		if _, err := database.SQL().ExecContext(ctx, `
            INSERT INTO mail_connections(id,workspace_id,name,email_address,imap_host,imap_port,use_tls,
                username,password_sealed,auth_mode,mailbox,enabled,poll_interval_seconds,created_by,created_at,updated_at)
            VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			c.id, c.ws, c.id, c.id+"@example.com", "imap.example.com", 993, 1,
			c.id+"@example.com", "sealed", "password", "INBOX", c.enabled, 60, "seed", now, now); err != nil {
			t.Fatalf("seed connection %s: %v", c.id, err)
		}
	}

	repo := NewMailRepository(database.SQL())

	one, err := repo.ListEnabledConnectionsForWorkspace(ctx, "one")
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 || one[0].ID != "conn-one" {
		t.Fatalf("workspace one connections = %d, want exactly conn-one", len(one))
	}

	two, err := repo.ListEnabledConnectionsForWorkspace(ctx, "two")
	if err != nil {
		t.Fatal(err)
	}
	if len(two) != 1 || two[0].ID != "conn-two" {
		t.Fatalf("workspace two connections = %d, want exactly conn-two", len(two))
	}

	// The background path is unchanged: it still sees every workspace.
	all, err := repo.ListEnabledConnections(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("ListEnabledConnections returned %d, want 2 (both workspaces, disabled excluded)", len(all))
	}
}

// TestGetConnectionInWorkspaceScopesCredentialReads covers the credential-bearing
// read path. GetConnection selects by bare id, so a caller that reached the
// repository without the service layer's workspace compare would read another
// tenant's sealed IMAP or OAuth credentials. Pushing the workspace into the query
// gives that path a second line of defence.
func TestGetConnectionInWorkspaceScopesCredentialReads(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "connscope.db"), MaxOpenConns: 2, MaxIdleConns: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	now := time.Now().UTC().Format(time.RFC3339)

	for _, ws := range []string{"one", "two"} {
		if _, err := database.SQL().ExecContext(ctx, "INSERT INTO workspaces(id,name,created_at) VALUES(?,?,?)", ws, ws, now); err != nil {
			t.Fatal(err)
		}
		if _, err := database.SQL().ExecContext(ctx, `
            INSERT INTO mail_connections(id,workspace_id,name,email_address,imap_host,imap_port,use_tls,
                username,password_sealed,auth_mode,mailbox,enabled,poll_interval_seconds,created_by,created_at,updated_at)
            VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			"conn-"+ws, ws, "conn-"+ws, "c@"+ws+".example.com", "imap.example.com", 993, 1,
			"c@"+ws+".example.com", "sealed-secret", "password", "INBOX", 1, 60, "seed", now, now); err != nil {
			t.Fatalf("seed connection %s: %v", ws, err)
		}
	}

	repo := NewMailRepository(database.SQL())

	// The owning workspace gets its own connection.
	got, err := repo.GetConnectionInWorkspace(ctx, "conn-one", "one")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != "conn-one" {
		t.Fatalf("owning workspace lookup = %v, want conn-one", got)
	}

	// Another workspace gets nothing, rather than another tenant's credential row.
	other, err := repo.GetConnectionInWorkspace(ctx, "conn-one", "two")
	if err != nil {
		t.Fatal(err)
	}
	if other != nil {
		t.Fatalf("cross-workspace lookup returned %s, want nil", other.ID)
	}

	// An empty workspace is rejected rather than silently matching.
	if _, err := repo.GetConnectionInWorkspace(ctx, "conn-one", ""); err == nil {
		t.Fatal("empty workspace was accepted")
	}
}
