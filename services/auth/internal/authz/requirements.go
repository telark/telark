package authz

import (
	"github.com/telark/telark/internal/api/base"
	autheps "github.com/telark/telark/internal/api/endpoints/auth"
	bootstrapeps "github.com/telark/telark/internal/api/endpoints/bootstrap"
	statuseps "github.com/telark/telark/internal/api/endpoints/status"
	roledata "github.com/telark/telark/internal/api/resources/role"
	"github.com/telark/telark/internal/api/router"
	"github.com/telark/telark/internal/x-ware/authz"
)

func Requirements(rbacEnabled bool) map[string]authz.Requirement {
	requirements := map[string]authz.Requirement{}

	addStatus(requirements)
	addLogin(requirements)
	addSelfService(requirements)
	addCleanup(requirements)
	addIdentityProvider(requirements)
	addEnrollLinks(requirements)
	if !rbacEnabled {
		disableRBACOnly(requirements)
	}
	addAdminPassword(requirements, rbacEnabled)

	return requirements
}

// Kept by name so a route added later is off in single-admin mode until listed here.
func disableRBACOnly(r map[string]authz.Requirement) {
	kept := map[string]bool{
		router.Key(base.Get, statuseps.HealthCheck):    true,
		router.Key(base.Get, statuseps.ReadinessCheck): true,
		router.Key(base.Get, statuseps.LivenessCheck):  true,
		router.Key(base.Get, autheps.Config):           true,
		router.Key(base.Post, autheps.Logout):          true,
		router.Key(base.Get, autheps.GetMyPermissions): true,
	}
	for key, requirement := range r {
		if !kept[key] {
			requirement.Disabled = authz.DisabledRBAC
			r[key] = requirement
		}
	}
}

// Single-admin mode only: the login proves the password, and the change needs the admin's session and its password.
func addAdminPassword(r map[string]authz.Requirement, rbacEnabled bool) {
	login := authz.Public
	change := authz.Administer(roledata.ScopeAll)
	if rbacEnabled {
		login.Disabled = authz.DisabledSingleAdmin
		change.Disabled = authz.DisabledSingleAdmin
	}
	r[router.Key(base.Post, autheps.LoginPassword)] = login
	r[router.Key(base.Update, autheps.ChangeAdminPassword)] = change
}

// The exporter takes these settings from auth only (Internal in its configFields), and
// each handler then requires the bootstrap account, whatever these levels grant.
func addIdentityProvider(r map[string]authz.Requirement) {
	r[router.Key(base.Patch, autheps.OIDCConfig)] = authz.Denyable(
		authz.Administer(roledata.ScopeSettings),
		roledata.ActionEditOIDCConfig,
	)
	r[router.Key(base.Patch, autheps.SelfRegistration)] = authz.Administer(roledata.ScopeSettings)
	r[router.Key(base.Patch, autheps.AuthAlerts)] = authz.Administer(roledata.ScopeSettings)
}

// The handler then caps the target's levels by the caller's and refuses hidden,
// bootstrap and, without Admin on ALL, already enrolled accounts.
func addEnrollLinks(r map[string]authz.Requirement) {
	r[router.Key(base.Post, autheps.UserEnrollLink)] = authz.Own(roledata.ScopeUsers)
	r[router.Key(base.Delete, autheps.UserEnrollLink)] = authz.Own(roledata.ScopeUsers)
}

func addStatus(r map[string]authz.Requirement) {
	r[router.Key(base.Get, statuseps.HealthCheck)] = authz.Public
	r[router.Key(base.Get, statuseps.ReadinessCheck)] = authz.Public
	r[router.Key(base.Get, statuseps.LivenessCheck)] = authz.Public
}

// The login surface cannot require a session: it is what produces one. Each of
// these proves identity by its own means, a WebAuthn assertion or an OIDC token.
func addLogin(r map[string]authz.Requirement) {
	r[router.Key(base.Post, autheps.StartLogin)] = authz.Public
	r[router.Key(base.Post, autheps.FinishLogin)] = authz.Public
	r[router.Key(base.Post, autheps.StartRegister)] = authz.Public
	// Registration finish: a signed-in user adds a passkey through its session, a
	// new one completes the ceremony register/start opened, bound by its challenge.
	r[router.Key(base.Post, autheps.CreatePasskeyByUserViaProxy)] = authz.Public
	r[router.Key(base.Get, autheps.Config)] = authz.Public
	r[router.Key(base.Post, autheps.OIDCGoogleCallback)] = authz.Public
	r[router.Key(base.Post, autheps.OIDCGoogleNonce)] = authz.Public
	// An auth request approval must not need a sign-in, which would cancel the request: a fresh user-verified
	// assertion by the pinned account, over this request and this action, is the proof.
	r[router.Key(base.Post, bootstrapeps.StartAssertion)] = authz.Public
	r[router.Key(base.Post, bootstrapeps.FinishAssertion)] = authz.Public

	// Logout destroys the session named by the token the caller already holds,
	// so it is self-authorizing and must keep working for an expired session.
	r[router.Key(base.Post, autheps.Logout)] = authz.Public
}

// Routes acting only on the caller's own record. The handlers take the user
// from the validated session, never from the request.
func addSelfService(r map[string]authz.Requirement) {
	r[router.Key(base.Get, autheps.GetMyPermissions)] = authz.Authenticated
	r[router.Key(base.Get, autheps.GetAllPasskeysByUserViaProxy)] = authz.Authenticated
	r[router.Key(base.Get, autheps.GetPasskeyByUserAndCredentialIDViaProxy)] = authz.Authenticated
	r[router.Key(base.Patch, autheps.PatchPasskeyByUserAndCredentialIDViaProxy)] = authz.Authenticated
	r[router.Key(base.Delete, autheps.DeletePasskeyByUserAndCredentialIDViaProxy)] = authz.Authenticated
	r[router.Key(base.Post, autheps.CreatePasskeyEnrollLink)] = authz.Authenticated
}

// Cascading deletes. The handler reaches the exporter with the service token, which
// its guard waves through, so the delete deny rules are enforced here or nowhere.
func addCleanup(r map[string]authz.Requirement) {
	r[router.Key(base.Delete, autheps.DeleteUserCleanup)] = authz.Denyable(
		authz.Own(roledata.ScopeUsers), roledata.ActionDeleteUser)
	r[router.Key(base.Delete, autheps.DeleteGroupCleanup)] = authz.Denyable(
		authz.Own(roledata.ScopeGroups), roledata.ActionDeleteGroup)
	r[router.Key(base.Delete, autheps.DeleteAccessRoleCleanup)] = authz.Denyable(
		authz.Own(roledata.ScopeRoles), roledata.ActionDeleteRole)
}
