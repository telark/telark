package informers

import (
	"context"
	"testing"
	"time"

	metadata "github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/services/exporter/internal/informers"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8scache "k8s.io/client-go/tools/cache"
)

// Two applications live in the watched namespace; a third sits outside it.
const wantNamespacedApps = 2

func application(name string, namespace string) *unstructured.Unstructured {
	md := metadata.ApplicationMetadata
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": md.GetAPIVersion(),
		"kind":       md.Kind,
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"spec":       map[string]any{"name": name},
	}}
}

// Wired against a fake apiserver: once synced, the store lists the CRs of the
// exporter's namespace only, sorted by name like a LIST. The objects go in
// through the resource client because the fake would otherwise guess the
// plural from the kind and miss the irregular one the CRD uses.
func TestRunApplicationsServesTheStoreOnceSynced(t *testing.T) {
	md := metadata.ApplicationMetadata
	gvr := schema.GroupVersionResource{Group: md.BaseGroup, Version: md.Version, Resource: md.Plural}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
		runtime.NewScheme(), map[schema.GroupVersionResource]string{gvr: md.Kind + "List"},
	)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	t.Cleanup(func() { informers.Use(nil, nil) })
	for _, app := range []*unstructured.Unstructured{
		application("beta", md.Namespace), application("alpha", md.Namespace), application("other", "elsewhere"),
	} {
		if _, err := dyn.Resource(gvr).Namespace(app.GetNamespace()).Create(ctx, app, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	informers.RunApplications(ctx, dyn, nil)

	if !informers.ApplicationsSynced() {
		t.Fatal("informer did not sync against the fake client")
	}
	list, ok := informers.ListApplications()
	if !ok {
		t.Fatal("synced store not served")
	}
	if len(list.Items) != wantNamespacedApps {
		t.Fatalf("items = %d, want the %d from the namespace", len(list.Items), wantNamespacedApps)
	}
	if list.Items[0].GetName() != "alpha" || list.Items[1].GetName() != "beta" {
		t.Errorf("order = %s, %s, want alpha, beta", list.Items[0].GetName(), list.Items[1].GetName())
	}
}

// Discovery patches status and kubectl writes specs past this service: each write
// the watch sees reports a change, and the records listed at start report none.
func TestRunApplicationsReportsEachWriteAfterTheSync(t *testing.T) {
	md := metadata.ApplicationMetadata
	gvr := schema.GroupVersionResource{Group: md.BaseGroup, Version: md.Version, Resource: md.Plural}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
		runtime.NewScheme(), map[schema.GroupVersionResource]string{gvr: md.Kind + "List"},
	)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	t.Cleanup(func() { informers.Use(nil, nil) })
	apps := dyn.Resource(gvr).Namespace(md.Namespace)
	if _, err := apps.Create(ctx, application("listed", md.Namespace), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	changes := make(chan struct{}, wantNamespacedApps)

	informers.RunApplications(ctx, dyn, func() { changes <- struct{}{} })

	written := application("written", md.Namespace)
	writes := map[string]func() error{
		"create": func() error {
			_, err := apps.Create(ctx, written, metav1.CreateOptions{})
			return err
		},
		"status patch": func() error {
			written.Object["status"] = map[string]any{"rollbacks": []any{}}
			_, err := apps.UpdateStatus(ctx, written, metav1.UpdateOptions{})
			return err
		},
		"delete": func() error { return apps.Delete(ctx, written.GetName(), metav1.DeleteOptions{}) },
	}
	for _, name := range []string{"create", "status patch", "delete"} {
		if err := writes[name](); err != nil {
			t.Fatal(err)
		}
		select {
		case <-changes:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: no change reported", name)
		}
	}
	select {
	case <-changes:
		t.Error("a record listed at start, or one write twice, reported a change")
	default:
	}
}

func TestListApplicationsBeforeSync(t *testing.T) {
	t.Cleanup(func() { informers.Use(nil, nil) })
	informers.Use(k8scache.NewStore(k8scache.MetaNamespaceKeyFunc), func() bool { return false })
	if _, ok := informers.ListApplications(); ok || informers.ApplicationsSynced() {
		t.Error("an unsynced store was served")
	}
	informers.Use(nil, nil)
	if _, ok := informers.ListApplications(); ok {
		t.Error("a missing store was served")
	}
}
