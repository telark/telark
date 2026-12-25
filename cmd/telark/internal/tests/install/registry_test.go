package install

import (
	"encoding/json"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	registryOn      = "services.registry.enabled=true"
	registryPolicy  = "telark-registry-reader"
	networkPolicies = "networkpolicies"
	apiServerPort   = 8443
	secondPort      = 6443
)

// Two addresses and two ports cover the IPv6 brackets and every address-port pair; a nil port is one without a number.
func apiServerSlice(ports ...*int32) runtime.Object {
	slice := &discoveryv1.EndpointSlice{
		ObjectMeta: metav1.ObjectMeta{Name: "kubernetes", Namespace: "default"},
		Endpoints:  []discoveryv1.Endpoint{{Addresses: []string{"192.168.49.2"}}, {Addresses: []string{"fd00::5"}}},
	}
	for _, port := range ports {
		slice.Ports = append(slice.Ports, discoveryv1.EndpointPort{Port: port})
	}
	return slice
}

func portOf(number int32) *int32 {
	return &number
}

func TestRegistryReaderEgressFollowsTheAPIServerEndpoints(t *testing.T) {
	for name, c := range map[string]struct {
		args   []string
		egress string
	}{
		"looked up": {egress: `[{"ports":[{"port":8443,"protocol":"TCP"}],"to":[{"ipBlock":{"cidr":"192.168.49.2/32"}}]},` +
			`{"ports":[{"port":6443,"protocol":"TCP"}],"to":[{"ipBlock":{"cidr":"192.168.49.2/32"}}]},` +
			`{"ports":[{"port":8443,"protocol":"TCP"}],"to":[{"ipBlock":{"cidr":"fd00::5/128"}}]},` +
			`{"ports":[{"port":6443,"protocol":"TCP"}],"to":[{"ipBlock":{"cidr":"fd00::5/128"}}]}]`},
		"override wins": {
			args:   []string{setFlag, "services.registry.apiServerEndpoints={[2001:db8::1]:6443}"},
			egress: `[{"ports":[{"port":6443,"protocol":"TCP"}],"to":[{"ipBlock":{"cidr":"2001:db8::1/128"}}]}]`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := start(t, apiServerSlice(portOf(apiServerPort), portOf(secondPort)))
			result := install(t, kubeconfig, previous, append([]string{setFlag, registryOn}, c.args...)...)
			testutil.Equal(t, codeLabel, result.Code, passed)
			policy := cluster.Find(networkPolicies, registryPolicy)
			if policy == nil {
				t.Fatal("no registry reader policy")
			}
			egress, err := json.Marshal(policy["spec"].(map[string]any)["egress"])
			if err != nil {
				t.Fatal(err)
			}
			testutil.Equal(t, "egress", string(egress), c.egress)
		})
	}
}

func TestRegistryReaderRefusesARenderWithoutTheAPIServerEndpoints(t *testing.T) {
	for name, c := range map[string]struct {
		objects []runtime.Object
		message string
	}{
		"no slice": {message: "set services.registry.apiServerEndpoints to its address:port pairs"},
		"port without one": {
			objects: []runtime.Object{apiServerSlice(nil)},
			message: "API server endpoint 192.168.49.2:<nil> has no port between 1 and 65535",
		},
	} {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := start(t, c.objects...)
			result := install(t, kubeconfig, previous, setFlag, registryOn)
			testutil.Contains(t, stderrLabel, result.Stderr, c.message)
			testutil.Equal(t, codeLabel, result.Code, failed)
			testutil.Equal(t, "policy", cluster.Find(networkPolicies, registryPolicy) == nil, true)
		})
	}
}
