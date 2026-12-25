package startup

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/plans"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/exporter/internal/constants"
	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
	"github.com/telark/telark/services/exporter/internal/startup"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

const (
	verbList   = "list"
	listSuffix = "List"
)

var planMD = v1alpha1.ProtectionPlanMetadata

func installPlans(t *testing.T, phases map[string]string) *dynamicfake.FakeDynamicClient {
	t.Helper()
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{gvrOf(planMD): planMD.Kind + listSuffix})
	for name, phase := range phases {
		obj := &unstructured.Unstructured{Object: map[string]any{
			constants.FieldStatus: map[string]any{constants.FieldPhase: phase},
		}}
		obj.SetAPIVersion(planMD.BaseGroup + "/" + planMD.Version)
		obj.SetKind(planMD.Kind)
		obj.SetName(name)
		obj.SetNamespace(planMD.Namespace)
		mustCreate(t, client, gvrOf(planMD), planMD.Namespace, obj)
	}
	k8sclient.SetDynamicClient(client)
	t.Cleanup(func() { k8sclient.SetDynamicClient(nil) })
	return client
}

// No default: an empty, missing or mistyped value stops the exporter and names the variable and the value.
func TestFeatureFlagsFromTheEnvironment(t *testing.T) {
	flags := []struct {
		env  string
		load func() error
		get  func() bool
	}{
		{constants.ProtectionPlansEnabledEnv, envmanager.InitProtectionPlansEnabled, envmanager.ProtectionPlansEnabled},
		{constants.RBACEnabledEnv, envmanager.InitRBACEnabled, envmanager.RBACEnabled},
	}
	cases := []struct {
		value string
		want  bool
		fails string
	}{
		{" true ", true, constants.EmptyString},
		{"false", false, constants.EmptyString},
		{constants.EmptyString, false, `%s must be true or false, not ""`},
		{"yes", false, `%s must be true or false, not "yes"`},
	}
	for _, flag := range flags {
		for _, c := range cases {
			t.Run(flag.env+"="+c.value, func(t *testing.T) {
				t.Setenv(flag.env, c.value)
				err := flag.load()
				if c.fails != constants.EmptyString {
					if want := fmt.Sprintf(c.fails, flag.env); err == nil || err.Error() != want {
						t.Fatalf("err = %v, want %q", err, want)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if got := flag.get(); got != c.want {
					t.Fatalf("enabled = %v, want %v", got, c.want)
				}
			})
		}
	}
}

// Plans off: no plan or only finished ones lets the exporter start.
func TestRefuseLivePlansStartsWithoutLivePlans(t *testing.T) {
	for name, phases := range map[string]map[string]string{
		"none":     nil,
		"finished": {"done": plans.PhaseTerminated, "stopped": plans.PhaseCanceled, "broken": plans.PhaseFailed, "new": plans.PhaseDraft},
	} {
		t.Run(name, func(t *testing.T) {
			installPlans(t, phases)
			if err := startup.RefuseLivePlans(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Plans off with a live plan would orphan its policies: the start stops, naming each live plan and its phase.
func TestRefuseLivePlansNamesLivePlans(t *testing.T) {
	installPlans(t, map[string]string{"freeze": plans.PhaseActive, "done": plans.PhaseTerminated})
	want := "[startup] protection plans are off, but these plans are live: freeze (active); " +
		"end them first, or set features.protectionPlans.enabled=true"
	if err := startup.RefuseLivePlans(); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}

	installPlans(t, map[string]string{"a": plans.PhasePendingApproval, "b": plans.PhaseScheduled})
	err := startup.RefuseLivePlans()
	for _, part := range []string{"a (pending_approval)", "b (scheduled)"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("err = %v, want it to name %q", err, part)
		}
	}
}

// Only the API server's NotFound means the kind is not served; any other failure stops the start.
func TestRefuseLivePlansWhenTheListFails(t *testing.T) {
	notServed := installPlans(t, nil)
	failOn(notServed, verbList, planMD.Plural, k8serrors.NewNotFound(gvrOf(planMD).GroupResource(), constants.EmptyString))
	if err := startup.RefuseLivePlans(); err != nil {
		t.Fatalf("not served: err = %v, want nil", err)
	}

	down := installPlans(t, nil)
	cause := errors.New("api down")
	failOn(down, verbList, planMD.Plural, cause)
	if err := startup.RefuseLivePlans(); !errors.Is(err, cause) {
		t.Fatalf("api down: err = %v, want it to wrap %v", err, cause)
	}

	forbidden := installPlans(t, nil)
	failOn(forbidden, verbList, planMD.Plural, k8serrors.NewForbidden(gvrOf(planMD).GroupResource(), constants.EmptyString, cause))
	if err := startup.RefuseLivePlans(); err == nil {
		t.Fatal("forbidden: err = nil, want a refusal")
	}
}
