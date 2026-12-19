package authz

import (
	"strings"
	"testing"

	roledata "github.com/telark/telark/internal/api/resources/role"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
)

// Create and the ledger routes are reached by discovery only; the lists and download
// follow the plan read scope, each with its own deny rule, and a report's delete the plan delete's.
func TestReportRoutesRequirements(t *testing.T) {
	expected := map[string]xauthz.Requirement{
		"POST /api/v1/internal/reports":                    xauthz.Internal,
		"PUT /api/v1/internal/protectionplans/{id}/ledger": xauthz.Internal,
		"GET /api/v1/internal/protectionplans/{id}/ledger": xauthz.Internal,
		"GET /api/v1/reports": xauthz.Denyable(
			xauthz.Read(roledata.ScopeProtectionPlans), roledata.ActionViewProtectionPlanReports,
		),
		"GET /api/v1/protectionplans/{id}/reports": xauthz.Denyable(
			xauthz.Read(roledata.ScopeProtectionPlans), roledata.ActionViewProtectionPlanReports,
		),
		"GET /api/v1/protectionplans/{id}/reports/download": xauthz.Denyable(
			xauthz.Read(roledata.ScopeProtectionPlans), roledata.ActionDownloadProtectionPlanReport,
		),
		"GET /api/v1/reports/kept": xauthz.Denyable(
			xauthz.Read(roledata.ScopeProtectionPlans), roledata.ActionViewProtectionPlanReports,
		),
		"DELETE /api/v1/protectionplans/{id}/reports": xauthz.Denyable(
			xauthz.Own(roledata.ScopeProtectionPlans), roledata.ActionDeleteProtectionPlan,
		),
	}

	requirements := authz.Requirements(true, true)
	for key, want := range expected {
		got, found := requirements[key]
		if !found {
			t.Errorf("report route %q has no requirement", key)
			continue
		}
		if got != want {
			t.Errorf("report route %q = %+v, want %+v", key, got, want)
		}
	}
}

// Plans off: the 5 plan and 9 report routes answer 403 protection_plans_disabled; every other route is unchanged.
func TestPlanAndReportRoutesDisabledWhenPlansOff(t *testing.T) {
	const planAndReportRoutes = 14
	on, off := authz.Requirements(true, true), authz.Requirements(true, false)
	if len(off) != len(on) {
		t.Fatalf("plans off serves %d routes, want %d", len(off), len(on))
	}
	disabled := constants.DefaultInitValue
	for key, requirement := range off {
		// The password routes are off in RBAC mode whatever the plans flag; rbac_routes_test pins them.
		if requirement.Disabled == xauthz.DisabledSingleAdmin && requirement == on[key] {
			continue
		}
		if requirement.Disabled != constants.EmptyString {
			if requirement.Disabled != xauthz.DisabledProtectionPlans ||
				!strings.Contains(key, "protectionplans") && !strings.Contains(key, "reports") {
				t.Errorf("route %q disabled with %q", key, requirement.Disabled)
			}
			disabled += constants.DefaultIncrementValue
			requirement.Disabled = constants.EmptyString
		}
		if requirement != on[key] {
			t.Errorf("route %q = %+v with plans off, want %+v", key, requirement, on[key])
		}
		if on[key].Disabled != constants.EmptyString {
			t.Errorf("route %q disabled with plans on", key)
		}
	}
	if disabled != planAndReportRoutes {
		t.Fatalf("disabled routes = %d, want %d", disabled, planAndReportRoutes)
	}
}
