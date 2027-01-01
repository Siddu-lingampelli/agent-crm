package httpserver

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests pin the backup-import schema contract. The importer copies rows by
// column name and rewrites workspace_id, so an uploaded file whose tables lack
// that column could import rows that cannot be scoped to the caller's workspace.
// Table-existence checks alone did not catch that.

// openImportDB creates an empty SQLite file and returns a handle to build
// crafted uploads against.
func openImportDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), name)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func execAll(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
}

// TestValidateImportShapeRejectsMissingWorkspaceColumn is the regression test:
// a file with all the tables but a companies table lacking workspace_id must be
// rejected, because the row filter would otherwise be unable to scope it.
func TestValidateImportShapeRejectsMissingWorkspaceColumn(t *testing.T) {
	db := openImportDB(t, "shape.db")
	execAll(t, db,
		`CREATE TABLE users (id TEXT PRIMARY KEY)`,
		`CREATE TABLE workspaces (id TEXT PRIMARY KEY, name TEXT)`,
		`CREATE TABLE companies (id TEXT PRIMARY KEY, name TEXT)`, // no workspace_id
	)

	err := validateImportShape(context.Background(), db)
	if err == nil {
		t.Fatal("validateImportShape accepted a companies table with no workspace_id; want rejection")
	}
	if !strings.Contains(err.Error(), "companies") || !strings.Contains(err.Error(), "workspace_id") {
		t.Fatalf("error = %v, want it to name the table and the missing column", err)
	}
}

// TestValidateImportShapeAcceptsValidBackup confirms the check is not a blanket
// rejection: a correctly shaped backup passes.
func TestValidateImportShapeAcceptsValidBackup(t *testing.T) {
	db := openImportDB(t, "valid.db")
	execAll(t, db,
		`CREATE TABLE users (id TEXT PRIMARY KEY)`,
		`CREATE TABLE workspaces (id TEXT PRIMARY KEY, name TEXT)`,
		`CREATE TABLE pipelines (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE pipeline_stages (id TEXT PRIMARY KEY, pipeline_id TEXT)`,
		`CREATE TABLE companies (id TEXT PRIMARY KEY, workspace_id TEXT, name TEXT)`,
		`CREATE TABLE contacts (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE leads (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE deals (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE projects (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE tasks (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE notes (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE activities (id TEXT PRIMARY KEY, workspace_id TEXT)`,
	)

	if err := validateImportShape(context.Background(), db); err != nil {
		t.Fatalf("validateImportShape rejected a valid backup: %v", err)
	}
}

// TestValidateImportShapeIgnoresAbsentTables documents that a backup simply
// lacking a table is fine: the importer skips what is not there, so absence is
// not the same as a malformed shape.
func TestValidateImportShapeIgnoresAbsentTables(t *testing.T) {
	db := openImportDB(t, "sparse.db")
	execAll(t, db,
		`CREATE TABLE users (id TEXT PRIMARY KEY)`,
		`CREATE TABLE workspaces (id TEXT PRIMARY KEY, name TEXT)`,
		// companies and everything else simply absent
	)

	if err := validateImportShape(context.Background(), db); err != nil {
		t.Fatalf("validateImportShape rejected a backup that merely lacks tables: %v", err)
	}
}

// TestValidateImportShapeRejectsMissingPipelineID covers the one table scoped
// through a parent rather than by workspace_id directly.
func TestValidateImportShapeRejectsMissingPipelineID(t *testing.T) {
	db := openImportDB(t, "stages.db")
	execAll(t, db,
		`CREATE TABLE users (id TEXT PRIMARY KEY)`,
		`CREATE TABLE workspaces (id TEXT PRIMARY KEY, name TEXT)`,
		`CREATE TABLE pipelines (id TEXT PRIMARY KEY, workspace_id TEXT)`,
		`CREATE TABLE pipeline_stages (id TEXT PRIMARY KEY, name TEXT)`, // no pipeline_id
	)

	err := validateImportShape(context.Background(), db)
	if err == nil {
		t.Fatal("validateImportShape accepted pipeline_stages with no pipeline_id; want rejection")
	}
	if !strings.Contains(err.Error(), "pipeline_stages") || !strings.Contains(err.Error(), "pipeline_id") {
		t.Fatalf("error = %v, want it to name pipeline_stages and pipeline_id", err)
	}
}

// TestBackupImportCallsShapeValidation guards the wiring, not just the helper.
// The unit tests above exercise validateImportShape directly and would still
// pass if BackupImport stopped calling it, so assert the call site exists in the
// source. This is deliberately a source assertion rather than an HTTP round trip,
// because driving BackupImport needs a real writable database beside a temp path.
func TestBackupImportCallsShapeValidation(t *testing.T) {
	src, err := os.ReadFile("admin_handlers.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	if !strings.Contains(string(src), "validateImportShape(r.Context(), validateDB)") {
		t.Fatal("BackupImport no longer calls validateImportShape on the uploaded database; table-existence checks alone let a schema-mismatched file through")
	}
}
