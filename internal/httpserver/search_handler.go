// Package httpserver — search handler.
package httpserver

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"crm.local/internal/jsonutil"
	"crm.local/internal/service/search"
)

// SearchHandler wraps the search service for HTTP.
type SearchHandler struct {
	svc *search.Service
	log *slog.Logger
}

// NewSearchHandler returns a handler for search endpoints.
func NewSearchHandler(svc *search.Service, log *slog.Logger) *SearchHandler {
	return &SearchHandler{svc: svc, log: log}
}

func (h *SearchHandler) Search(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if actor.ActorID == "" {
		jsonutil.Error(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 10
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			jsonutil.Error(w, http.StatusBadRequest, "validation_failed", "invalid limit parameter")
			return
		}
		limit = n
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	if query == "" {
		jsonutil.Write(w, http.StatusOK, search.SearchResponse{Results: []search.SearchResult{}, Total: 0, Query: "", Limit: limit})
		return
	}

	allowedEntities := map[string]bool{
		"companies": true, "contacts": true, "leads": true,
		"deals": true, "tasks": true, "projects": true,
	}
	entities := []string{"companies", "contacts", "leads", "deals", "tasks", "projects"}
	if v := strings.TrimSpace(r.URL.Query().Get("entities")); v != "" {
		seen := map[string]bool{}
		parsed := []string{}
		for _, part := range strings.Split(v, ",") {
			e := strings.ToLower(strings.TrimSpace(part))
			if e == "" {
				continue
			}
			if !allowedEntities[e] {
				jsonutil.Error(w, http.StatusBadRequest, "validation_failed", "unknown search entity: "+e)
				return
			}
			if !seen[e] {
				seen[e] = true
				parsed = append(parsed, e)
			}
		}
		if len(parsed) == 0 {
			jsonutil.Error(w, http.StatusBadRequest, "validation_failed", "at least one valid entity is required")
			return
		}
		entities = parsed
	}

	opts := search.SearchOptions{
		Query:     query,
		Entities:  entities,
		Limit:     limit,
		Workspace: actor.WorkspaceID,
		Actor:     actor,
	}

	resp, err := h.svc.Search(r.Context(), opts)
	if err != nil {
		h.log.Error("search failed", "error", err)
		jsonutil.Error(w, http.StatusInternalServerError, "search_failed", "search failed")
		return
	}

	jsonutil.Write(w, http.StatusOK, resp)
}
