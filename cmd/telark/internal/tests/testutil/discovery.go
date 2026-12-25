package testutil

import (
	"net/http"
	"slices"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/telark/telark/internal/api/metadata/v1alpha1"
)

const (
	coreDiscovery   = "/api"
	groupDiscovery  = "/apis"
	crdGroup        = "apiextensions.k8s.io"
	crdResource     = "customresourcedefinitions"
	webhookGroup    = "admissionregistration.k8s.io"
	coreVersion     = "v1"
	openAPIResource = "openapi"
	openAPIType     = "application/com.github.proto-openapi.spec.v2.v1.0+protobuf"
)

// Helm maps every kind of a chart through discovery, so the fake serves the kinds the test charts hold.
var served = []servedResource{
	{version: coreVersion, resource: "namespaces", kind: "Namespace"},
	{version: coreVersion, resource: "configmaps", kind: "ConfigMap", namespaced: true},
	{version: coreVersion, resource: "secrets", kind: "Secret", namespaced: true},
	{version: coreVersion, resource: "persistentvolumeclaims", kind: "PersistentVolumeClaim", namespaced: true},
	{version: coreVersion, resource: "services", kind: "Service", namespaced: true},
	{group: webhookGroup, version: coreVersion, resource: "validatingwebhookconfigurations", kind: "ValidatingWebhookConfiguration"},
	{group: webhookGroup, version: coreVersion, resource: "mutatingwebhookconfigurations", kind: "MutatingWebhookConfiguration"},
	{group: "apps", version: coreVersion, resource: "deployments", kind: "Deployment", namespaced: true},
	{group: "apps", version: coreVersion, resource: "statefulsets", kind: "StatefulSet", namespaced: true},
	{group: "networking.k8s.io", version: coreVersion, resource: "networkpolicies", kind: "NetworkPolicy", namespaced: true},
	{group: "discovery.k8s.io", version: coreVersion, resource: "endpointslices", kind: "EndpointSlice", namespaced: true},
	{group: crdGroup, version: coreVersion, resource: crdResource, kind: crdKind},
	{group: v1alpha1.Group, version: v1alpha1.V1Alpha1, resource: "categories", kind: "Category", namespaced: true},
	{group: v1alpha1.Group, version: v1alpha1.V1Alpha1, resource: "authrequests", kind: "AuthRequest", namespaced: true},
	{group: v1alpha1.Group, version: v1alpha1.V1Alpha1, resource: "telarkconfigs", kind: "TelarkConfig", namespaced: true},
	{group: v1alpha1.Group, version: v1alpha1.V1Alpha1, resource: "users", kind: "User", namespaced: true},
	{group: v1alpha1.Group, version: v1alpha1.V1Alpha1, resource: "groups", kind: "Group", namespaced: true},
	{group: v1alpha1.Group, version: v1alpha1.V1Alpha1, resource: "accessroles", kind: "AccessRole", namespaced: true},
}

func discovers(urlPath string, path apiPath) bool {
	return urlPath == coreDiscovery || urlPath == groupDiscovery || path.resource == "" || path.resource == openAPIResource
}

func discover(w http.ResponseWriter, urlPath string, path apiPath) {
	switch {
	case path.resource == openAPIResource:
		// An empty OpenAPI document: Helm then checks no field on its side, and the fake takes any object.
		w.Header().Set(contentType, openAPIType)
	case urlPath == coreDiscovery:
		writeJSON(w, http.StatusOK, metav1.APIVersions{TypeMeta: metav1.TypeMeta{Kind: "APIVersions"}, Versions: []string{coreVersion}})
	case urlPath == groupDiscovery:
		writeJSON(w, http.StatusOK, groups())
	default:
		resources(w, path)
	}
}

func groups() metav1.APIGroupList {
	list := metav1.APIGroupList{TypeMeta: metav1.TypeMeta{Kind: "APIGroupList", APIVersion: coreVersion}}
	for _, resource := range served {
		named := func(group metav1.APIGroup) bool { return group.Name == resource.group }
		if resource.group == "" || slices.ContainsFunc(list.Groups, named) {
			continue
		}
		path := apiPath{group: resource.group, version: resource.version}
		version := metav1.GroupVersionForDiscovery{GroupVersion: path.groupVersion(), Version: resource.version}
		list.Groups = append(list.Groups, metav1.APIGroup{
			Name: resource.group, Versions: []metav1.GroupVersionForDiscovery{version}, PreferredVersion: version,
		})
	}
	return list
}

func resources(w http.ResponseWriter, path apiPath) {
	list := metav1.APIResourceList{TypeMeta: metav1.TypeMeta{Kind: "APIResourceList", APIVersion: coreVersion}}
	for _, resource := range served {
		if resource.group == path.group && resource.version == path.version {
			list.GroupVersion = path.groupVersion()
			list.APIResources = append(list.APIResources, metav1.APIResource{
				Name: resource.resource, Kind: resource.kind, Namespaced: resource.namespaced, Verbs: metav1.Verbs{"*"},
			})
		}
	}
	writeJSON(w, http.StatusOK, list)
}

func servedKind(path apiPath) string {
	return served[slices.IndexFunc(served, path.serves)].kind
}

func (p apiPath) serves(resource servedResource) bool {
	return resource.group == p.group && resource.resource == p.resource
}

func (p apiPath) groupVersion() string {
	return strings.TrimPrefix(p.group+pathSeparator+p.version, pathSeparator)
}
