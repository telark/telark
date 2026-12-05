package writes

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/telark/telark/internal/data/metadata/base"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/data/resources/finalizers"
	kubeshared "github.com/telark/telark/internal/kcore/shared"
	"github.com/telark/telark/internal/rest/response"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/exporters/application"
	passkeyexporter "github.com/telark/telark/services/exporter/internal/exporters/auth/passkey"
	"github.com/telark/telark/services/exporter/internal/exporters/generics"
	grouputils "github.com/telark/telark/services/exporter/internal/utils/resources/group"
	resourcesshared "github.com/telark/telark/services/exporter/internal/utils/resources/shared"
	userutils "github.com/telark/telark/services/exporter/internal/utils/resources/user"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
)

const (
	verbGet          = "get"
	verbDelete       = "delete"
	cleanupUsersPath = "/api/v1/cleanup/" + finalizers.ResourceTypeUsers
	finalizerSuffix  = "/finalizer"
	finalizerBody    = `{"name":"` + finalizers.UserCleanup + `"}`

	filterPrefix    = "error while filtering resource: "
	unmarshalPrefix = "error while unmarshaling resource to JSON: "
	fetchPrefix     = "error while fetching resource "
	deletePrefix    = "error while deleting resource "
	causeSep        = ": "
	specMissing     = "spec field not found"
	itemNil         = "item is nil"
	nilItemType     = "unsupported item type: <nil>"
	invalidType     = "invalid resource type returned"
	wantMessage     = "%s: %d %q, want %d %q"

	passkeyName       = "passkey-laptop"
	passkeyCredential = "cred-1"
)

var categoryMD = v1alpha1.CategoryMetadata

func expectMessage(t *testing.T, name string, w *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	var body response.GenericResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: decode %q: %v", name, w.Body.String(), err)
	}
	if w.Code != status || body.Message != want {
		t.Errorf(wantMessage, name, w.Code, body.Message, status, want)
	}
}

func specless(md base.Metadata, name string) seed {
	obj := object(md, name, nil, nil)
	delete(obj.Object, keySpec)
	return crSeed(md, obj)
}

func storedCategory() seed {
	return crSeed(categoryMD, object(categoryMD, customCategoryID, map[string]any{keyName: testCategory}, nil))
}

func answer(obj runtime.Object, err error) k8stesting.ReactionFunc {
	return func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, obj, err
	}
}

// Seen in the API: these answers read "error while filtering resource: %v".
func TestFilterFailuresNameTheCause(t *testing.T) {
	tests := []struct {
		name string
		send func(http.ResponseWriter)
		want string
	}{
		{"application list", func(w http.ResponseWriter) {
			application.SendApplicationList(w, kubeshared.KubernetesAPIData{}, constants.EmptyString)
		}, nilItemType},
		{"resource list", func(w http.ResponseWriter) {
			resourcesshared.SendFilteredResourcesResponse(w, []*unstructured.Unstructured{nil})
		}, itemNil},
		{"resource", func(w http.ResponseWriter) { resourcesshared.SendFilteredResourceResponse(w, nil) }, itemNil},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		tt.send(w)
		expectMessage(t, tt.name, w, http.StatusInternalServerError, filterPrefix+tt.want)
	}
}

func TestGenericFailuresNameTheCause(t *testing.T) {
	tests := []struct {
		name     string
		seeds    []seed
		verb     string
		reaction k8stesting.ReactionFunc
		send     func(http.ResponseWriter)
		status   int
		want     string
	}{
		{"get", []seed{specless(categoryMD, customCategoryID)}, verbGet, nil, func(w http.ResponseWriter) {
			generics.GenericGetCustomResource(w, customCategoryID, categoryMD)
		}, http.StatusInternalServerError, filterPrefix + specMissing},
		{"list", nil, verbList, answer(nil, errors.New(listDown)), func(w http.ResponseWriter) {
			generics.GenericListCustomResources(w, categoryMD)
		}, http.StatusInternalServerError, filterPrefix + nilItemType},
		{"patch", []seed{storedCategory()}, verbPatch, answer(specless(categoryMD, customCategoryID).obj, nil), func(w http.ResponseWriter) {
			generics.GenericPatchCustomResource(w, categoryMD, customCategoryID, map[string]any{keySpec: map[string]any{keyName: newName}})
		}, http.StatusBadRequest, filterPrefix + specMissing},
		{"delete", []seed{storedCategory()}, verbDelete, answer(nil, errors.New(listDown)), func(w http.ResponseWriter) {
			generics.GenericDeleteCustomResource(w, categoryMD, customCategoryID)
		}, http.StatusInternalServerError, deletePrefix + customCategoryID + causeSep + listDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := installFake(t, tt.seeds...)
			if tt.reaction != nil {
				client.PrependReactor(tt.verb, categoryMD.Plural, tt.reaction)
			}
			w := httptest.NewRecorder()
			tt.send(w)
			expectMessage(t, tt.name, w, tt.status, tt.want)
		})
	}
}

// A read names the stored record by its own name and its kind.
func TestReadsNameTheStoredRecord(t *testing.T) {
	passkeyMD := v1alpha1.PasskeyMetadata
	spec := map[string]any{constants.UserIDParam: userID, constants.FieldCredentialID: passkeyCredential}
	installFake(t, storedCategory(), crSeed(passkeyMD, object(passkeyMD, passkeyName, spec, nil)))
	tests := []struct {
		name string
		send func(http.ResponseWriter)
		want string
	}{
		{"generic get", func(w http.ResponseWriter) {
			generics.GenericGetCustomResource(w, customCategoryID, categoryMD)
		}, fetched(customCategoryID, categoryMD.Kind)},
		{"passkey by credential", func(w http.ResponseWriter) {
			passkeyexporter.GetPasskeyByCredentialID(w, passkeyCredential, userID)
		}, fetched(passkeyName, passkeyMD.Kind)},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		tt.send(w)
		expectMessage(t, tt.name, w, http.StatusOK, tt.want)
	}
}

func fetched(name, kind string) string {
	return "resource " + name + " of kind " + kind + " fetched successfully"
}

// Seen in the API: these answers read "error while unmarshaling resource to JSON: %v".
func TestUnreadableRecordsNameTheCause(t *testing.T) {
	badUser := object(v1alpha1.UserMetadata, userID, map[string]any{keyUsername: true}, nil)
	badGroup := object(groupMD, storedGroupID, map[string]any{keyUserRefs: true}, nil)
	_, userCause := userutils.ExtractUserFromUnstructured(badUser)
	_, groupCause := grouputils.ExtractGroupFromUnstructured(badGroup)
	if userCause == nil || groupCause == nil {
		t.Fatalf("the records must not decode: user %v, group %v", userCause, groupCause)
	}
	installFake(t, crSeed(v1alpha1.UserMetadata, badUser), crSeed(groupMD, badGroup), specless(v1alpha1.UserMetadata, otherUserID))
	internal := xauthz.Identity{Internal: true}

	tests := []struct {
		name string
		send func(http.ResponseWriter) *httptest.ResponseRecorder
		want string
	}{
		{"user read", func(http.ResponseWriter) *httptest.ResponseRecorder {
			return serveAs(t, internal, http.MethodGet, usersPrefix+userID, constants.EmptyString)
		}, userCause.Error()},
		{"user read without spec", func(http.ResponseWriter) *httptest.ResponseRecorder {
			return serveAs(t, internal, http.MethodGet, usersPrefix+otherUserID, constants.EmptyString)
		}, specMissing},
		{"user patch", func(w http.ResponseWriter) *httptest.ResponseRecorder {
			userutils.GetExistingUserForPatch(w, userID)
			return nil
		}, userCause.Error()},
		{"group patch", func(w http.ResponseWriter) *httptest.ResponseRecorder {
			grouputils.GetExistingGroupForPatch(w, storedGroupID)
			return nil
		}, groupCause.Error()},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		if routed := tt.send(w); routed != nil {
			w = routed
		}
		expectMessage(t, tt.name, w, http.StatusInternalServerError, unmarshalPrefix+tt.want)
	}
}

// Seen in the API: an empty read answered "error while fetching resource %s: %v".
func TestCleanupEmptyReadsNameTheResource(t *testing.T) {
	tests := []struct {
		name, verb, method, path, body, resource string
	}{
		{"view", verbGet, http.MethodGet, cleanupUsersPath + pathSep + userID, constants.EmptyString, userID},
		{"views", verbList, http.MethodGet, cleanupUsersPath, constants.EmptyString, v1alpha1.UserMetadata.Plural},
		{"finalizer", verbGet, http.MethodPut, cleanupUsersPath + pathSep + userID + finalizerSuffix, finalizerBody, userID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := object(v1alpha1.UserMetadata, userID, map[string]any{keyUsername: plainUsername}, nil)
			client := installFake(t, crSeed(v1alpha1.UserMetadata, user))
			client.PrependReactor(tt.verb, v1alpha1.UserMetadata.Plural, answer(nil, nil))
			w := serveAs(t, xauthz.Identity{Internal: true}, tt.method, tt.path, tt.body)
			expectMessage(t, tt.name, w, http.StatusInternalServerError, fetchPrefix+tt.resource+causeSep+invalidType)
		})
	}
}
