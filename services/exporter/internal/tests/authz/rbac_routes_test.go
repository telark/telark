package authz

import (
	"strings"
	"testing"

	"github.com/telark/telark/internal/api/base"
	roleendpoints "github.com/telark/telark/internal/api/endpoints/accessroles"
	authendpoints "github.com/telark/telark/internal/api/endpoints/auth"
	userendpoints "github.com/telark/telark/internal/api/endpoints/users"
	"github.com/telark/telark/internal/api/router"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
)

// The count pins that no route joins or leaves the single-admin refusal silently.
const rbacOnlyRouteCount = 32

var rbacOnlyFamilies = []string{"/groups", "/bootstrap", "/cleanup/", "/passkeys"}

// The admin saves its own theme, timezone and profile in both modes.
var bothModesWrites = []string{router.Key(base.Patch, userendpoints.PatchUserByID)}

var rbacOnlyWrites = []string{
	router.Key(base.Post, userendpoints.CreateUser),
	router.Key(base.Delete, userendpoints.DeleteUserByID),
	router.Key(base.Post, roleendpoints.CreateAccessRole),
	router.Key(base.Patch, roleendpoints.PatchAccessRoleByID),
	router.Key(base.Delete, roleendpoints.DeleteAccessRoleByID),
	router.Key(base.Post, authendpoints.CreateSessionByUser),
}

// Auth's password sign-in and change reach these, so RBAC mode turns them off.
var singleAdminOnly = map[string]bool{
	router.Key(base.Post, authendpoints.CreateAdminSession):    true,
	router.Key(base.Update, authendpoints.ChangeAdminPassword): true,
}

// Single-admin mode marks only the RBAC routes, keeps each one's requirement otherwise, and leaves
// the plans marks as they are; RBAC mode marks nothing beyond the plans and the password routes.
func TestRBACRoutesAreDisabledOnlyInSingleAdminMode(t *testing.T) {
	for _, plans := range []bool{true, false} {
		reference := authz.Requirements(true, plans)
		single := authz.Requirements(false, plans)
		if len(single) != len(reference) {
			t.Fatalf("plans=%t: %d routes, want %d", plans, len(single), len(reference))
		}
		marked := constants.DefaultInitValue
		for key, requirement := range single {
			want := reference[key]
			if singleAdminOnly[key] != (want.Disabled == xauthz.DisabledSingleAdmin) {
				t.Errorf("plans=%t: %q = %+v in RBAC mode", plans, key, want)
			}
			if singleAdminOnly[key] {
				want.Disabled = constants.EmptyString
			}
			if requirement.Disabled == xauthz.DisabledRBAC {
				marked++
				want.Disabled = xauthz.DisabledRBAC
			}
			if requirement != want {
				t.Errorf("plans=%t: %q = %+v, want %+v", plans, key, requirement, want)
			}
			if reference[key].Disabled == xauthz.DisabledRBAC {
				t.Errorf("plans=%t: %q is off in RBAC mode", plans, key)
			}
		}
		if marked != rbacOnlyRouteCount {
			t.Errorf("plans=%t: %d routes off in single-admin mode, want %d", plans, marked, rbacOnlyRouteCount)
		}
		for _, key := range rbacOnlyWrites {
			if single[key].Disabled != xauthz.DisabledRBAC {
				t.Errorf("plans=%t: %q stays on in single-admin mode", plans, key)
			}
		}
		assertBothModesOn(t, single)
		assertFamiliesOff(t, single)
	}
}

func assertBothModesOn(t *testing.T, requirements map[string]xauthz.Requirement) {
	t.Helper()
	for _, key := range bothModesWrites {
		if requirements[key].Disabled != constants.EmptyString {
			t.Errorf("%q is off in single-admin mode", key)
		}
	}
}

func assertFamiliesOff(t *testing.T, requirements map[string]xauthz.Requirement) {
	t.Helper()
	for _, family := range rbacOnlyFamilies {
		found := false
		for key, requirement := range requirements {
			if strings.Contains(key, family) {
				found = true
				if requirement.Disabled != xauthz.DisabledRBAC {
					t.Errorf("%q stays on in single-admin mode", key)
				}
			}
		}
		if !found {
			t.Errorf("no route of the %q family", family)
		}
	}
}
