package clients

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/telark/telark/internal/api/connectivity"
	"github.com/telark/telark/services/discovery/internal/circuitbreaker"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/constants"
)

const (
	failuresPastThreshold = constants.CircuitBreakerRestFailureThreshold * 4
	testApp               = "app"
)

func resetExporter(t *testing.T) {
	t.Helper()
	circuitbreaker.GetManager().Reset(circuitbreaker.DependencyExporter)
	t.Cleanup(func() {
		circuitbreaker.GetManager().Reset(circuitbreaker.DependencyExporter)
	})
}

func exporterStatus(t *testing.T, status int) *int {
	t.Helper()
	return exporterAnswers(t, status, fmt.Sprintf(`{"status":%d,"operation":"Error","message":"x"}`, status))
}

func patchApp() error {
	return clients.NewExporterClient().PatchApplicationByNameOrError(testApp, map[string]any{})
}

func openCircuit(t *testing.T) {
	t.Helper()
	exporterStatus(t, http.StatusInternalServerError)
	for range constants.CircuitBreakerRestFailureThreshold {
		_ = patchApp()
	}
	if state := exporterState(); state != circuitbreaker.StateOpen {
		t.Fatalf("state = %v, want Open", state)
	}
}

func exporterState() circuitbreaker.State {
	return circuitbreaker.GetManager().GetState(circuitbreaker.DependencyExporter)
}

// A routine 404 repeated well past the failure threshold must never open the
// circuit: a breaker that trips on them would self-inflict an outage.
func TestRoutineStatusesDoNotOpenCircuit(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusBadRequest, http.StatusConflict} {
		resetExporter(t)
		calls := exporterStatus(t, status)
		for range failuresPastThreshold {
			if patchApp() == nil {
				t.Fatalf("status %d: caller lost the error", status)
			}
		}
		if *calls != failuresPastThreshold {
			t.Fatalf("status %d: calls = %d, want %d", status, *calls, failuresPastThreshold)
		}
		if state := exporterState(); state != circuitbreaker.StateClosed {
			t.Fatalf("status %d opened the circuit (state=%v)", status, state)
		}
	}
}

// 500 is what rest-pkg synthesizes for transport and connectivity-gate
// failures, so it is the one status that must trip the breaker.
func TestServerErrorOpensCircuitAndSkipsIO(t *testing.T) {
	resetExporter(t)
	openCircuit(t)
	calls := exporterStatus(t, http.StatusOK)
	if err := patchApp(); !circuitbreaker.IsOpen(err) {
		t.Fatalf("err = %v, want an open-circuit error", err)
	}
	if *calls != constants.DefaultInitValue {
		t.Fatalf("open circuit still performed %d call(s)", *calls)
	}
}

// The gate error carries no sentinel, so only its rest-pkg prefix makes it count; an opaque error never does.
func TestConnectivityGateErrorCounts(t *testing.T) {
	resetExporter(t)
	exporterStatus(t, http.StatusNotFound)
	for range failuresPastThreshold {
		if _, err := clients.NewExporterClient().GetApplicationByName(testApp); err == nil {
			t.Fatal("a 404 read lost its error")
		}
	}
	if state := exporterState(); state != circuitbreaker.StateClosed {
		t.Fatalf("opaque errors opened the circuit (state=%v)", state)
	}
	connectivity.SetGlobal(connectivity.New(nil))
	t.Cleanup(func() { connectivity.SetGlobal(nil) })
	for range constants.CircuitBreakerRestFailureThreshold {
		_, _ = clients.NewExporterClient().GetApplicationByName(testApp)
	}
	if state := exporterState(); state != circuitbreaker.StateOpen {
		t.Fatalf("connectivity gate failures left the circuit %v, want Open", state)
	}
}

// An open circuit makes every retry a guaranteed instant failure, so the loop
// must abort on the first attempt instead of sleeping through all of them.
func TestCreateSnapshotStopsRetryingWhenOpen(t *testing.T) {
	resetExporter(t)
	openCircuit(t)

	start := time.Now()
	path, err := clients.NewSnapshotClient().CreateSnapshotAndReturnPath("id", "scope", "ns", constants.DefaultAddValue, nil)
	elapsed := time.Since(start)

	if !circuitbreaker.IsOpen(err) {
		t.Fatalf("err = %v, want an open-circuit error", err)
	}
	if path != constants.EmptyString {
		t.Fatalf("path = %q, want empty", path)
	}
	if elapsed > time.Second {
		t.Fatalf("retry loop burned %v, want a single immediate attempt", elapsed)
	}
}
