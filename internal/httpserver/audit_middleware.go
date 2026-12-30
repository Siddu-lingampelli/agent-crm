package httpserver

import (
	"context"
	"crm.local/internal/auth"
	"crm.local/internal/model"
	"crm.local/internal/repository"
	"crm.local/internal/security"
	"crm.local/internal/uuid"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// auditBodyCaptureLimit caps how much of a create response the middleware
// buffers while reading the new resource id. A created record's id appears in
// the first few hundred bytes, so this never needs to hold a whole payload.
const auditBodyCaptureLimit = 64 << 10 // 64 KiB

type auditResponse struct {
	http.ResponseWriter
	status int
	// captureBody is on only for a POST to a create route, where the new
	// resource id appears in the response body rather than the path.
	captureBody  bool
	captureLimit int
	body         []byte
}

func (w *auditResponse) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *auditResponse) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	// Only POSTs to a create route need the body: those are the only audited
	// requests whose resource id is absent from the path. Buffering anything
	// else would hold response payloads the audit log never reads.
	limit := w.captureLimit
	if limit <= 0 || limit > auditBodyCaptureLimit {
		limit = auditBodyCaptureLimit
	}
	if w.captureBody && w.status >= 200 && w.status < 300 && len(w.body) < limit {
		w.body = append(w.body, body[:min(len(body), limit-len(w.body))]...)
	}
	return w.ResponseWriter.Write(body)
}
func (w *auditResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// auditResourceID extracts the id of a freshly created record from a JSON
// response body. Returns "" for anything else — a create handler that reports
// its id under another shape simply yields no resource id, as before.
func auditResourceID(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var envelope struct {
		ID string `json:"id"`
		// Nested envelopes (for example {"data":{"id":...}}) carry the same field.
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return ""
	}
	if strings.TrimSpace(envelope.ID) != "" {
		return envelope.ID
	}
	return strings.TrimSpace(envelope.Data.ID)
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}

func auditAction(method, path string) string {
	trimmed := strings.TrimPrefix(path, "/api/v1/")
	parts := strings.Split(trimmed, "/")
	if len(parts) >= 2 && method == http.MethodPost {
		last := parts[len(parts)-1]
		switch last {
		case "create", "approve", "send", "convert", "complete", "execute", "sync", "test", "retry", "import", "apply", "restore", "reveal", "rotate", "gc", "password":
			return last
		}
	}
	return strings.ToLower(method)
}

// Record successful REST writes without request bodies, credentials or tokens.
// Authentication must wrap this middleware so the verified actor is available.
func AuditMiddleware(repo *repository.AdminRepository, log *slog.Logger) func(http.Handler) http.Handler {
	return AuditMiddlewareWithOptions(repo, log, nil, auditBodyCaptureLimit)
}

// AuditMiddlewareWithOptions records successful REST writes with trusted-proxy
// client IP resolution and a bounded response-body capture limit.
func AuditMiddlewareWithOptions(repo *repository.AdminRepository, log *slog.Logger, trustedProxies []string, captureLimit int) func(http.Handler) http.Handler {
	if captureLimit <= 0 || captureLimit > auditBodyCaptureLimit {
		captureLimit = auditBodyCaptureLimit
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method != "POST" && r.Method != "PATCH" && r.Method != "DELETE" && r.Method != "PUT") || !strings.HasPrefix(r.URL.Path, "/api/v1/") || r.URL.Path == "/api/v1/mcp" {
				next.ServeHTTP(w, r)
				return
			}
			// A create route uses a verb segment (/deals/create) instead of an
			// {id} segment, so the new record's id is only in the response body.
			isCreate := r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/create")
			response := &auditResponse{ResponseWriter: w, captureBody: isCreate, captureLimit: captureLimit}
			next.ServeHTTP(response, r)
			if response.status < 200 || response.status >= 300 {
				return
			}
			actor := auth.GetAuth(r)
			if actor.ActorID == "" {
				return
			}
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")
			resource := parts[0]
			id := r.PathValue("id")
			if id == "" {
				id = r.PathValue("hash")
			}
			if id == "" {
				if len(response.body) > captureLimit {
					response.body = response.body[:captureLimit]
				}
				id = auditResourceID(response.body)
			}
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
			defer cancel()
			event := &model.AuditLog{
				ID:           uuid.New(),
				WorkspaceID:  actor.WorkspaceID,
				ActorType:    actor.ActorType,
				ActorID:      actor.ActorID,
				Action:       auditAction(r.Method, r.URL.Path),
				ResourceType: resource,
				ResourceID:   id,
				OldValues:    "{}",
				NewValues:    "{}",
				IPAddress:    security.ClientIP(r, trustedProxies),
				UserAgent:    truncateUTF8(r.UserAgent(), 512),
				CreatedAt:    time.Now().UTC(),
			}
			if err := repo.CreateAuditLog(ctx, event); err != nil {
				log.Error("could not persist REST audit event", "error", err, "resource", resource)
			}
		})
	}
}
