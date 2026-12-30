// Package metrics provides a tiny dependency-free Prometheus text exposition
// endpoint plus a middleware that counts HTTP requests. It exists so the
// k8s prometheus.io/* annotations and monitoring/prometheus.yml have a real
// /metrics target without pulling in a client library.
package metrics

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type mcpMetricKey struct {
	tool   string
	status string
}

const maxMCPMetricKeys = 512

// Registry collects process and HTTP counters in Prometheus text format.
type Registry struct {
	start time.Time

	mu           sync.Mutex
	requestCount map[string]*atomic.Uint64
	requestSum   map[string]*atomic.Uint64 // microseconds
	inFlight     atomic.Int64

	// jobStats, when set, supplies live job pool counters on each scrape.
	jobStats func() (enqueued, completed, failed uint64)

	// MCP per-tool counters capped to prevent unbounded label cardinality.
	knownTools map[string]bool
	mcpCount   map[mcpMetricKey]*atomic.Uint64
	mcpSum     map[mcpMetricKey]*atomic.Uint64
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{
		start:        time.Now(),
		requestCount: map[string]*atomic.Uint64{},
		requestSum:   map[string]*atomic.Uint64{},
		mcpCount:     map[mcpMetricKey]*atomic.Uint64{},
		mcpSum:       map[mcpMetricKey]*atomic.Uint64{},
	}
}

// SetKnownMCPTools restricts MCP metric tool labels to registered tool names;
// unknown caller-supplied names are bucketed under "unknown".
func (r *Registry) SetKnownMCPTools(names []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.knownTools = make(map[string]bool, len(names))
	for _, n := range names {
		r.knownTools[n] = true
	}
}

// RecordMCPToolCall records one MCP tools/call: tool name, status ("ok"/"error")
// and duration. Safe for concurrent use and bounded in cardinality.
func (r *Registry) RecordMCPToolCall(tool, status string, dur time.Duration) {
	if status != "ok" && status != "error" {
		status = "error"
	}
	r.mu.Lock()
	if len(r.knownTools) > 0 && !r.knownTools[tool] {
		tool = "unknown"
	}
	key := mcpMetricKey{tool: tool, status: status}
	c, ok := r.mcpCount[key]
	if !ok {
		if len(r.mcpCount) >= maxMCPMetricKeys {
			key = mcpMetricKey{tool: "overflow", status: status}
			c, ok = r.mcpCount[key]
		}
		if !ok {
			c = &atomic.Uint64{}
			r.mcpCount[key] = c
		}
	}
	s, ok := r.mcpSum[key]
	if !ok {
		s = &atomic.Uint64{}
		r.mcpSum[key] = s
	}
	r.mu.Unlock()
	c.Add(1)
	s.Add(uint64(max(dur.Microseconds(), 0)))
}

// SetJobStats binds a live source of job pool counters (called on each scrape).
func (r *Registry) SetJobStats(fn func() (enqueued, completed, failed uint64)) {
	r.mu.Lock()
	r.jobStats = fn
	r.mu.Unlock()
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("hijack not supported")
}

type routeLabelKey struct{}

type routeLabel struct {
	pattern string
}

// SetRoutePattern records the matched ServeMux pattern on the request context
// so metrics middleware observes it even when inner middlewares clone *http.Request.
func SetRoutePattern(ctx context.Context, pattern string) {
	if pattern == "" {
		return
	}
	if rl, ok := ctx.Value(routeLabelKey{}).(*routeLabel); ok && rl != nil {
		rl.pattern = pattern
	}
}

// Middleware records request counts and durations by method, route pattern
// and status code.
func (r *Registry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.inFlight.Add(1)
		defer r.inFlight.Add(-1)
		start := time.Now()
		rl := &routeLabel{}
		req = req.WithContext(context.WithValue(req.Context(), routeLabelKey{}, rl))
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, req)
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		route := rl.pattern
		if route == "" {
			route = req.Pattern
		}
		if route == "" {
			route = "unmatched"
		}
		method := normalizeHTTPMethod(req.Method)
		key := fmt.Sprintf("%s|%s|%d", method, route, status)
		r.mu.Lock()
		count, ok := r.requestCount[key]
		if !ok {
			if len(r.requestCount) >= 512 {
				key = fmt.Sprintf("%s|overflow|%d", method, status)
				count, ok = r.requestCount[key]
			}
			if !ok {
				count = &atomic.Uint64{}
				r.requestCount[key] = count
			}
		}
		sum, ok := r.requestSum[key]
		if !ok {
			sum = &atomic.Uint64{}
			r.requestSum[key] = sum
		}
		r.mu.Unlock()
		count.Add(1)
		sum.Add(uint64(time.Since(start).Microseconds()))
	})
}

// Handler writes the current metrics in Prometheus text exposition format.
func (r *Registry) Handler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	var b strings.Builder
	b.WriteString("# HELP crm_up Whether the CRM process is up (always 1).\n# TYPE crm_up gauge\ncrm_up 1\n")
	fmt.Fprintf(&b, "# HELP crm_uptime_seconds Seconds since process start.\n# TYPE crm_uptime_seconds gauge\ncrm_uptime_seconds %.3f\n", time.Since(r.start).Seconds())

	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	writeGauge(&b, "crm_go_goroutines", "Number of goroutines.", float64(runtime.NumGoroutine()))
	writeGauge(&b, "crm_go_mem_alloc_bytes", "Heap bytes allocated and in use.", float64(m.HeapAlloc))
	writeGauge(&b, "crm_go_mem_sys_bytes", "Total bytes obtained from the OS.", float64(m.Sys))
	writeGauge(&b, "crm_go_gc_runs_total", "Number of completed GC cycles.", float64(m.NumGC))

	writeGauge(&b, "crm_http_requests_in_flight", "HTTP requests currently being served.", float64(r.inFlight.Load()))

	r.mu.Lock()
	keys := make([]string, 0, len(r.requestCount))
	for k := range r.requestCount {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b.WriteString("# HELP crm_http_requests_total Total HTTP requests by method, route and status.\n# TYPE crm_http_requests_total counter\n")
	for _, k := range keys {
		parts := strings.SplitN(k, "|", 3)
		fmt.Fprintf(&b, "crm_http_requests_total{method=\"%s\",route=\"%s\",status=\"%s\"} %d\n", escapePromLabel(parts[0]), escapePromLabel(parts[1]), escapePromLabel(parts[2]), r.requestCount[k].Load())
	}
	b.WriteString("# HELP crm_http_request_duration_microseconds_total Total request duration in microseconds.\n# TYPE crm_http_request_duration_microseconds_total counter\n")
	for _, k := range keys {
		parts := strings.SplitN(k, "|", 3)
		fmt.Fprintf(&b, "crm_http_request_duration_microseconds_total{method=\"%s\",route=\"%s\",status=\"%s\"} %d\n", escapePromLabel(parts[0]), escapePromLabel(parts[1]), escapePromLabel(parts[2]), r.requestSum[k].Load())
	}
	jobFn := r.jobStats
	r.mu.Unlock()

	var jobsEnqueued, jobsCompleted, jobsFailed uint64
	if jobFn != nil {
		jobsEnqueued, jobsCompleted, jobsFailed = jobFn()
	}
	writeCounter(&b, "crm_jobs_enqueued_total", "Jobs enqueued into the worker pool.", jobsEnqueued)
	writeCounter(&b, "crm_jobs_completed_total", "Jobs completed by the worker pool.", jobsCompleted)
	writeCounter(&b, "crm_jobs_failed_total", "Jobs that failed in the worker pool.", jobsFailed)

	r.mu.Lock()
	mcpKeys := make([]mcpMetricKey, 0, len(r.mcpCount))
	for k := range r.mcpCount {
		mcpKeys = append(mcpKeys, k)
	}
	sort.Slice(mcpKeys, func(i, j int) bool {
		if mcpKeys[i].tool != mcpKeys[j].tool {
			return mcpKeys[i].tool < mcpKeys[j].tool
		}
		return mcpKeys[i].status < mcpKeys[j].status
	})
	if len(mcpKeys) > 0 {
		b.WriteString("# HELP crm_mcp_tool_calls_total Total MCP tool calls by tool and status.\n# TYPE crm_mcp_tool_calls_total counter\n")
		for _, k := range mcpKeys {
			fmt.Fprintf(&b, "crm_mcp_tool_calls_total{tool=\"%s\",status=\"%s\"} %d\n", escapePromLabel(k.tool), escapePromLabel(k.status), r.mcpCount[k].Load())
		}
		b.WriteString("# HELP crm_mcp_tool_call_duration_microseconds_total Total MCP tool call duration in microseconds.\n# TYPE crm_mcp_tool_call_duration_microseconds_total counter\n")
		for _, k := range mcpKeys {
			fmt.Fprintf(&b, "crm_mcp_tool_call_duration_microseconds_total{tool=\"%s\",status=\"%s\"} %d\n", escapePromLabel(k.tool), escapePromLabel(k.status), r.mcpSum[k].Load())
		}
	}
	r.mu.Unlock()

	_, _ = w.Write([]byte(b.String()))
}

func escapePromLabel(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

func writeGauge(b *strings.Builder, name, help string, v float64) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s gauge\n%s %.0f\n", name, help, name, name, v)
}

func writeCounter(b *strings.Builder, name, help string, v uint64) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s counter\n%s %d\n", name, help, name, name, v)
}

func normalizeHTTPMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	default:
		return "OTHER"
	}
}
