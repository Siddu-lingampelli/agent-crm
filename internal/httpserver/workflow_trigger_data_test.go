package httpserver

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"crm.local/internal/jsonutil"
)

// TestWorkflowTriggerDataLimitBoundsPayload is the regression test for the
// stored trigger payload. The map is persisted verbatim on the execution row, so
// without a bound tighter than the 8 MiB general body limit a single request
// could store megabytes of arbitrary JSON per execution and repeat it.
func TestWorkflowTriggerDataLimitBoundsPayload(t *testing.T) {
	if workflowTriggerDataLimit <= 0 || workflowTriggerDataLimit > jsonutil.MaxBodyBytes {
		t.Fatalf("workflowTriggerDataLimit = %d, want a positive value below the %d-byte body backstop",
			workflowTriggerDataLimit, jsonutil.MaxBodyBytes)
	}

	// A payload comfortably over the 64 KiB trigger limit must be rejected.
	big := []byte(`{"blob":"` + strings.Repeat("a", int(workflowTriggerDataLimit)+4096) + `"}`)
	var out map[string]any
	req := httptest.NewRequest("POST", "/api/v1/workflows/wf-1/execute", bytes.NewReader(big))
	if err := jsonutil.Decode(req, workflowTriggerDataLimit, &out); !errors.Is(err, jsonutil.ErrTooLarge) {
		t.Fatalf("oversized trigger payload: err = %v, want ErrTooLarge", err)
	}

	// A normal payload must still decode, so this is a bound rather than a block.
	req = httptest.NewRequest("POST", "/api/v1/workflows/wf-1/execute",
		bytes.NewReader([]byte(`{"record_id":"c1","source":"api"}`)))
	out = nil
	if err := jsonutil.Decode(req, workflowTriggerDataLimit, &out); err != nil {
		t.Fatalf("normal trigger payload rejected: %v", err)
	}
	if out["record_id"] != "c1" {
		t.Fatalf("decoded trigger = %v, want the supplied fields preserved", out)
	}
}
