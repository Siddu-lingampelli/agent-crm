package httpserver

import (
	"os"
	"strings"
	"testing"
)

// TestCredentialThrottleBoundsRevealAttempts pins the throttle that API-key
// reveal and rotate now share with password change. Revealing a key returns a
// bearer credential, so an attacker holding a valid session must not be able to
// grind the path; before this, those handlers had no rate limit at all.
func TestCredentialThrottleBoundsRevealAttempts(t *testing.T) {
	throttle := newLoginThrottle()

	// The burst is 5, so the first few attempts pass and the limiter then blocks.
	allowed := 0
	for i := 0; i < 12; i++ {
		if throttle.allow("attacker@example.com", "203.0.113.7") {
			allowed++
		}
	}
	if allowed > 5 {
		t.Fatalf("throttle allowed %d attempts, want at most the burst of 5", allowed)
	}
	if allowed == 0 {
		t.Fatal("throttle blocked every attempt; a burst allowance is expected so normal use is unaffected")
	}
}

// TestCredentialThrottleIsPerIdentity confirms the limiter is not a single
// process-wide bucket: the original design doubled as a self-DoS where one
// attacker could lock every legitimate user out, so separate identities must not
// exhaust each other.
func TestCredentialThrottleIsPerIdentity(t *testing.T) {
	throttle := newLoginThrottle()

	// Exhaust one identity.
	for i := 0; i < 10; i++ {
		throttle.allow("busy@example.com", "198.51.100.1")
	}
	if throttle.allow("busy@example.com", "198.51.100.1") {
		t.Fatal("exhausted identity was allowed again")
	}

	// A different identity from a different peer still works.
	if !throttle.allow("quiet@example.com", "198.51.100.2") {
		t.Fatal("a distinct identity was blocked by another identity's exhaustion")
	}
}

// TestCredentialReturningHandlersAreThrottled guards the wiring. The unit tests
// above exercise the throttle on its own and would still pass if the handlers
// stopped calling it, so assert the call sites exist in the source.
func TestCredentialReturningHandlersAreThrottled(t *testing.T) {
	src, err := os.ReadFile("agent_handlers.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	body := string(src)
	if got := strings.Count(body, "h.throttle.allow("); got < 2 {
		t.Fatalf("found %d throttled credential-returning handlers, want at least 2 (reveal and rotate)", got)
	}
	if !strings.Contains(body, "throttle: newLoginThrottle()") {
		t.Fatal("AgentHandler no longer constructs a throttle; reveal and rotate would run unthrottled")
	}
}
