package writes

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	roledata "github.com/telark/telark/internal/api/resources/role"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
)

// The single-admin account holds every grant, yet its own roles, status, bootstrap marker and logins stay out of reach.
func TestSingleAdminSelfPatchRefusesPrivilegedFields(t *testing.T) {
	admin := xauthz.Identity{UserID: constants.AdminUserName, Grants: xauthz.Grants{
		Levels: map[string]roledata.PermissionLevel{roledata.ScopeAll: roledata.PermissionLevelAdmin},
	}}
	tests := []struct {
		name, body, want string
	}{
		{"roleRefs", `{"roleRefs":[]}`, string(constants.ErrAuthzSelfPrivilegeChange)},
		{"status", `{"status":{"phase":"` + phaseSuspended + `"}}`, string(constants.ErrAuthzSelfPrivilegeChange)},
		{"bootstrap", `{"bootstrap":true}`, string(constants.ErrAuthzBootstrapFieldReserved)},
		{"identities", `{"identities":[{"provider":"google","issuer":"https://accounts.google.com","subject":"111"}]}`,
			string(constants.ErrAuthzIdentitiesReserved)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := adminDirectory(t, adminUser(t, constants.AdminUserName, []string{adminRoleID}, nil, false))

			w := patchAs(t, admin, usersPrefix+constants.AdminUserName, tt.body)

			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), tt.want) {
				t.Fatalf("self patch = %d %s, want 403 %q", w.Code, w.Body.String(), tt.want)
			}
			roles := storedList(t, client, v1alpha1.UserMetadata, constants.AdminUserName, keyRoleRefs)
			if !slices.Equal(roles, []string{adminRoleID}) {
				t.Errorf("stored roles = %v, want only %s", roles, adminRoleID)
			}
		})
	}
}
