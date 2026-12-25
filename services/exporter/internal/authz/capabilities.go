package authz

import (
	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	roleendpoints "github.com/telark/telark/internal/api/endpoints/accessroles"
	applicationendpoints "github.com/telark/telark/internal/api/endpoints/applications"
	authendpoints "github.com/telark/telark/internal/api/endpoints/auth"
	bootstrapendpoints "github.com/telark/telark/internal/api/endpoints/bootstrap"
	categoryendpoints "github.com/telark/telark/internal/api/endpoints/categories"
	cleanupendpoints "github.com/telark/telark/internal/api/endpoints/cleanup"
	configendpoints "github.com/telark/telark/internal/api/endpoints/config"
	groupendpoints "github.com/telark/telark/internal/api/endpoints/groups"
	notificationsendpoints "github.com/telark/telark/internal/api/endpoints/notifications"
	plansendpoints "github.com/telark/telark/internal/api/endpoints/plans"
	reportsendpoints "github.com/telark/telark/internal/api/endpoints/reports"
	snapshotendpoints "github.com/telark/telark/internal/api/endpoints/snapshots"
	userendpoints "github.com/telark/telark/internal/api/endpoints/users"
	"github.com/telark/telark/internal/api/router"
)

// A service is Internal, and names the user it acts for, only on the routes it calls: its token is refused on
// every other one. The tests fail on an Internal route no service lists and on a route a Go service calls unlisted.
func Callers() map[string][]string {
	callers := map[string][]string{}
	for service, routes := range map[string][]string{
		constants.ServiceAuth:      authRoutes(),
		constants.ServiceDiscovery: discoveryRoutes(),
		constants.ServiceAnalyzer:  analyzerRoutes(),
	} {
		for _, route := range routes {
			callers[route] = append(callers[route], service)
		}
	}
	return callers
}

func authRoutes() []string {
	return []string{
		router.Key(base.Post, userendpoints.CreateUser),
		router.Key(base.Get, userendpoints.GetAllUsers),
		router.Key(base.Get, userendpoints.GetUserByID),
		router.Key(base.Get, userendpoints.GetUserByEmail),
		router.Key(base.Get, userendpoints.GetUserByIdentity),
		router.Key(base.Patch, userendpoints.PatchUserByID),
		router.Key(base.Delete, userendpoints.DeleteUserByID),

		router.Key(base.Get, groupendpoints.GetGroupByID),
		router.Key(base.Patch, groupendpoints.PatchGroupByID),
		router.Key(base.Delete, groupendpoints.DeleteGroupByID),

		router.Key(base.Get, roleendpoints.GetAccessRoleByID),
		router.Key(base.Patch, roleendpoints.PatchAccessRoleByID),
		router.Key(base.Delete, roleendpoints.DeleteAccessRoleByID),

		router.Key(base.Get, cleanupendpoints.ListCleanupViews),
		router.Key(base.Update, cleanupendpoints.AddFinalizer),
		router.Key(base.Delete, cleanupendpoints.RemoveFinalizer),

		router.Key(base.Post, authendpoints.CreateSessionByUser),
		router.Key(base.Post, authendpoints.CreateAdminSession),
		router.Key(base.Update, authendpoints.ChangeAdminPassword),
		router.Key(base.Get, authendpoints.GetAllSessionsByUser),
		router.Key(base.Get, authendpoints.GetSelfSession),
		router.Key(base.Delete, authendpoints.DeleteSelfSession),

		router.Key(base.Post, authendpoints.CreateInternalPasskeyByUser),
		router.Key(base.Get, authendpoints.GetAllInternalPasskeysByUser),
		router.Key(base.Get, authendpoints.GetInternalPasskeyByUserAndCredentialID),
		router.Key(base.Patch, authendpoints.PatchInternalPasskeyByUserAndCredentialID),
		router.Key(base.Delete, authendpoints.DeleteInternalPasskeyByUserAndCredentialID),

		router.Key(base.Get, bootstrapendpoints.GetBootstrap),
		router.Key(base.Post, bootstrapendpoints.OpenRequest),
		router.Key(base.Post, bootstrapendpoints.ApproveRequest),
		router.Key(base.Post, bootstrapendpoints.CancelRequest),
		router.Key(base.Post, bootstrapendpoints.CompleteRequest),
		router.Key(base.Post, bootstrapendpoints.Freeze),
		router.Key(base.Patch, bootstrapendpoints.Freeze),
		router.Key(base.Delete, bootstrapendpoints.Freeze),
		router.Key(base.Post, bootstrapendpoints.ResetAccount),
		router.Key(base.Post, bootstrapendpoints.AddPasskey),
		router.Key(base.Get, authendpoints.GetPendingAuthRequests),
		router.Key(base.Patch, authendpoints.PatchAuthRequestStatus),

		router.Key(base.Get, configendpoints.GetConfig),
		router.Key(base.Patch, configendpoints.PatchConfig),

		router.Key(base.Post, notificationsendpoints.Emit),
		router.Key(base.Delete, notificationsendpoints.Clear),
	}
}

func discoveryRoutes() []string {
	return []string{
		router.Key(base.Get, authendpoints.GetSelfSession),
		router.Key(base.Get, userendpoints.GetAllUsers),
		router.Key(base.Get, userendpoints.GetUserByID),
		router.Key(base.Get, groupendpoints.GetGroupByID),
		router.Key(base.Get, roleendpoints.GetAccessRoleByID),

		router.Key(base.Get, applicationendpoints.GetAllApplications),
		router.Key(base.Get, applicationendpoints.GetApplicationByName),
		router.Key(base.Post, applicationendpoints.CreateApplication),
		router.Key(base.Patch, applicationendpoints.PatchApplicationByName),
		router.Key(base.Delete, applicationendpoints.DeleteApplicationByName),

		router.Key(base.Post, snapshotendpoints.CreateSnapshot),
		router.Key(base.Get, snapshotendpoints.GetSnapshotManifest),
		router.Key(base.Delete, snapshotendpoints.DeleteSnapshot),

		router.Key(base.Post, reportsendpoints.CreatePlanReport),
		router.Key(base.Update, reportsendpoints.PutPlanReportLedger),
		router.Key(base.Get, reportsendpoints.GetPlanReportLedger),

		router.Key(base.Post, plansendpoints.CreateProtectionPlan),
		router.Key(base.Get, plansendpoints.ListProtectionPlans),
		router.Key(base.Get, plansendpoints.GetProtectionPlanByID),
		router.Key(base.Patch, plansendpoints.PatchProtectionPlanByID),
		router.Key(base.Delete, plansendpoints.DeleteProtectionPlanByID),

		router.Key(base.Get, categoryendpoints.GetAllCategories),
		router.Key(base.Get, configendpoints.GetConfig),
		router.Key(base.Patch, configendpoints.PatchCluster),
		router.Key(base.Post, notificationsendpoints.Emit),
	}
}

func analyzerRoutes() []string {
	return []string{
		router.Key(base.Get, configendpoints.GetConfig),
		router.Key(base.Get, applicationendpoints.GetAllApplications),
		router.Key(base.Get, applicationendpoints.GetApplicationByName),
		router.Key(base.Get, plansendpoints.ListProtectionPlans),
		router.Key(base.Get, categoryendpoints.GetAllCategories),
	}
}
