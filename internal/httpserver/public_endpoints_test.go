package httpserver

import (
	"net/http/httptest"
	"testing"
)

// TestClientIPIgnoresForwardedHeader is the regression test for the tracking
// endpoints trusting X-Forwarded-For. Both /t/o/{token} and /t/c/{token} are
// unauthenticated, so honouring the header let any caller dictate the IP that
// was persisted on email events.
func TestClientIPIgnoresForwardedHeader(t *testing.T) {
	for _, forged := range []string{"203.0.113.7", "10.0.0.1", "1.2.3.4, 5.6.7.8"} {
		req := httptest.NewRequest("GET", "/t/o/some-token", nil)
		req.Header.Set("X-Forwarded-For", forged)
		req.RemoteAddr = "198.51.100.23:54321"

		got := clientIP(req)
		if got == "203.0.113.7" || got == "10.0.0.1" || got == "1.2.3.4" {
			t.Fatalf("clientIP honoured the forged X-Forwarded-For %q and returned %q; want the socket peer 198.51.100.23", forged, got)
		}
		if got != "198.51.100.23" {
			t.Fatalf("clientIP = %q, want the socket peer 198.51.100.23", got)
		}
	}
}

// TestClientIPFallsBackToRemoteAddr confirms the ordinary path still works.
func TestClientIPFallsBackToRemoteAddr(t *testing.T) {
	for _, tc := range []struct{ remote, want string }{
		{"192.0.2.9:1234", "192.0.2.9"},
		{"[2001:db8::1]:443", "2001:db8::1"},
		{"192.0.2.10", "192.0.2.10"},
	} {
		req := httptest.NewRequest("GET", "/t/o/some-token", nil)
		req.RemoteAddr = tc.remote
		if got := clientIP(req); got != tc.want {
			t.Fatalf("clientIP(%q) = %q, want %q", tc.remote, got, tc.want)
		}
	}
}
