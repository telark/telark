package group

import (
	"context"
	"sync"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/internal/kcore/resilience"
	"github.com/telark/telark/internal/kcore/resources/core"
	"github.com/telark/telark/internal/kcore/shared"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

type ResourceRef struct {
	Namespace string            `json:"namespace"`
	Kind      string            `json:"kind"`
	Name      string            `json:"name"`
	Labels    map[string]string `json:"labels,omitempty"`
	Owners    []OwnerRef        `json:"owners,omitempty"`
	// ConfigMaps and Secrets a workload reads; empty for other kinds.
	ConfigMapRefs []string `json:"configMapRefs,omitempty"`
	SecretRefs    []string `json:"secretRefs,omitempty"`
}

type OwnerRef struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func ListAllResourcesInNamespaces(namespaces []string) ([]ResourceRef, error) {
	dyn, err := k8sclient.InitDynamicClient()
	if err != nil {
		return nil, err
	}
	namespaces, err = namespacesOrAll(namespaces)
	if err != nil {
		return nil, err
	}
	ctx, cancel := resilience.ContextWithTimeoutCause(constants.GroupSearchTimeout)
	defer cancel()
	return listAllInNamespaces(ctx, dyn, namespaces, shared.AppGVRs()), nil
}

type listJobState struct {
	sem chan struct{}
	wg  sync.WaitGroup
	mu  sync.Mutex
	out []ResourceRef
}

func listAllInNamespaces(
	ctx context.Context,
	dyn dynamic.Interface,
	namespaces []string,
	gvrs []schema.GroupVersionResource,
) []ResourceRef {
	state := &listJobState{sem: make(chan struct{}, constants.GroupSearchMaxConcurrent)}
	opts := k8smetav1.ListOptions{}
	for _, ns := range namespaces {
		for _, gvr := range gvrs {
			state.wg.Add(constants.WorkerPoolAddCount)
			go runListJob(ctx, dyn, ns, gvr, opts, state)
		}
	}
	state.wg.Wait()
	return state.out
}

func runListJob(
	ctx context.Context,
	dyn dynamic.Interface,
	ns string,
	gvr schema.GroupVersionResource,
	opts k8smetav1.ListOptions,
	state *listJobState,
) {
	defer state.wg.Done()
	if !acquireListSlot(ctx, state.sem) {
		return
	}
	defer func() { <-state.sem }()
	refs := listOneGVRInNamespace(ctx, dyn, ns, gvr, opts)
	if len(refs) == constants.EmptySliceLength {
		return
	}
	state.mu.Lock()
	state.out = append(state.out, refs...)
	state.mu.Unlock()
}

func acquireListSlot(ctx context.Context, sem chan struct{}) bool {
	select {
	case sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func listOneGVRInNamespace(
	ctx context.Context,
	dyn dynamic.Interface,
	ns string,
	gvr schema.GroupVersionResource,
	opts k8smetav1.ListOptions,
) []ResourceRef {
	list, err := dyn.Resource(gvr).Namespace(ns).List(ctx, opts)
	if err != nil {
		return nil
	}
	kind := shared.ResourceKind(gvr.Resource)
	refs := make([]ResourceRef, constants.EmptySliceLength, len(list.Items))
	for i := range list.Items {
		refs = append(refs, toRef(&list.Items[i], ns, kind))
	}
	return refs
}

func namespacesOrAll(namespaces []string) ([]string, error) {
	if len(namespaces) > constants.EmptySliceLength {
		return namespaces, nil
	}
	nsList, err := core.GetAllNamespaces()
	if err != nil {
		return nil, err
	}
	names := make([]string, constants.EmptySliceLength, len(nsList))
	for i := range nsList {
		names = append(names, nsList[i].Name)
	}
	return names, nil
}

func toRef(u *unstructured.Unstructured, namespace, kind string) ResourceRef {
	cms, secs := WorkloadConfigRefs(u)
	return ResourceRef{
		Namespace: namespace, Kind: kind, Name: u.GetName(), Labels: u.GetLabels(), Owners: OwnersOf(u),
		ConfigMapRefs: cms, SecretRefs: secs,
	}
}

// OwnersOf keeps the owner kinds and names so derivation can follow them.
func OwnersOf(u *unstructured.Unstructured) []OwnerRef {
	refs := u.GetOwnerReferences()
	if len(refs) == constants.EmptySliceLength {
		return nil
	}
	out := make([]OwnerRef, constants.EmptySliceLength, len(refs))
	for i := range refs {
		out = append(out, OwnerRef{Kind: refs[i].Kind, Name: refs[i].Name})
	}
	return out
}
