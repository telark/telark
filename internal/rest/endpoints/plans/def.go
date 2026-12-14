package plans

import "github.com/telark/telark/internal/rest/base"

const (
	protectionPlanByID base.Endpoint = "protectionplans/{id}"

	// Served by the exporter.
	CreateProtectionPlan     base.Endpoint = "protectionplans"
	ListProtectionPlans      base.Endpoint = "protectionplans"
	GetProtectionPlanByID    base.Endpoint = protectionPlanByID
	PatchProtectionPlanByID  base.Endpoint = protectionPlanByID
	DeleteProtectionPlanByID base.Endpoint = protectionPlanByID

	// Served by discovery.
	PrepareProtectionPlan        base.Endpoint = "protectionplans/prepare"
	GetProtectionPlanTemplates   base.Endpoint = "policytemplates"
	CancelProtectionPlan         base.Endpoint = "protectionplans/{id}/cancel"
	ClearProtectionPlan          base.Endpoint = "protectionplans/{id}/clear"
	GetProtectionPlanStatus      base.Endpoint = "protectionplans/{id}/status"
	GetProtectionPlanViolations  base.Endpoint = "protectionplans/{id}/violations"
	DuplicateProtectionPlan      base.Endpoint = "protectionplans/{id}/duplicate"
	ReactivateProtectionPlan     base.Endpoint = "protectionplans/{id}/reactivate"
	ReviseProtectionPlan         base.Endpoint = "protectionplans/{id}/revise"
	GenerateProtectionPlanReport base.Endpoint = "protectionplans/{id}/reports"
	DecideProtectionPlan         base.Endpoint = "protectionplans/{id}/decision"
)

// On both deletes: true keeps the plan's reports, absent removes them with the plan.
const QueryKeepReports = "keepReports"
