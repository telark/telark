package policies_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	policiesv1 "github.com/kyverno/api/api/policies.kyverno.io/v1"
	"github.com/telark/telark/services/discovery/internal/constants"
	protpolicies "github.com/telark/telark/services/discovery/internal/core/plans/protection/policies"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	discoveryfake "k8s.io/client-go/discovery/fake"
	k8stesting "k8s.io/client-go/testing"
)

func kyvernoServing(resources ...string) *metav1.APIResourceList {
	list := &metav1.APIResourceList{GroupVersion: policiesv1.GroupVersion.String()}
	for _, name := range resources {
		list.APIResources = append(list.APIResources, metav1.APIResource{Name: name})
	}
	return list
}

func TestPresenceAnswers(t *testing.T) {
	failing := &k8stesting.Fake{Resources: []*metav1.APIResourceList{kyvernoServing("namespacedvalidatingpolicies")}}
	failing.PrependReactor("get", "resource", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("connection refused")
	})
	cases := map[string]struct {
		fake *k8stesting.Fake
		want bool
	}{
		"no kyverno group":              {&k8stesting.Fake{}, false},
		"group without the policy kind": {&k8stesting.Fake{Resources: []*metav1.APIResourceList{kyvernoServing("validatingpolicies")}}, false},
		"policy kind served": {
			&k8stesting.Fake{Resources: []*metav1.APIResourceList{kyvernoServing("validatingpolicies", "namespacedvalidatingpolicies")}},
			true,
		},
		"discovery fails first": {failing, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			presence := protpolicies.NewPresence(&discoveryfake.FakeDiscovery{Fake: tc.fake})
			testutil.Equal(t, "available", presence.Available(), tc.want)
		})
	}
}

func TestNilPresenceEnforces(t *testing.T) {
	var presence *protpolicies.Presence
	testutil.Equal(t, "available", presence.Available(), true)
}

// Installing Kyverno turns enforcement on at the next recheck, and a failing recheck keeps it.
func TestPresenceRechecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := &k8stesting.Fake{}
		presence := protpolicies.NewPresence(&discoveryfake.FakeDiscovery{Fake: fake})
		testutil.Equal(t, "before install", presence.Available(), false)

		fake.Resources = []*metav1.APIResourceList{kyvernoServing("namespacedvalidatingpolicies")}
		testutil.Equal(t, "cached", presence.Available(), false)
		time.Sleep(constants.KyvernoPresenceRecheck)
		testutil.Equal(t, "after recheck", presence.Available(), true)

		fake.Resources = nil
		fake.PrependReactor("get", "resource", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("connection refused")
		})
		time.Sleep(constants.KyvernoPresenceRecheck)
		testutil.Equal(t, "flaky recheck", presence.Available(), true)
	})
}
