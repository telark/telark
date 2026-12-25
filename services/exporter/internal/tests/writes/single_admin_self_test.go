package writes

import (
	"net/http"
	"strings"
	"testing"

	roledata "github.com/telark/telark/internal/api/resources/role"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
)

// The single-admin account holds every grant, yet its own roles, groups, status, bootstrap marker and logins stay out of reach,
// and a refused patch writes nothing.
func TestSingleAdminSelfPatchRefusesPrivilegedFields(t *testing.T) {
	admin := xauthz.Identity{UserID: constants.AdminUserName, Grants: xauthz.Grants{
		Levels: map[string]roledata.PermissionLevel{roledata.ScopeAll: roledata.PermissionLevelAdmin},
	}}
	self := usersPrefix + constants.AdminUserName
	tests := []struct {
		name, path, body, want string
	}{
		{"roleRefs", self, `{"roleRefs":[]}`, string(constants.ErrAuthzSelfPrivilegeChange)},
		{"status", self, `{"status":{"phase":"` + phaseSuspended + `"}}`, string(constants.ErrAuthzSelfPrivilegeChange)},
		{"bootstrap", self, `{"bootstrap":true}`, string(constants.ErrAuthzBootstrapFieldReserved)},
		{"identities", self, `{"identities":[{"provider":"google","issuer":"https://accounts.google.com","subject":"111"}]}`,
			string(constants.ErrAuthzIdentitiesReserved)},
		{"groupRefs", self, `{"groupRefs":["` + adminGroupID + `"]}`, string(constants.ErrAuthzSelfPrivilegeChange)},
		{"group userRefs", groupsPrefix + adminGroupID, membersBody(groupAdminUser, constants.AdminUserName),
			string(constants.ErrAuthzSelfPrivilegeChange)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rbacMode(t, false)
			client := adminDirectory(t, adminUser(t, constants.AdminUserName, []string{adminRoleID}, nil, false))

			w := patchAs(t, admin, tt.path, tt.body)

			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), tt.want) {
				t.Fatalf("self patch = %d %s, want 403 %q", w.Code, w.Body.String(), tt.want)
			}
			if got := writes(t, client); len(got) > constants.DefaultInitValue {
				t.Errorf("refused patch wrote %+v", got)
			}
		})
	}
}
