// internal/service/search/fuzz_test.go
package search

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"crm.local/internal/permissions"
	_ "modernc.org/sqlite"
)

func FuzzSearchQuery(f *testing.F) {
	testCases := []string{
		"test",
		"test query",
		"test*",
		"test?",
		"test AND query",
		"test OR query",
		"\"exact phrase\"",
		"field:value",
		"+required -excluded",
		strings.Repeat("a", 1000),
		"",
		" ",
		"' OR '1'='1",
		"<script>alert(1)</script>",
	}

	for _, tc := range testCases {
		f.Add(tc)
	}

	f.Fuzz(func(t *testing.T, query string) {
		// Create in-memory database for fuzzing
		db, err := sql.Open("sqlite", "file::memory:?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		// Create minimal schema for FTS
		_, err = db.Exec(`
			CREATE TABLE companies (id TEXT PRIMARY KEY, workspace_id TEXT, name TEXT, domain TEXT, industry TEXT, archived_at TEXT);
			CREATE TABLE contacts (id TEXT PRIMARY KEY, workspace_id TEXT, first_name TEXT, last_name TEXT, email TEXT, job_title TEXT, archived_at TEXT);
			CREATE TABLE leads (id TEXT PRIMARY KEY, workspace_id TEXT, display_name TEXT, email TEXT, company_name TEXT, archived_at TEXT);
			CREATE TABLE deals (id TEXT PRIMARY KEY, workspace_id TEXT, name TEXT, description TEXT, archived_at TEXT);
			CREATE TABLE tasks (id TEXT PRIMARY KEY, workspace_id TEXT, title TEXT, description TEXT, archived_at TEXT);
			CREATE TABLE projects (id TEXT PRIMARY KEY, workspace_id TEXT, name TEXT, description TEXT, archived_at TEXT);
			CREATE VIRTUAL TABLE fts_companies USING fts5(name, domain, industry, notes);
			CREATE VIRTUAL TABLE fts_contacts USING fts5(first_name, last_name, email, phone, job_title, notes);
			CREATE VIRTUAL TABLE fts_leads USING fts5(display_name, first_name, last_name, email, phone, company_name, notes);
			CREATE VIRTUAL TABLE fts_deals USING fts5(name, description);
			CREATE VIRTUAL TABLE fts_tasks USING fts5(title, description);
			CREATE VIRTUAL TABLE fts_projects USING fts5(name, description);
		`)
		if err != nil {
			t.Fatal(err)
		}

		svc := New(db)
		opts := SearchOptions{
			Query: query,
			Limit: 10,
			Actor: permissions.AuthContext{
				ActorType:   "user",
				ActorID:     "u1",
				WorkspaceID: "test",
				Scopes:      []string{"companies:read", "contacts:read", "leads:read", "deals:read", "tasks:read", "projects:read"},
			},
		}
		// Should not panic or return FTS5 syntax errors for arbitrary input.
		if _, err := svc.Search(context.Background(), opts); err != nil {
			t.Fatalf("search failed for query %q: %v", query, err)
		}
	})
}
