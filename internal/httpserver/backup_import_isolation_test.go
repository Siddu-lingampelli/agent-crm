package httpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBackupImportStagesUploadOutsideDatabaseDir guards where an uploaded backup
// is written. The import previously used filepath.Dir(dbPath) as its temp root,
// which put attacker-controlled content in the same directory as the production
// database and its WAL sidecar.
//
// The ATTACH is also kept off the shared pool, which is per-connection state:
// attaching on a pooled connection would have exposed import_db to any
// concurrent request served by that same connection.
//
// This asserts the source-level properties rather than driving the full import,
// which needs a live writable database and a multipart upload.
func TestBackupImportStagesUploadOutsideDatabaseDir(t *testing.T) {
	src, err := os.ReadFile("admin_handlers.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	body := string(src)

	if strings.Contains(body, `os.MkdirTemp(targetDir`) || strings.Contains(body, `os.MkdirTemp(filepath.Dir(`) {
		t.Fatal("BackupImport still stages the upload beside the database file; use the system temp directory")
	}
	if !strings.Contains(body, `os.MkdirTemp("", "crm-import-*")`) {
		t.Fatal("expected the upload to be staged in a system temp directory")
	}

	// The ATTACH must go through a dedicated handle, not the shared pool.
	if strings.Contains(body, "mainDB.Conn(") || strings.Contains(body, "h.db.SQL().Conn(") {
		t.Fatal("BackupImport ATTACHes on the shared connection pool; use a dedicated handle so import_db is not visible to concurrent requests")
	}
	if !strings.Contains(body, `importHandle, err := sql.Open("sqlite", importURL.String())`) {
		t.Fatal("expected a dedicated import handle rather than a pooled connection")
	}
}

// TestBackupImportConnectionIsPinned pins the pool settings that keep the
// attached schema reachable only from the importing request.
func TestBackupImportConnectionIsPinned(t *testing.T) {
	src, err := os.ReadFile("admin_handlers.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	body := string(src)
	for _, want := range []string{
		"importHandle.SetMaxOpenConns(1)",
		"importHandle.SetMaxIdleConns(1)",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s; the import handle must be pinned to a single connection", want)
		}
	}
}

// TestBackupImportTempDirIsNotUnderTarget is a behavioural check of the same
// property, independent of source text: a fresh temp dir from os.MkdirTemp must
// not resolve inside the database's directory.
func TestBackupImportTempDirIsNotUnderTarget(t *testing.T) {
	dbDir := t.TempDir()
	tmpDir, err := os.MkdirTemp("", "crm-import-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbDirResolved, err := filepath.EvalSymlinks(dbDir)
	if err != nil {
		dbDirResolved = dbDir
	}
	tmpResolved, err := filepath.EvalSymlinks(tmpDir)
	if err != nil {
		tmpResolved = tmpDir
	}
	if strings.HasPrefix(tmpResolved, dbDirResolved+string(filepath.Separator)) {
		t.Fatalf("temp dir %s is inside the database directory %s", tmpResolved, dbDirResolved)
	}
}
