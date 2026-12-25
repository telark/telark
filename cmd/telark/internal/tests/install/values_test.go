package install

import (
	"strings"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	releasev1 "helm.sh/helm/v4/pkg/release/v1"
	"helm.sh/helm/v4/pkg/storage/driver"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func storedRelease(t *testing.T, cluster *testutil.FakeCluster, name string) (*driver.Secrets, *releasev1.Release) {
	t.Helper()
	client, err := kubernetes.NewForConfig(&rest.Config{Host: cluster.URL})
	if err != nil {
		t.Fatal(err)
	}
	releases := driver.NewSecrets(client.CoreV1().Secrets(namespace))
	stored, err := releases.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	release, ok := stored.(*releasev1.Release)
	if !ok {
		t.Fatalf("the stored release is a %T", stored)
	}
	return releases, release
}

// An upgrade that turns Ollama on asks the nodes for its room, as install and insights enable do; one that keeps it on doesn't.
func TestUpgradeThatTurnsTheRuntimeOnAsksForRoom(t *testing.T) {
	cases := map[string]struct {
		install []string
		room    bool
	}{
		"a release without the runtime": {room: true},
		"a release that runs it":        {install: []string{setFlag, "ollama.enabled=true"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous, c.install...)
			result := upgrade(t, kubeconfig, current, setFlag, "ollama.enabled=true")
			testutil.Equal(t, codeLabel, result.Code, passed)
			testutil.Equal(t, "node capacity line", strings.Contains(result.Stdout, runtimeRoom), c.room)
			value, _ := runtimeSwitch(t, cluster, secondRelease, keyOllama, keyEnabled)
			testutil.Equal(t, "ollama.enabled", value, any(true))
		})
	}
}

// Helm deletes a null from the values it merges the stored ones into, so the server dry run must not take it from the upgrade.
func TestUpgradeDropsAStoredValueSetToNull(t *testing.T) {
	cluster, kubeconfig := released(t, previous, setFlag, extraEnabled)
	result := upgrade(t, kubeconfig, current, setFlag, "extra.enabled=null")
	testutil.Equal(t, codeLabel, result.Code, passed)
	_, held := runtimeSwitch(t, cluster, secondRelease, "extra", keyEnabled)
	testutil.Equal(t, "stores extra.enabled", held, false)
}
