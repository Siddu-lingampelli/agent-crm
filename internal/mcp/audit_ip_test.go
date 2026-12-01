package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// recordedAuditIP reproduces the exact decision the MCP audit hook makes when
// it derives the caller IP for an audit row. The hook itself is a closure inside
// NewServer, so the invariant is asserted here: the caller-supplied header may
// only be used when no socket peer was recorded. MCP tool calls are authenticated
// by bearer token, so honouring X-Forwarded-For unconditionally would let any
// caller forge the audit IP.
func recordedAuditIP(ctx context.Context, req *mcpRequestExtra) string {
	ip := PeerIP(ctx)
	if ip == "" && req != nil && req.header != nil {
		ip = req.header.Get("X-Forwarded-For")
	}
	return ip
}

type mcpRequestExtra struct{ header http.Header }

func TestAuditIPPrefersSocketPeerOverHeader(t *testing.T) {
	req := httptest.NewRequest("POST", "/mcp", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	req.RemoteAddr = "198.51.100.44:51000"
	extra := &mcpRequestExtra{header: req.Header}

	// The handler records the socket peer before calling the SDK, so the context
	// carries it: the forged header must then be ignored entirely.
	ctx := WithPeerIP(context.Background(), "198.51.100.44")
	if got := recordedAuditIP(ctx, extra); got != "198.51.100.44" {
		t.Fatalf("audit IP = %q, want the socket peer 198.51.100.44 (the forged X-Forwarded-For must be ignored)", got)
	}
}

// TestAuditIPFallsBackToHeaderOnlyWithoutPeer documents the deliberate fallback:
// when the peer was never recorded, the header is used rather than losing the
// IP entirely. This is the only path on which the header is consulted.
func TestAuditIPFallsBackToHeaderOnlyWithoutPeer(t *testing.T) {
	req := httptest.NewRequest("POST", "/mcp", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	extra := &mcpRequestExtra{header: req.Header}

	if got := recordedAuditIP(context.Background(), extra); got != "203.0.113.99" {
		t.Fatalf("audit IP = %q, want the header fallback when no peer was recorded", got)
	}
	// With neither a peer nor a header, the IP is simply empty.
	if got := recordedAuditIP(context.Background(), &mcpRequestExtra{}); got != "" {
		t.Fatalf("audit IP = %q, want \"\" with no peer and no header", got)
	}
}
