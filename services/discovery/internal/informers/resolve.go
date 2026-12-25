package informers

import (
	"context"
	"reflect"
	"slices"

	applicationmodel "github.com/telark/telark/internal/api/resources/application"
	kcoregroup "github.com/telark/telark/internal/kcore/resources/group"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/discovery/derivation"
	discoveryshared "github.com/telark/telark/services/discovery/internal/discovery/shared"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/cache"
)

// Resolves the group from the informer cache, never the API: the HasSynced guard in
// attachInformer makes the cache complete before any handler runs. A namespace's
// grouping is kept until an event there can move it, so a rollout groups it once.
func (m *Manager) appGroupFromCache(
	ctx context.Context,
	u *unstructured.Unstructured,
) string {
	if u == nil {
		return constants.EmptyString
	}
	ns := u.GetNamespace()
	if ns == constants.EmptyString {
		return constants.EmptyString
	}
	key := resourceKey(u)
	m.groupsMu.Lock()
	byKey, cached := m.groups[ns]
	gen := m.groupsGen
	m.groupsMu.Unlock()
	if cached {
		return byKey[key]
	}
	refs, ok := m.listRefsInNamespaces(ctx, map[string]struct{}{ns: {}})
	if !ok {
		return constants.EmptyString
	}
	kind, name := u.GetKind(), u.GetName()
	// A deleted object has already left the cache; group it with what remains, uncached.
	inStore := slices.ContainsFunc(refs, func(r kcoregroup.ResourceRef) bool {
		return r.Namespace == ns && r.Kind == kind && r.Name == name
	})
	if !inStore {
		refs = append(refs, refFromUnstructured(u))
	}
	withGroups := derivation.GroupByWorkloadAnchor(discoveryshared.ToDerivationInputs(refs))
	byKey = make(map[string]string, len(withGroups))
	for i := range withGroups {
		wg := &withGroups[i]
		byKey[resourceRefKey(applicationmodel.Resource{Namespace: wg.Namespace, Kind: wg.Kind, Name: wg.Name})] = wg.Group
	}
	if inStore {
		m.storeGroups(ns, gen, byKey)
	}
	return byKey[key]
}

// A grouping listed before a change landed is never stored after that change dropped the namespace.
func (m *Manager) storeGroups(ns string, gen uint64, byKey map[string]string) {
	m.groupsMu.Lock()
	defer m.groupsMu.Unlock()
	if m.groupsGen != gen {
		return
	}
	if m.groups == nil {
		m.groups = make(map[string]map[string]string)
	}
	m.groups[ns] = byKey
}

func (m *Manager) forgetGroups(ns string) {
	m.groupsMu.Lock()
	defer m.groupsMu.Unlock()
	m.groupsGen++
	delete(m.groups, ns)
}

// Objects of another type never reach a grouping (appendRefs skips them).
func (m *Manager) forgetGroupsOf(obj any) {
	if tomb, isTomb := obj.(cache.DeletedFinalStateUnknown); isTomb {
		obj = tomb.Obj
	}
	if u, ok := obj.(*unstructured.Unstructured); ok && u != nil {
		m.forgetGroups(u.GetNamespace())
	}
}

// Grouping reads only what refFromUnstructured keeps: a status write never moves it.
func groupingMoved(oldObj, newObj any) bool {
	oldU, ok := oldObj.(*unstructured.Unstructured)
	newU, ok2 := newObj.(*unstructured.Unstructured)
	if !ok || !ok2 || oldU == nil || newU == nil {
		return true
	}
	return !reflect.DeepEqual(refFromUnstructured(oldU), refFromUnstructured(newU))
}

func resourceKey(u *unstructured.Unstructured) string {
	if u == nil {
		return constants.EmptyString
	}
	return resourceRefKey(applicationmodel.Resource{Namespace: u.GetNamespace(), Kind: u.GetKind(), Name: u.GetName()})
}

func resourceRefKey(r applicationmodel.Resource) string {
	return r.Namespace + constants.PathSeparator + r.Kind + constants.PathSeparator + r.Name
}
