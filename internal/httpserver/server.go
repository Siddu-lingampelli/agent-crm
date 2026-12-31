// Package httpserver implements the production HTTP server and middleware.
package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"crm.local/internal/jsonutil"
	"crm.local/internal/metrics"
	"crm.local/internal/security"
)

// Server is a thin wrapper over net/http that enforces request
// deadlines, structured logging and a tiny memory budget.
type Server struct {
	cfg       Config
	log       *slog.Logger
	mux       *http.ServeMux
	publicMux *http.ServeMux
	start     time.Time

	middlewares       []func(http.Handler) http.Handler
	publicMiddlewares []func(http.Handler) http.Handler
	staticHandler     http.Handler
	rootMu            sync.Mutex
	staticRoot        *os.Root
}

// Config holds server-level settings.
type Config struct {
	Addr            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
}

// New returns a new server instance.
func New(cfg Config, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{
		cfg:               cfg,
		log:               log,
		mux:               http.NewServeMux(),
		publicMux:         http.NewServeMux(),
		start:             time.Now(),
		middlewares:       []func(http.Handler) http.Handler{},
		publicMiddlewares: []func(http.Handler) http.Handler{},
	}
}

// Middleware adds a middleware function to the chain (applies to protected routes).
func (s *Server) Middleware(middleware func(http.Handler) http.Handler) {
	s.middlewares = append(s.middlewares, middleware)
}

// MiddlewareNoAuth adds a middleware function to the public route chain.
func (s *Server) MiddlewareNoAuth(middleware func(http.Handler) http.Handler) {
	s.publicMiddlewares = append(s.publicMiddlewares, middleware)
}

// Uptime returns the elapsed time since the server was created.
func (s *Server) Uptime() time.Duration {
	return time.Since(s.start)
}

// MemoryStatus returns real process RSS measured by the backend.
func (s *Server) MemoryStatus() map[string]any {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return map[string]any{
		"allocated_bytes": m.TotalAlloc,
		"runtime_bytes":   m.Sys,
		"heap_bytes":      m.HeapAlloc,
		"goroutines":      runtime.NumGoroutine(),
		"gc_runs":         m.NumGC,
		"uptime_seconds":  s.Uptime().Seconds(),
	}
}

// HandleFunc registers a handler with the server's mux (protected by middleware).
func (s *Server) HandleFunc(pattern string, h http.HandlerFunc) {
	s.mux.HandleFunc(pattern, h)
}

// HandleFuncNoAuth registers a handler without applying auth middleware.
func (s *Server) HandleFuncNoAuth(pattern string, h http.HandlerFunc) {
	s.publicMux.HandleFunc(pattern, h)
}

// Close releases cached OS handles held by the server (e.g. static os.Root).
func (s *Server) Close() {
	s.rootMu.Lock()
	defer s.rootMu.Unlock()
	if s.staticRoot != nil {
		_ = s.staticRoot.Close()
		s.staticRoot = nil
	}
}

// ServeStatic registers a disk-backed static file handler for the built React
// SPA under fsPath (cached via os.OpenRoot to avoid reopening on every request).
func (s *Server) ServeStatic(prefix, fsPath string) {
	getRoot := func() (*os.Root, error) {
		s.rootMu.Lock()
		defer s.rootMu.Unlock()
		if s.staticRoot != nil {
			return s.staticRoot, nil
		}
		root, err := os.OpenRoot(fsPath)
		if err != nil {
			return nil, err
		}
		s.staticRoot = root
		return root, nil
	}
	s.staticHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// First check if this is an API path that should not be served as static
		// This MUST be checked BEFORE method validation so API methods (DELETE, POST, etc.) work
		isAPIPath := strings.HasPrefix(r.URL.Path, "/api/") ||
			r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/") ||
			strings.HasPrefix(r.URL.Path, "/oauth/") || strings.HasPrefix(r.URL.Path, "/.well-known/") ||
			strings.HasPrefix(r.URL.Path, "/t/")

		if isAPIPath {
			jsonutil.Error(w, http.StatusNotFound, "not_found", "resource not found")
			return
		}

		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		root, err := getRoot()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "."
		}
		name, err = filepath.Localize(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		info, err := root.Stat(name)
		if err != nil || info.IsDir() {
			if filepath.Ext(r.URL.Path) != "" && r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-cache, must-revalidate")
			http.ServeFileFS(w, r, root.FS(), "index.html")
			return
		}
		if name == "index.html" {
			w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		} else if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.FileServerFS(root.FS()).ServeHTTP(w, r)
	})
}

func redactLogPath(path string) string { return security.RedactLogPath(path) }

type panicTrackWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *panicTrackWriter) WriteHeader(code int) {
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *panicTrackWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(b)
}

func (w *panicTrackWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// RecoverMiddleware recovers non-abort panics without corrupting committed responses.
func RecoverMiddleware(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tw := &panicTrackWriter{ResponseWriter: w}
			defer func() {
				if rec := recover(); rec != nil {
					if rec == http.ErrAbortHandler {
						panic(rec)
					}
					log.Error("panic recovered", "error", rec, "path", redactLogPath(r.URL.Path), "stack", string(debug.Stack()))
					if !tw.wroteHeader {
						jsonutil.Error(tw, http.StatusInternalServerError, "internal_error", "internal server error")
					}
				}
			}()
			next.ServeHTTP(tw, r)
		})
	}
}

// middleware chains all protected middlewares (logging runs once in publicMiddleware).
func (s *Server) middleware(next http.Handler) http.Handler {
	for i := len(s.middlewares) - 1; i >= 0; i-- {
		next = s.middlewares[i](next)
	}
	return next
}

// publicMiddleware chains public middlewares, panic recovery, and request logging.
func (s *Server) publicMiddleware(next http.Handler) http.Handler {
	for i := len(s.publicMiddlewares) - 1; i >= 0; i-- {
		next = s.publicMiddlewares[i](next)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tw := &panicTrackWriter{ResponseWriter: w}
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				s.log.Error("panic recovered", "error", rec, "path", redactLogPath(r.URL.Path), "stack", string(debug.Stack()))
				if !tw.wroteHeader {
					jsonutil.Error(tw, http.StatusInternalServerError, "internal_error", "internal server error")
				}
			}
		}()
		s.log.Info("incoming request", "method", r.Method, "path", redactLogPath(r.URL.Path))
		next.ServeHTTP(tw, r)
	})
}

// Handler returns the wrapped http.Handler with middleware.
// Protected routes are wrapped with middleware; public routes are served directly.
func (s *Server) Handler() http.Handler {
	// Wrap both muxes with their respective middleware chains
	protectedHandler := s.middleware(s.mux)

	// Create a combined handler that checks public routes first, then protected, then static
	combined := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check if the request matches any public route pattern
		pubHandler, pattern := s.publicMux.Handler(r)
		if pattern != "" {
			metrics.SetRoutePattern(r.Context(), pattern)
			s.publicMux.ServeHTTP(w, r)
			return
		}

		// Check if the request matches any protected route pattern
		protHandler, protectedPattern := s.mux.Handler(r)
		if protectedPattern != "" {
			metrics.SetRoutePattern(r.Context(), protectedPattern)
			protectedHandler.ServeHTTP(w, r)
			return
		}

		// Method-qualified routes return a 405 handler with pattern == ""; preserve 405 instead of falling through to 404/SPA.
		if isMethodMismatch(pubHandler) {
			metrics.SetRoutePattern(r.Context(), "method_not_allowed")
			pubHandler.ServeHTTP(w, r)
			return
		}
		if isMethodMismatch(protHandler) {
			metrics.SetRoutePattern(r.Context(), "method_not_allowed")
			protHandler.ServeHTTP(w, r)
			return
		}

		// If no protected route matches, try static files
		if s.staticHandler != nil {
			metrics.SetRoutePattern(r.Context(), "static")
			s.staticHandler.ServeHTTP(w, r)
			return
		}

		// Nothing matched. API paths get the canonical JSON error envelope so
		// clients parse errors uniformly; anything else is a static 404.
		if strings.HasPrefix(r.URL.Path, "/api/") {
			jsonutil.Error(w, http.StatusNotFound, "not_found", "resource not found")
			return
		}
		http.NotFound(w, r)
	})
	// Shared protections must run before routing and before authentication,
	// including CORS preflights for protected endpoints.
	return s.publicMiddleware(combined)
}

func isMethodMismatch(h http.Handler) bool {
	if h == nil {
		return false
	}
	rec := &statusProbeWriter{}
	h.ServeHTTP(rec, &http.Request{})
	return rec.status == http.StatusMethodNotAllowed
}

type statusProbeWriter struct {
	header http.Header
	status int
}

func (w *statusProbeWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}
func (w *statusProbeWriter) WriteHeader(code int)      { w.status = code }
func (w *statusProbeWriter) Write(p []byte) (int, error) { return len(p), nil }

// Shutdown is a no-op placeholder; graceful shutdown is handled by App.
func (s *Server) Shutdown(ctx context.Context) {}
