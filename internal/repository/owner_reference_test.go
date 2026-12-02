package repository

import (
	"context"
	"crm.local/internal/db"
	"crm.local/internal/model"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// TestCompanyOwnerIDMustBeInWorkspace covers the caller-supplied owner reference.
// owner_id is accepted straight from a REST body and from a CSV import column,
// and every other repository that takes an owner reference validates it. Without
// the check a row in one workspace can name a user belonging to another.
func TestCompanyOwnerIDMustBeInWorkspace(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "owner.db"), MaxOpenConns: 2, MaxIdleConns: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	now := time.Now().UTC()
	for _, workspace := range []string{"one", "two"} {
		if _, err := database.SQL().ExecContext(ctx, "INSERT INTO workspaces(id,name,created_at) VALUES(?,?,?)", workspace, workspace, now); err != nil {
			t.Fatal(err)
		}
		// Each owner lives in its own workspace.
		if _, err := database.SQL().ExecContext(ctx,
			"INSERT INTO users(id,workspace_id,email,password_hash,created_at,updated_at) VALUES(?,?,?,?,?,?)",
			"user-"+workspace, workspace, "u@"+workspace+".test", "hash", now, now); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewCompanyRepository(database.SQL())

	// A same-workspace owner is accepted, so this is a scoping rule, not a ban.
	if err := repo.Create(ctx, &model.Company{ID: "ok", WorkspaceID: "one", Name: "Ok", OwnerID: "user-one", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("same-workspace owner rejected: %v", err)
	}

	// A user belonging to another workspace must be refused.
	err = repo.Create(ctx, &model.Company{ID: "bad", WorkspaceID: "one", Name: "Bad", OwnerID: "user-two", CreatedAt: now, UpdatedAt: now})
	if !errors.Is(err, ErrInvalidReference) {
		t.Fatalf("cross-workspace owner accepted on create: %v", err)
	}

	// Update writes owner_id too, so it must be covered as well.
	if err := repo.Update(ctx, &model.Company{ID: "ok", WorkspaceID: "one", Name: "Ok", OwnerID: "user-two", CreatedAt: now, UpdatedAt: now}); !errors.Is(err, ErrInvalidReference) {
		t.Fatalf("cross-workspace owner accepted on update: %v", err)
	}
}
