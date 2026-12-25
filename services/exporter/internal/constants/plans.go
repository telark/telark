package constants

import (
	"maps"
	"slices"

	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/plans"
)

const (
	FieldScopeType          = "type"
	FieldScopeAppRefs       = "applicationRefs"
	FieldScopeNamespaces    = "namespaces"
	FieldScopeExclusions    = "exclusions"
	FieldExclusionResources = "resources"
	FieldRepeat             = "repeat"
	FieldCreatedAt          = "createdAt"
	FieldCreatedBy          = "createdBy"
	FieldLastUpdatedAt      = "lastUpdatedAt"
	FieldLastUpdatedBy      = "lastUpdatedBy"

	ScopeTypeApplications = "applications"
	ScopeTypeNamespaces   = "namespaces"

	PhaseActive = "active"
)

// Every status-projected key plus the material and approval spec keys: the
// status list is read from the projection so the two cannot drift apart.
var PlanLifecycleFields = append(
	slices.Sorted(maps.Keys(v1alpha1.ProtectionPlanMetadata.StatusFields)),
	"approvalMode", "policies", FieldScope, "mode", "timeMode", "timeRange", FieldRepeat,
	// The name is the plan's identity: discovery's update route keeps it unique.
	FieldName,
)

const (
	ErrProtectionPlanNotFound     errors.Error = "protection plan not found"
	ErrProtectionPlanIDRequired   errors.Error = "protection plan id is required"
	ErrProtectionPlanNameRequired errors.Error = "protection plan name is required"
	ErrProtectionPlanScopeUnion   errors.Error = "scope.type=applications requires non-empty applicationRefs and no namespaces; " +
		"scope.type=namespaces requires non-empty namespaces and no applicationRefs"
	ErrProtectionPlanInvalidScope     errors.Error = "protection plan scope type must be applications or namespaces"
	ErrProtectionPlanPoliciesRequired errors.Error = "protection plan must include at least one policy"
	ErrProtectionPlanExclusionScope   errors.Error = "scope.exclusions.resources is only allowed when scope.type=applications"
)

const (
	ProtectionPlansEnabledEnv              = "PROTECTION_PLANS_ENABLED"
	ErrLivePlansCheckFailed   errors.Error = "[startup] protection plans are off, and listing them to check that none is live failed: %w"
	ErrLivePlansWithPlansOff  errors.Error = "[startup] protection plans are off, but these plans are live: %s; " +
		"end them first, or set features.protectionPlans.enabled=true"
	LivePlanFormat = "%s (%s)"
)

// A plan in these phases holds or will deploy enforcing policies, which turning plans off would orphan.
var LivePlanPhases = []string{plans.PhasePendingApproval, plans.PhaseScheduled, plans.PhaseActive}
