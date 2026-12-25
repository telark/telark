package update

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/telark/telark/internal/api/clients/shared"
	planseps "github.com/telark/telark/internal/api/endpoints/plans"
	reportseps "github.com/telark/telark/internal/api/endpoints/reports"
	"github.com/telark/telark/internal/api/plans"
	"github.com/telark/telark/internal/api/policies"
	globalshared "github.com/telark/telark/internal/api/shared"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/applications"
	protpolicies "github.com/telark/telark/services/discovery/internal/core/plans/protection/policies"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/reports"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/validation"
)

type (
	Deps struct {
		Applier        *protpolicies.Applier
		Exporter       *clients.ProtectionPlanClient
		ResolveApps    applications.Resolver
		ListNamespaces validation.NamespaceLister
		Environments   validation.EnvironmentLister
		Users          validation.UserLister
		Logger         protection.Logger
		Clock          func() time.Time
		// The patch blanks health; this restamps it without waiting for a controller tick.
		StampHealth func(planID string)
		// Called after a material edit of a pending plan re-requests approval.
		NotifyApprovers func(*plans.ProtectionPlan)
		// Serializes a rename with parallel creates of the same name.
		LockName func(ctx context.Context, name string) (func(), error)
		// Deploys a scheduled plan whose edited window starts now; the controller's activate path.
		Activate func(ctx context.Context, plan *plans.ProtectionPlan) error
		// A park ends the run like a cancel does, so it gets the same end report.
		CaptureRun func(plan *plans.ProtectionPlan, endedAt, actor, reason, trigger string) <-chan struct{}
		// Reports collect denials only for the plan's current policies, so withdrawn ones go in first.
		Checkpoint func(ctx context.Context, plan *plans.ProtectionPlan) (*reports.PlanReportLedger, error)
		// Unset keeps the move-to-Production refusal, so a builder that leaves it out stays strict.
		SingleAdmin bool
	}
)

// Deploy-then-delete keeps coverage at the intersection of old and new during the update
// window, so the plan never drops below its prior posture.
func Run(
	ctx context.Context,
	deps Deps,
	userID, planID string,
	req *planseps.PrepareProtectionPlanRequest,
) (*plans.ProtectionPlan, error) {
	plan, err := deps.Exporter.Get(planID)
	if err != nil {
		return nil, err
	}
	clock := deps.Clock()
	if err := validateRequest(ctx, plan, req, deps, clock); err != nil {
		return nil, err
	}
	release, err := lockRename(ctx, deps, plan, req.Name)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := ensureNameAvailable(deps, plan, req.Name); err != nil {
		return nil, err
	}

	newPolicies := toPolicies(req.Policies)
	if err := guardApprovedEdit(plan, req, newPolicies, clock); err != nil {
		return nil, err
	}
	return apply(ctx, deps, userID, plan, req, newPolicies, clock)
}

// An approved one-off or permanent plan keeps its approved spec, and so does a series while one of
// its windows is open. Between windows a series takes the edit and asks for approval again.
func guardApprovedEdit(
	plan *plans.ProtectionPlan,
	req *planseps.PrepareProtectionPlanRequest,
	newPolicies []plans.ProtectionPlanPolicy,
	now time.Time,
) error {
	if !protection.RequiresApproval(plan) || !approvedPhase(plan.Phase) || approvesAgain(plan) ||
		!MaterialChange(plan, req, newPolicies) {
		return nil
	}
	if plan.TimeMode != plans.TimeModeRepeating {
		return validation.Invalid(string(protection.ErrApprovedPlanMaterialEdit))
	}
	end := constants.EmptyString
	if window, _ := plans.PlanWindow(plan, now); window != nil {
		end = window.EndAt
	}
	return validation.Invalidf(string(protection.ErrApprovedWindowOpen), end)
}

func apply(
	ctx context.Context,
	deps Deps,
	userID string,
	plan *plans.ProtectionPlan,
	req *planseps.PrepareProtectionPlanRequest,
	newPolicies []plans.ProtectionPlanPolicy,
	clock time.Time,
) (*plans.ProtectionPlan, error) {
	// The plan name is baked into every policy annotation.
	fullRender := exclusionsChanged(plan.Scope, req.Scope) || plan.Name != req.Name
	targetDiff := diffTargets(scopeTargets(plan), newTargets(req.Scope))
	targetPhase := TargetPhase(plan, req, clock)
	resolved, rerender, err := resolveTargets(ctx, deps.ResolveApps, plan, &targetDiff, targetPhase)
	if err != nil {
		return nil, err
	}
	fullRender = fullRender || rerender

	park := plan.Phase == plans.PhaseActive && targetPhase == plans.PhaseScheduled
	deployed, kept, stale, err := applyCluster(ctx, deps, clusterChange{
		plan:        plan,
		req:         req,
		newPolicies: newPolicies,
		targetDiff:  targetDiff,
		resolved:    resolved,
		fullRender:  fullRender,
		park:        park,
	})
	if err != nil {
		return nil, err
	}

	rendered := protpolicies.UnionRenderedNames(kept, deployed)
	now := clock.Format(globalshared.DefaultTimeFormat)
	patch, changed := buildEditPatch(plan, req, newPolicies, rendered, userID, clock)
	if !changed && !park {
		return plan, nil
	}

	material := MaterialChange(plan, req, newPolicies)
	reRequest := material && (plan.Phase == plans.PhasePendingApproval || approvesAgain(plan))
	if err := applyPatch(deps, plan, userID, now, patch, reRequest || recordsEditor(plan, material), park); err != nil {
		rollbackCluster(ctx, deps, plan, req.Mode, deployed, resolved, fullRender)
		return nil, fmt.Errorf(string(ErrPartial), plan.ID)
	}
	withdraw(ctx, deps, plan, stale)
	markPatched(deps, plan, userID, now, park, reRequest)
	return settlePhase(ctx, deps, plan, req, clock, reRequest)
}

// The edit's patch, plus the window a changed schedule puts a repeating plan in, so the plan it
// returns already shows that window.
func buildEditPatch(
	plan *plans.ProtectionPlan,
	req *planseps.PrepareProtectionPlanRequest,
	newPolicies []plans.ProtectionPlanPolicy,
	rendered []string,
	userID string,
	clock time.Time,
) (planseps.PatchProtectionPlanRequest, bool) {
	patch, changed := BuildPatch(plan, req, newPolicies, rendered, userID, clock.Format(globalshared.DefaultTimeFormat))
	if patch.Repeat == nil && patch.TimeMode == nil {
		return patch, changed
	}
	if window, _ := plans.PlanWindow(editedSchedule(plan, req), clock); window != nil {
		patch.Window = &planseps.TimeRangeRequest{StartAt: window.StartAt, EndAt: window.EndAt}
	}
	return patch, changed
}

// The in-memory phase follows the patch: a park ends the run with its report, and a plan sent
// back for approval opens no window until someone approves.
func markPatched(deps Deps, plan *plans.ProtectionPlan, userID, now string, park, reRequest bool) {
	if park {
		reason, trigger := protection.ReasonParked, reportseps.TriggerEnd
		if plan.TimeMode == plans.TimeModeRepeating {
			reason, trigger = protection.ReasonWindowClosedByEdit, reportseps.TriggerWindow
		}
		deps.CaptureRun(plan, now, userID, reason, trigger)
		plan.Phase = plans.PhaseScheduled
	}
	if reRequest {
		plan.Phase = plans.PhasePendingApproval
	}
}

// plan still lists the withdrawn names, so the checkpoint keeps their denials for the run report.
func withdraw(ctx context.Context, deps Deps, plan *plans.ProtectionPlan, stale []string) {
	if len(stale) == constants.DefaultInitValue {
		return
	}
	checkpoint(ctx, deps, plan)
	if err := deps.Applier.DeletePoliciesByLabelAndNames(ctx, plan.ID, stale); err != nil {
		deps.Logger.Error(fmt.Sprintf(protection.LogStaleDeleteFailed, plan.ID, err))
	}
}

func checkpoint(ctx context.Context, deps Deps, plan *plans.ProtectionPlan) {
	cctx, cancel := context.WithTimeout(ctx, constants.DefaultReportCaptureTimeout)
	defer cancel()
	if _, err := deps.Checkpoint(cctx, plan); err != nil {
		deps.Logger.Error(fmt.Sprintf(reports.LogCheckpointFailed, plan.ID, err))
	}
}

// A scheduled plan whose edited window starts now goes through the controller's activate path.
func settlePhase(
	ctx context.Context,
	deps Deps,
	plan *plans.ProtectionPlan,
	req *planseps.PrepareProtectionPlanRequest,
	now time.Time,
	reRequest bool,
) (*plans.ProtectionPlan, error) {
	if plan.Phase == plans.PhaseScheduled && TargetPhase(plan, req, now) == plans.PhaseActive {
		if err := deps.Activate(ctx, plan); err != nil {
			return nil, err
		}
	}
	return afterPatch(deps, plan, reRequest)
}

// The phase the edited window puts a scheduled or active plan in; other phases keep their own.
// An unchanged elapsed window is left to the controller to terminate.
func TargetPhase(plan *plans.ProtectionPlan, req *planseps.PrepareProtectionPlanRequest, now time.Time) string {
	if plan.Phase != plans.PhaseActive && plan.Phase != plans.PhaseScheduled {
		return plan.Phase
	}
	phase, expired := protection.WindowPhase(editedSchedule(plan, req), now)
	if expired {
		return plan.Phase
	}
	return phase
}

func editedSchedule(plan *plans.ProtectionPlan, req *planseps.PrepareProtectionPlanRequest) *plans.ProtectionPlan {
	target := *plan
	target.TimeMode = req.TimeMode
	target.TimeRange = nil
	if req.TimeRange != nil {
		target.TimeRange = &plans.ProtectionPlanTimeRange{StartAt: req.TimeRange.StartAt, EndAt: req.TimeRange.EndAt}
	}
	target.Repeat = req.Repeat
	return &target
}

func lockRename(
	ctx context.Context,
	deps Deps,
	plan *plans.ProtectionPlan,
	name string,
) (func(), error) {
	if deps.LockName == nil || validation.NormalizeName(name) == validation.NormalizeName(plan.Name) {
		return func() {
			// No name was locked.
		}, nil
	}
	return deps.LockName(ctx, name)
}

type clusterChange struct {
	plan        *plans.ProtectionPlan
	req         *planseps.PrepareProtectionPlanRequest
	newPolicies []plans.ProtectionPlanPolicy
	targetDiff  TargetDiff
	resolved    map[string]policies.ResolvedApp
	fullRender  bool
	park        bool
}

// An exclusions change is content under the same names, which the combos diff never re-renders,
// so it deploys the whole new plan instead. Parking checkpoints the run, then withdraws everything:
// the plan enforces nothing until its new window starts.
func applyCluster(
	ctx context.Context,
	deps Deps,
	change clusterChange,
) (deployed, kept, stale []string, err error) {
	plan := change.plan
	if change.park {
		checkpoint(ctx, deps, plan)
		if err := deps.Applier.CleanupByPlanID(ctx, plan.ID); err != nil {
			deps.Logger.Error(fmt.Sprintf(protection.LogCleanupFailed, stagePark, plan.ID, err))
		}
		return nil, nil, nil, nil
	}
	msgs := protpolicies.DeployErrorMessages{
		GenericDeployFailure: deployFailureGeneric,
		InternalErrorFormat:  string(ErrInternal),
	}
	if change.fullRender {
		target := RenderTarget(plan, change.req, change.newPolicies)
		// A vanished application renders nothing; its old policies go as stale.
		target.Scope.ApplicationRefs = slices.DeleteFunc(slices.Clone(target.Scope.ApplicationRefs), func(id string) bool {
			_, ok := change.resolved[id]
			return !ok
		})
		return protpolicies.ApplyFullRender(ctx, deps.Applier, deps.Logger, plan, target, change.resolved, msgs)
	}
	policyDiff := diffPolicies(plan.Policies, change.newPolicies)
	deployCombos := append(
		protpolicies.Combinations(change.newPolicies, change.targetDiff.Added),
		protpolicies.Combinations(policyDiff.Added, change.targetDiff.Unchanged)...,
	)
	removeCombos := append(
		protpolicies.Combinations(plan.Policies, change.targetDiff.Removed),
		protpolicies.Combinations(policyDiff.Removed, change.targetDiff.Unchanged)...,
	)
	return protpolicies.ApplyClusterDiff(
		ctx, deps.Applier, deps.Logger, protpolicies.ClusterDiff{
			Plan:         plan,
			DeployCombos: deployCombos,
			RemoveCombos: removeCombos,
			Resolved:     change.resolved,
			NewMode:      change.req.Mode,
			Messages:     msgs,
		},
	)
}

// Never RollbackPatchFailure after a full render: it deletes every deployed name, and a full
// render deploys every live policy of the plan.
func rollbackCluster(
	ctx context.Context,
	deps Deps,
	plan *plans.ProtectionPlan,
	newMode string,
	deployed []string,
	resolved map[string]policies.ResolvedApp,
	fullRender bool,
) {
	if fullRender {
		protpolicies.RollbackFullRender(ctx, deps.Applier, deps.Logger, plan, deployed, resolved)
		return
	}
	protpolicies.RollbackPatchFailure(ctx, deps.Applier, deps.Logger, plan, deployed, newMode)
}

func RenderTarget(
	plan *plans.ProtectionPlan,
	req *planseps.PrepareProtectionPlanRequest,
	newPolicies []plans.ProtectionPlanPolicy,
) *plans.ProtectionPlan {
	target := *plan
	target.Name = req.Name
	target.Scope = plans.ProtectionPlanScope{
		Type:            plan.Scope.Type,
		ApplicationRefs: req.Scope.ApplicationRefs,
		Namespaces:      req.Scope.Namespaces,
		Exclusions:      effectiveExclusions(plan.Scope, req.Scope),
	}
	target.Policies = newPolicies
	target.Mode = req.Mode
	return &target
}

func afterPatch(deps Deps, plan *plans.ProtectionPlan, reRequest bool) (*plans.ProtectionPlan, error) {
	if plan.Phase == plans.PhaseActive && deps.StampHealth != nil {
		deps.StampHealth(plan.ID)
	}
	updated, err := deps.Exporter.Get(plan.ID)
	if err != nil {
		return nil, err
	}
	if reRequest && deps.NotifyApprovers != nil {
		deps.NotifyApprovers(updated)
	}
	return updated, nil
}

// A material edit of a pending plan resets the approval request in the same patch, so an
// approver can never act on a version they did not see; of any other unapproved required plan
// it records the editor, who then cannot approve its reactivation.
func applyPatch(
	deps Deps,
	plan *plans.ProtectionPlan,
	userID, now string,
	patch planseps.PatchProtectionPlanRequest,
	approvalTouched, park bool,
) error {
	if !approvalTouched && !park && patch.Scope == nil {
		return deps.Exporter.PatchOrError(userID, plan.ID, patch)
	}
	body := shared.MapToJSONPayload(patch)
	if scope, ok := body[protection.FieldScope].(map[string]any); ok && patch.Scope != nil {
		scope[protection.FieldScopeExclusions] = protection.ExclusionsPatchValue(patch.Scope.Exclusions)
	}
	switch {
	case !approvalTouched:
	case plan.Phase == plans.PhasePendingApproval:
		body[protection.FieldApproval] = protection.ApprovalPatchValue(protection.NewApprovalRequest(userID, now, plan.Approval))
	case approvesAgain(plan):
		maps.Copy(body, protection.BuildPendingPatch(plan, userID, now))
	default:
		body[protection.FieldApproval] = protection.ApprovalPatchValue(protection.RecordEditor(plan.Approval, userID, now))
	}
	if park {
		maps.Copy(body, protection.BuildScheduledPatch(userID, now))
	}
	return deps.Exporter.PatchRawOrError(userID, plan.ID, body)
}

// Moving an automatic plan into an environment that derives required would label it with a
// gate it never passed. Single-admin mode has no such gate: every plan is automatic there.
func EnvironmentRaisesApproval(plan *plans.ProtectionPlan, req *planseps.PrepareProtectionPlanRequest, singleAdmin bool) bool {
	return !singleAdmin && req.EnvironmentRef != nil && *req.EnvironmentRef != plan.EnvironmentRef && !protection.RequiresApproval(plan) &&
		protection.DerivedApprovalMode(*req.EnvironmentRef) == plans.ApprovalModeRequired
}

func ApprovalModeChanged(plan *plans.ProtectionPlan, req *planseps.PrepareProtectionPlanRequest) bool {
	return req.ApprovalMode != nil &&
		protection.EffectiveApprovalMode(*req.ApprovalMode) != protection.EffectiveApprovalMode(plan.ApprovalMode)
}

func recordsEditor(plan *plans.ProtectionPlan, material bool) bool {
	return material && plan.Approval != nil && protection.RequiresApproval(plan) &&
		plan.Phase != plans.PhasePendingApproval && !approvedPhase(plan.Phase)
}

func approvedPhase(phase string) bool {
	return phase == plans.PhaseActive || phase == plans.PhaseScheduled
}

// An approved series between windows: one approval covers it, and a material edit asks again.
func approvesAgain(plan *plans.ProtectionPlan) bool {
	return plan.Phase == plans.PhaseScheduled && plan.TimeMode == plans.TimeModeRepeating && protection.RequiresApproval(plan)
}

// Every phase is editable: a canceled or terminated plan has no cluster state, so the edit only
// re-renders once it is reactivated.
func validateRequest(
	ctx context.Context,
	plan *plans.ProtectionPlan,
	req *planseps.PrepareProtectionPlanRequest,
	deps Deps,
	now time.Time,
) error {
	if req.Scope.Type != plan.Scope.Type {
		return validation.Invalidf(fmtRawString, ErrScopeTypeChange)
	}
	if ApprovalModeChanged(plan, req) || EnvironmentRaisesApproval(plan, req, deps.SingleAdmin) {
		return validation.Invalid(string(protection.ErrApprovalModeImmutable))
	}
	validation.Normalize(req)
	if err := validation.Fields(req); err != nil {
		return err
	}
	if err := callerFields(ctx, req, deps); err != nil {
		return err
	}
	if err := validation.ParticipantRefs(req.ParticipantRefs, plan.ParticipantRefs, deps.Users); err != nil {
		return err
	}
	if err := validation.Scope(req.Scope); err != nil {
		return err
	}
	if err := validation.NamespaceScope(ctx, req.Scope.Type, req.Scope.Namespaces, deps.ListNamespaces); err != nil {
		return err
	}
	if err := validatePolicies(req.Policies, req.Scope.Type); err != nil {
		return validation.Invalidf(string(ErrInvalidPolicies), err)
	}
	return validateSchedule(plan, req, now)
}

func validateSchedule(plan *plans.ProtectionPlan, req *planseps.PrepareProtectionPlanRequest, now time.Time) error {
	switch req.TimeMode {
	case plans.TimeModeRepeating:
		return validation.Repeat(req.Repeat)
	case plans.TimeModeTimeRange:
		// Only a newly set window has to be open: a finished plan can still be renamed as it is.
		if plan.TimeMode != req.TimeMode || !timeRangeEqual(plan.TimeRange, req.TimeRange) {
			return validation.TimeRangeOpen(req.TimeRange, now)
		}
		return validation.TimeRange(req.TimeRange)
	default:
		return nil
	}
}

func callerFields(ctx context.Context, req *planseps.PrepareProtectionPlanRequest, deps Deps) error {
	if err := validation.EnforceScope(ctx, req.Scope.Type, req.Mode); err != nil {
		return err
	}
	return validation.EnvironmentRef(req.EnvironmentRef, deps.Environments)
}

func ensureNameAvailable(deps Deps, plan *plans.ProtectionPlan, name string) error {
	if validation.NormalizeName(name) == validation.NormalizeName(plan.Name) {
		return nil
	}
	existing, err := deps.Exporter.List()
	if err != nil {
		return err
	}
	return validation.UniqueName(existing, name, plan.ID)
}

// An added target has to exist in every phase; beyond that only what the edit deploys does: every
// target of a scheduled plan it activates. A vanished kept target is dropped from the diff.
func resolveTargets(
	ctx context.Context,
	resolveApps applications.Resolver,
	plan *plans.ProtectionPlan,
	diff *TargetDiff,
	targetPhase string,
) (resolved map[string]policies.ResolvedApp, fullRender bool, err error) {
	deploys := targetPhase == plans.PhaseActive
	targets := diff.Added
	if deploys {
		targets = allTargets(*diff)
	}
	if plan.Scope.Type != plans.ScopeTypeApplications || len(targets) == constants.DefaultInitValue {
		return nil, false, nil
	}
	resolved, missing, err := resolveApps(ctx, targets)
	if err != nil {
		return nil, false, err
	}
	required := slices.Clone(diff.Added)
	if deploys && plan.Phase != plans.PhaseActive {
		required = slices.Concat(diff.Added, diff.Unchanged)
	}
	vanished := func(id string) bool { return slices.Contains(missing, id) }
	if blocking := slices.DeleteFunc(required, func(id string) bool { return !vanished(id) }); len(blocking) > constants.DefaultInitValue {
		return nil, false, validation.Invalidf(string(ErrMissingApplications), blocking)
	}
	if !deploys {
		return nil, false, nil
	}
	diff.Unchanged = slices.DeleteFunc(diff.Unchanged, vanished)
	// A vanished removed target has no namespace left to name its policies by; a full render
	// withdraws every live name it does not reproduce.
	return resolved, slices.ContainsFunc(diff.Removed, vanished), nil
}

func newTargets(scope planseps.ScopeRequest) []string {
	if scope.Type == plans.ScopeTypeApplications {
		return append([]string(nil), scope.ApplicationRefs...)
	}
	return append([]string(nil), scope.Namespaces...)
}

func scopeTargets(plan *plans.ProtectionPlan) []string {
	if plan.Scope.Type == plans.ScopeTypeApplications {
		return append([]string(nil), plan.Scope.ApplicationRefs...)
	}
	return append([]string(nil), plan.Scope.Namespaces...)
}

func allTargets(diff TargetDiff) []string {
	out := make([]string, constants.DefaultInitValue, len(diff.Added)+len(diff.Removed)+len(diff.Unchanged))
	out = append(out, diff.Added...)
	out = append(out, diff.Removed...)
	out = append(out, diff.Unchanged...)
	return out
}

func toPolicies(items []planseps.PolicyRequest) []plans.ProtectionPlanPolicy {
	out := make([]plans.ProtectionPlanPolicy, constants.DefaultInitValue, len(items))
	for _, item := range items {
		out = append(out, plans.ProtectionPlanPolicy{TemplateID: item.TemplateID, Params: item.Params})
	}
	return out
}
