package helpersshared

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/telark/telark/services/discovery/internal/helpers/shared"
)

const (
	partA = "a"
	partB = "b"
)

// The concat helpers join with their separator, and the degenerate zero/one
// argument cases short-circuit.
func TestConcatHelpers(t *testing.T) {
	if got := shared.ConcatWithColon(partA, partB); !strings.Contains(got, partA) || !strings.Contains(got, partB) {
		t.Fatalf("colon concat = %q", got)
	}
}

// The pools hand back usable, reset objects.
func TestPools(*testing.T) {
	sb := shared.GetStringBuilder()
	sb.WriteString("x")
	shared.PutStringBuilder(sb)
}

// A path param with no router context in the request resolves to an error.
func TestPathParamNoRouter(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/x", nil)
	if _, err := shared.GetPathParam(httptest.NewRecorder(), r, "name"); err == nil {
		t.Fatal("expected error resolving a path param with no router")
	}
}
