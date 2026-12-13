package writes

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/data/metadata/base"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	k8stesting "k8s.io/client-go/testing"
)

// No CRD requires spec, and a record without one decodes to nil: every verb answers it with one message.
func TestSpeclessRecordsAnswerEveryVerbAlike(t *testing.T) {
	tests := []struct {
		name, method, path, want string
	}{
		{"user read", http.MethodGet, usersPrefix + userID, unmarshalPrefix + specMissing},
		{"user patch", http.MethodPatch, usersPrefix + userID, unmarshalPrefix + specMissing},
		{"user delete", http.MethodDelete, usersPrefix + userID, unmarshalPrefix + specMissing},
		{"group read", http.MethodGet, groupsPrefix + storedGroupID, unmarshalPrefix + specMissing},
		{"group patch", http.MethodPatch, groupsPrefix + storedGroupID, unmarshalPrefix + specMissing},
		{"group delete", http.MethodDelete, groupsPrefix + storedGroupID, unmarshalPrefix + specMissing},
		{"role read", http.MethodGet, rolesPath + pathSep + storedRoleID, unmarshalPrefix + specMissing},
		{"role patch", http.MethodPatch, rolesPath + pathSep + storedRoleID, unmarshalPrefix + specMissing},
		{"role delete", http.MethodDelete, rolesPath + pathSep + storedRoleID, unmarshalPrefix + specMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := installFake(t, specless(v1alpha1.UserMetadata, userID), specless(groupMD, storedGroupID), specless(roleMD, storedRoleID))
			w := serveAs(t, xauthz.Identity{Internal: true}, tt.method, tt.path, jsonBody(t, map[string]any{keyDesc: newName}))
			expectMessage(t, tt.name, w, http.StatusInternalServerError, tt.want)
			if slices.ContainsFunc(client.Actions(), func(action k8stesting.Action) bool { return action.GetVerb() == verbDelete }) {
				t.Errorf("%s: the record was deleted before it was refused", tt.name)
			}
		})
	}
}

func TestDecodableRecordsStillRead(t *testing.T) {
	tests := []struct {
		path string
		md   base.Metadata
		id   string
	}{
		{groupsPrefix + storedGroupID, groupMD, storedGroupID},
		{rolesPath + pathSep + storedRoleID, roleMD, storedRoleID},
	}
	for _, tt := range tests {
		installFake(t, crSeed(tt.md, object(tt.md, tt.id, map[string]any{keyName: tt.id}, nil)))
		w := serveAs(t, xauthz.Identity{Internal: true}, http.MethodGet, tt.path, constants.EmptyString)
		if body := w.Body.String(); w.Code != http.StatusOK || !strings.Contains(body, tt.id) {
			t.Errorf("%s: %d %s, want 200 with %s", tt.path, w.Code, body, tt.id)
		}
	}
}

// One bad record must not take a list down: the list answers without it.
func TestSpeclessRecordsLeaveListsUp(t *testing.T) {
	const kept = "kept-record"
	tests := []struct {
		path string
		md   base.Metadata
	}{
		{strings.TrimSuffix(usersPrefix, pathSep), v1alpha1.UserMetadata},
		{strings.TrimSuffix(groupsPrefix, pathSep), groupMD},
		{rolesPath, roleMD},
	}
	for _, tt := range tests {
		installFake(t, specless(tt.md, storedGroupID), crSeed(tt.md, object(tt.md, kept, map[string]any{keyName: kept}, nil)))
		w := serveAs(t, xauthz.Identity{Internal: true}, http.MethodGet, tt.path, constants.EmptyString)
		if body := w.Body.String(); w.Code != http.StatusOK || !strings.Contains(body, kept) || strings.Contains(body, storedGroupID) {
			t.Errorf("%s: %d %s, want 200 with %s only", tt.path, w.Code, body, kept)
		}
	}
}
