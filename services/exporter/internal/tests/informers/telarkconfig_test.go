package informers

import (
	"context"
	"testing"

	metadata "github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/informers"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

const pinnedAccount = "u-1"

func telarkConfig(name string) *unstructured.Unstructured {
	md := metadata.TelarkConfigMetadata
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": md.GetAPIVersion(),
		"kind":       md.Kind,
		"metadata":   map[string]any{"name": name, "namespace": md.Namespace},
		"status":     map[string]any{"bootstrap": map[string]any{"userID": pinnedAccount}},
	}}
}

func telarkConfigClient(t *testing.T, names ...string) *dynamicfake.FakeDynamicClient {
	t.Helper()
	md := metadata.TelarkConfigMetadata
	gvr := schema.GroupVersionResource{Group: md.BaseGroup, Version: md.Version, Resource: md.Plural}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
		runtime.NewScheme(), map[schema.GroupVersionResource]string{gvr: md.Kind + "List"},
	)
	for _, name := range names {
		if _, err := dyn.Resource(gvr).Namespace(md.Namespace).Create(t.Context(), telarkConfig(name), metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	return dyn
}

// The bootstrap checks read the one TelarkConfig from the mirror: it is served with its status once the informer
// synced, never before, and a namespace that holds only another object is a miss (the caller then asks the apiserver).
func TestRunTelarkConfigServesTheConfig(t *testing.T) {
	for name, c := range map[string]struct {
		stored string
		served bool
	}{
		"the config":     {constants.TelarkConfigResourceName, true},
		"another object": {"other", false},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			t.Cleanup(func() { informers.UseTelarkConfig(nil, nil) })
			if _, found := informers.GetTelarkConfig(); found || informers.TelarkConfigSynced() {
				t.Fatal("nothing must be served before the informer synced")
			}

			informers.RunTelarkConfig(ctx, telarkConfigClient(t, c.stored))

			if !informers.TelarkConfigSynced() {
				t.Fatal("informer did not sync")
			}
			checkServed(t, c.served)
		})
	}
}

func checkServed(t *testing.T, served bool) {
	t.Helper()
	config, found := informers.GetTelarkConfig()
	if found != served {
		t.Fatalf("served = %v, want %v", found, served)
	}
	if !found {
		return
	}
	if pinned, _, _ := unstructured.NestedString(config.Object, "status", "bootstrap", "userID"); pinned != pinnedAccount {
		t.Errorf("mirrored pin = %q, want %q", pinned, pinnedAccount)
	}
}

// Start runs the mirror on the process's client, and off cluster without one it never starts: reads keep asking the
// apiserver.
func TestStartTelarkConfigNeedsAClient(t *testing.T) {
	t.Setenv(envKubernetesServiceHost, constants.EmptyString)
	t.Cleanup(func() {
		k8sclient.SetDynamicClient(nil)
		informers.UseTelarkConfig(nil, nil)
	})
	k8sclient.SetDynamicClient(nil)
	informers.StartTelarkConfig(t.Context())
	if _, found := informers.GetTelarkConfig(); found || informers.TelarkConfigSynced() {
		t.Fatal("nothing must be served when the informer could not start")
	}

	k8sclient.SetDynamicClient(telarkConfigClient(t, constants.TelarkConfigResourceName))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	informers.StartTelarkConfig(ctx)
	if _, found := informers.GetTelarkConfig(); !found {
		t.Fatal("the config must be served once the informer started on the client")
	}
}
