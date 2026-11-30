package httpserver

import (
	"context"
	"crm.local/internal/auth"
	"crm.local/internal/model"
	"crm.local/internal/repository"
	"crm.local/internal/uuid"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"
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
	captureBody bool
	body        []byte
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
	if w.captureBody && w.status >= 200 && w.status < 300 && len(w.body) < auditBodyCaptureLimit {
		w.body = append(w.body, body[:min(len(body), auditBodyCaptureLimit-len(w.body))]...)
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

// Record successful REST writes without request bodies, credentials or tokens.
// Authentication must wrap this middleware so the verified actor is available.
func AuditMiddleware(repo *repository.AdminRepository, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method != "POST" && r.Method != "PATCH" && r.Method != "DELETE" && r.Method != "PUT") || !strings.HasPrefix(r.URL.Path, "/api/v1/") || r.URL.Path == "/api/v1/mcp" {
				next.ServeHTTP(w, r)
				return
			}
			// A create route uses a verb segment (/deals/create) instead of an
			// {id} segment, so the new record's id is only in the response body.
			isCreate := r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/create")
			response := &auditResponse{ResponseWriter: w, captureBody: isCreate}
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
			// Updates and deletes carry the id in the path. Creates do not —
			// they use a verb segment like /deals/create, so the new record's id
			// only exists in the response body. Reading it keeps create events
			// attributable to the record they created instead of "post deals"
			// with no resource.
			id := r.PathValue("id")
			if id == "" {
				id = auditResourceID(response.body)
			}
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
			defer cancel()
			event := &model.AuditLog{ID: uuid.New(), WorkspaceID: actor.WorkspaceID, ActorType: actor.ActorType, ActorID: actor.ActorID, Action: strings.ToLower(r.Method), ResourceType: resource, ResourceID: id, OldValues: "{}", NewValues: "{}", IPAddress: r.RemoteAddr, UserAgent: r.UserAgent()[:min(len(r.UserAgent()), 512)], CreatedAt: time.Now().UTC()}
			if err := repo.CreateAuditLog(ctx, event); err != nil {
				log.Error("could not persist REST audit event", "error", err, "resource", resource)
			}
		})
	}
}
