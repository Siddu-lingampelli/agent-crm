// Package search implements global full-text search across CRM entities.
package search

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"crm.local/internal/permissions"
)

// SearchResult represents a single search hit.
type SearchResult struct {
	EntityType string         `json:"entity_type"`
	EntityID   string         `json:"entity_id"`
	Title      string         `json:"title"`
	Subtitle   string         `json:"subtitle"`
	URL        string         `json:"url"`
	Score      float64        `json:"score"`
	Metadata   map[string]any `json:"metadata"`
}

// SearchResponse is the search results envelope.
type SearchResponse struct {
	Results []SearchResult `json:"results"`
	Total   int            `json:"total"`
	Query   string         `json:"query"`
	Limit   int            `json:"limit"`
}

// Service provides full-text search.
type Service struct {
	db *sql.DB
}

// New returns a search service.
func New(db *sql.DB) *Service {
	return &Service{db: db}
}

// SearchOptions configures the search.
type SearchOptions struct {
	Query     string
	Entities  []string // "companies", "contacts", "leads", "deals", "tasks", "projects"
	Limit     int
	Actor     permissions.AuthContext
	Workspace string
}

// Search performs a global full-text search across entities.
func (s *Service) Search(ctx context.Context, opts SearchOptions) (SearchResponse, error) {
	if opts.Limit <= 0 {
		opts.Limit = 10
	}
	if opts.Limit > 50 {
		opts.Limit = 50
	}
	if strings.TrimSpace(opts.Query) == "" {
		return SearchResponse{Results: []SearchResult{}, Total: 0, Query: "", Limit: opts.Limit}, nil
	}
	// Each entity table below enforces its own "<entity>:read" scope, so keys
	// scoped to a single entity (without search:read) can only search that entity.

	allResults := []SearchResult{}
	entities := opts.Entities
	if len(entities) == 0 {
		entities = []string{"companies", "contacts", "leads", "deals", "tasks", "projects"}
	}
	seenEntities := make(map[string]bool, len(entities))

	for _, rawEntity := range entities {
		entity := strings.ToLower(strings.TrimSpace(rawEntity))
		if entity == "" || seenEntities[entity] {
			continue
		}
		seenEntities[entity] = true
		if err := permissions.Authorize(opts.Actor, entity+":read"); err != nil {
			continue
		}
		entityResults, err := s.searchEntity(ctx, entity, opts.Query, opts.Actor.WorkspaceID, opts.Limit)
		if err != nil {
			return SearchResponse{}, fmt.Errorf("search %s: %w", entity, err)
		}
		normalizeEntityScores(entityResults)
		allResults = append(allResults, entityResults...)
	}

	sortByScore(allResults)
	total := len(allResults)
	if len(allResults) > opts.Limit {
		allResults = allResults[:opts.Limit]
	}

	return SearchResponse{
		Results: allResults,
		Total:   total,
		Query:   opts.Query,
		Limit:   opts.Limit,
	}, nil
}

// normalizeEntityScores scales each entity table's raw BM25 scores into (0, 1]
// so results from different FTS5 indexes can be merged fairly.
func normalizeEntityScores(items []SearchResult) {
	if len(items) == 0 {
		return
	}
	var maxScore float64
	for _, it := range items {
		if it.Score > maxScore {
			maxScore = it.Score
		}
	}
	if maxScore <= 0 {
		for i := range items {
			items[i].Score = 1.0 / float64(i+1)
		}
		return
	}
	for i := range items {
		items[i].Score = items[i].Score / maxScore
	}
}

func (s *Service) searchEntity(ctx context.Context, entity, query, workspace string, limit int) ([]SearchResult, error) {
	var sqlText string
	var args []any

	// Build FTS query with wildcard suffix for prefix matching, stripping NUL/quote-only tokens.
	cleaned := strings.ReplaceAll(query, "\x00", " ")
	rawWords := strings.Fields(cleaned)
	words := make([]string, 0, len(rawWords))
	for _, word := range rawWords {
		if strings.Trim(word, `"`) == "" {
			continue
		}
		words = append(words, "\""+strings.ReplaceAll(word, "\"", "\"\"")+"\"*")
	}
	if len(words) == 0 {
		return []SearchResult{}, nil
	}
	ftsQuery := strings.Join(words, " AND ")

	switch entity {
	case "companies":
		sqlText = `SELECT c.id, c.name, TRIM(COALESCE(c.domain, '') || ' ' || COALESCE(c.industry, '')), 'companies', -bm25(fts_companies)
			FROM fts_companies f
			JOIN companies c ON c.rowid = f.rowid
			WHERE fts_companies MATCH ? AND c.workspace_id = ? AND c.archived_at IS NULL
			ORDER BY bm25(fts_companies) LIMIT ?`
		args = []any{ftsQuery, workspace, limit}
	case "contacts":
		sqlText = `SELECT c.id, TRIM(c.first_name || ' ' || COALESCE(c.last_name, '')), TRIM(COALESCE(c.email, '') || ' ' || COALESCE(c.job_title, '')), 'contacts', -bm25(fts_contacts)
			FROM fts_contacts f
			JOIN contacts c ON c.rowid = f.rowid
			WHERE fts_contacts MATCH ? AND c.workspace_id = ? AND c.archived_at IS NULL
			ORDER BY bm25(fts_contacts) LIMIT ?`
		args = []any{ftsQuery, workspace, limit}
	case "leads":
		sqlText = `SELECT l.id, l.display_name, TRIM(COALESCE(l.email, '') || ' ' || COALESCE(l.company_name, '')), 'leads', -bm25(fts_leads)
			FROM fts_leads f
			JOIN leads l ON l.rowid = f.rowid
			WHERE fts_leads MATCH ? AND l.workspace_id = ? AND l.archived_at IS NULL
			ORDER BY bm25(fts_leads) LIMIT ?`
		args = []any{ftsQuery, workspace, limit}
	case "deals":
		sqlText = `SELECT d.id, d.name, COALESCE(d.description, ''), 'deals', -bm25(fts_deals)
			FROM fts_deals f
			JOIN deals d ON d.rowid = f.rowid
			WHERE fts_deals MATCH ? AND d.workspace_id = ? AND d.archived_at IS NULL
			ORDER BY bm25(fts_deals) LIMIT ?`
		args = []any{ftsQuery, workspace, limit}
	case "tasks":
		sqlText = `SELECT t.id, t.title, COALESCE(t.description, ''), 'tasks', -bm25(fts_tasks)
			FROM fts_tasks f
			JOIN tasks t ON t.rowid = f.rowid
			WHERE fts_tasks MATCH ? AND t.workspace_id = ? AND t.archived_at IS NULL
			ORDER BY bm25(fts_tasks) LIMIT ?`
		args = []any{ftsQuery, workspace, limit}
	case "projects":
		sqlText = `SELECT p.id, p.name, COALESCE(p.description, ''), 'projects', -bm25(fts_projects)
			FROM fts_projects f
			JOIN projects p ON p.rowid = f.rowid
			WHERE fts_projects MATCH ? AND p.workspace_id = ? AND p.archived_at IS NULL
			ORDER BY bm25(fts_projects) LIMIT ?`
		args = []any{ftsQuery, workspace, limit}
	default:
		return nil, fmt.Errorf("unknown entity: %s", entity)
	}

	rows, err := s.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var id, title, subtitle, entityType string
		var score float64
		if err := rows.Scan(&id, &title, &subtitle, &entityType, &score); err != nil {
			return nil, err
		}
		results = append(results, SearchResult{
			EntityType: entityType,
			EntityID:   id,
			Title:      title,
			Subtitle:   subtitle,
			URL:        fmt.Sprintf("/api/v1/%s/%s", entityType, id),
			Score:      score,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func sortByScore(results []SearchResult) {
	slices.SortFunc(results, func(a, b SearchResult) int {
		return cmp.Compare(b.Score, a.Score)
	})
}
