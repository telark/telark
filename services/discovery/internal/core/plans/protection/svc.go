package protection

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	policiesv1 "github.com/kyverno/api/api/policies.kyverno.io/v1"

	planseps "github.com/telark/telark/internal/api/endpoints/plans"
	reportseps "github.com/telark/telark/internal/api/endpoints/reports"
	"github.com/telark/telark/internal/api/plans"
	"github.com/telark/telark/internal/api/policies"
	globalshared "github.com/telark/telark/internal/api/shared"
	xwareredis "github.com/telark/telark/internal/x-ware/redis/stream"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/applications"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/duplicate"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/health"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/ids"
	protpolicies "github.com/telark/telark/services/discovery/internal/core/plans/protection/policies"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/reasons"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/reports"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/shared"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/validation"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/violations"
	"k8s.io/client-go/dynamic"
)

type Logger interface {
	Info(msg string)
	Error(msg string)
}

type NameLocks struct {
	client *xwareredis.LockClient
	local  sync.Map
}

type Service struct {
	applier        *protpolicies.Applier
	resolveApps    applications.Resolver
	exporter       *clients.ProtectionPlanClient
	dyn            dynamic.Interface
	listNamespaces validation.NamespaceLister
	reports        *reports.Generator
	clock          func() time.Time
	logger         Logger
	notifier       *ApprovalNotifier
	names          *NameLocks
	environments   validation.EnvironmentLister
	presence       *protpolicies.Presence
	singleAdmin    bool
}

type ServiceDeps struct {
	Applier        *protpolicies.Applier
	ResolveApps    applications.Resolver
	Exporter       *clients.ProtectionPlanClient
	Dyn            dynamic.Interface
	ListNamespaces validation.NamespaceLister
	Reports        *reports.Generator
	Logger         Logger
	Notifier       *ApprovalNotifier
	Presence       *protpolicies.Presence
	// Zero keeps approvals as configured, so a caller that leaves it out never drops a required review.
	SingleAdmin bool
}

func NewService(deps ServiceDeps) *Service {
	return &Service{
		applier:        deps.Applier,
		resolveApps:    deps.ResolveApps,
		exporter:       deps.Exporter,
		dyn:            deps.Dyn,
		listNamespaces: deps.ListNamespaces,
		reports:        deps.Reports,
		clock:          func() time.Time { return time.Now().UTC() },
		logger:         deps.Logger,
		notifier:       deps.Notifier,
		names:          NewNameLocks(nil),
		presence:       deps.Presence,
		singleAdmin:    deps.SingleAdmin,
	}
}

func (s *Service) Applier() *protpolicies.Applier             { return s.applier }
func (s *Service) Exporter() *clients.ProtectionPlanClient    { return s.exporter }
func (s *Service) ResolveApps() applications.Resolver         { return s.resolveApps }
func (s *Service) ListNamespaces() validation.NamespaceLister { return s.listNamespaces }
func (s *Service) Environments() validation.EnvironmentLister { return s.environments }
func (s *Service) AppLogger() Logger                          { return s.logger }
func (s *Service) Clock() time.Time                           { return s.clock() }
func (s *Service) SingleAdmin() bool                          { return s.singleAdmin }
func (s *Service) Notifier() *ApprovalNotifier                { return s.notifier }
func (s *Service) Reports() *reports.Generator                { return s.reports }
func (s *Service) EnforcementAvailable() bool                 { return s.presence.Available() }

// Participants are checked against the same user list approvers are read from.
func (s *Service) Users() validation.UserLister {
	if s.notifier == nil {
		return nil
	}
	return s.notifier.ListUsers
}

func (s *Service) LockName(ctx context.Context, name string) (func(), error) {
	return s.names.Acquire(ctx, name)
}

func (s *Service) HealthCheck(ctx context.Context, planID string) (*plans.ProtectionPlan, health.Result, error) {
	return health.Read(ctx, s.healthDeps(), planID)
}

func (s *Service) ReconcileHealthForActive(ctx context.Context, planList []plans.ProtectionPlan) {
	health.ReconcileForActive(ctx, s.healthDeps(), planList)
}

// Detached from the caller's request so the response is not held for the delayed check.
func (s *Service) StampFirstHealth(planID string) {
	deps := s.healthDeps()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), health.FirstCheckBudget)
		defer cancel()
		health.StampFirst(ctx, deps, planID)
	}()
}

func (s *Service) Duplicate(
	ctx context.Context,
	userID, sourceID string,
	overrides planseps.DuplicateProtectionPlanRequest,
) (*plans.ProtectionPlan, error) {
	source, err := s.exporter.Get(sourceID)
	if err != nil {
		return nil, err
	}
	req := duplicate.BuildRequest(source, overrides, validation.CallerOwnsPlans(ctx))
	if err := s.dropVanishedApplications(ctx, req); err != nil {
		return nil, err
	}
	if req.ParticipantRefs, err = validation.KnownParticipants(req.ParticipantRefs, s.Users()); err != nil {
		return nil, err
	}
	if duplicate.UsesDefaultName(overrides) {
		existing, listErr := s.exporter.List()
		if listErr != nil {
			return nil, listErr
		}
		name, nameErr := duplicate.AvailableName(req.Name, existing)
		if nameErr != nil {
			return nil, nameErr
		}
		req.Name = name
	}
	return s.Prepare(ctx, userID, req)
}

// A copy inherits the source's applications; one that vanished since is left out, and only a
// copy left with none is refused.
func (s *Service) dropVanishedApplications(ctx context.Context, req *planseps.PrepareProtectionPlanRequest) error {
	if req.Scope.Type != plans.ScopeTypeApplications {
		return nil
	}
	_, missing, err := s.resolveApps(ctx, req.Scope.ApplicationRefs)
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(slices.Clone(req.Scope.ApplicationRefs), func(id string) bool {
		return slices.Contains(missing, id)
	})
	if len(kept) == constants.DefaultInitValue {
		return validation.Invalidf(string(ErrMissingApplications), missing)
	}
	req.Scope.ApplicationRefs = kept
	return nil
}

// window=run serves what the plan's report would hold, so a finished plan's refusals stay listed
// after cleanup; a plan that never started has an empty run.
func (s *Service) ListViolations(
	ctx context.Context,
	planID string,
	query violations.Query,
) (*planseps.ProtectionPlanViolationsResponse, error) {
	if query.Window != violations.WindowRun {
		return violations.List(ctx, violations.Deps{
			Exporter:    s.exporter,
			Dyn:         s.dyn,
			ResolveApps: s.resolveApps,
		}, planID, query)
	}
	plan, err := s.exporter.Get(planID)
	if err != nil {
		return nil, err
	}
	if plan.StartedAt == nil {
		return violations.RunResponse(plan, nil, false, query), nil
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(violations.CheckTimeoutSeconds)*time.Second)
	defer cancel()
	ledger, err := s.reports.RunLedger(runCtx, plan)
	if err != nil {
		return nil, err
	}
	return violations.RunResponse(plan, ledger.Violations, ledger.Truncated, query), nil
}

func (s *Service) healthDeps() health.Deps {
	return health.Deps{
		Exporter:    s.exporter,
		Dyn:         s.dyn,
		Applier:     s.applier,
		ResolveApps: s.resolveApps,
		Logger:      s.logger,
		Clock:       s.clock,
		System:      SystemActor,
	}
}

func (s *Service) Prepare(
	ctx context.Context,
	userID string,
	req *planseps.PrepareProtectionPlanRequest,
) (*plans.ProtectionPlan, error) {
	if err := s.validatePrepare(ctx, req); err != nil {
		return nil, err
	}
	release, err := s.names.Acquire(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := s.ensureNameAvailable(req.Name, constants.EmptyString); err != nil {
		return nil, err
	}

	resolved, err := s.resolveScope(ctx, req.Scope.Type, req.Scope.ApplicationRefs)
	if err != nil {
		return nil, err
	}

	planID, err := ids.GeneratePlanID()
	if err != nil {
		return nil, fmt.Errorf(string(ErrIDGeneration), err)
	}

	plan := s.buildPlan(planID, userID, req, validation.CallerOwnsPlans(ctx))
	InitialPhase(plan, s.clock())

	if shouldRender(plan) {
		if err := s.renderAndDeploy(ctx, plan, resolved); err != nil {
			return nil, err
		}
	}

	if err := s.exporter.CreateOrError(userID, toCreateRequest(plan)); err != nil {
		s.rollbackOnPersistFailure(ctx, plan)
		return nil, err
	}
	if plan.Phase == plans.PhaseActive {
		s.StampFirstHealth(plan.ID)
	}
	if plan.Phase == plans.PhasePendingApproval {
		s.logger.Info(fmt.Sprintf(LogPlanParked, plan.ID, userID))
		s.notifier.RequestApproval(plan)
	}
	return plan, nil
}

func (s *Service) validatePrepare(ctx context.Context, req *planseps.PrepareProtectionPlanRequest) error {
	if err := validation.PrepareRequest(req, s.clock()); err != nil {
		return err
	}
	if err := validation.EnforceScope(ctx, req.Scope.Type, req.Mode); err != nil {
		return err
	}
	if err := validation.EnvironmentRef(req.EnvironmentRef, s.environments); err != nil {
		return err
	}
	if err := validation.ParticipantRefs(req.ParticipantRefs, nil, s.Users()); err != nil {
		return err
	}
	return validation.NamespaceScope(ctx, req.Scope.Type, req.Scope.Namespaces, s.listNamespaces)
}

func (s *Service) Cancel(ctx context.Context, userID, planID, reason string) (*plans.ProtectionPlan, error) {
	plan, err := s.exporter.Get(planID)
	if err != nil {
		return nil, err
	}
	if !cancellable(plan.Phase) {
		return nil, validation.Invalidf(string(ErrCancelInvalidPhase), plan.Phase)
	}

	// Phase first: a failed patch must not leave an active plan enforcing nothing, while a
	// failed cleanup after it leaves policies the orphan sweep removes.
	now := s.clock().Format(globalshared.DefaultTimeFormat)
	if err := s.exporter.PatchRawOrError(userID, planID, BuildCancelPatch(userID, reason, now)); err != nil {
		return nil, err
	}
	s.cleanup(ctx, "cancel", planID)
	s.reports.CaptureAsync(plan, now, userID, stringOrDefault(reason, ReasonCanceledByUser), reportseps.TriggerCancel)

	updated, err := s.exporter.Get(planID)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Reactivate(ctx context.Context, userID, planID string) (*plans.ProtectionPlan, error) {
	plan, err := s.exporter.Get(planID)
	if err != nil {
		return nil, err
	}
	if !reactivatable(plan.Phase) {
		return nil, validation.Invalidf(string(ErrReactivateInvalidPhase), plan.Phase)
	}
	if err := validation.EnforceScope(ctx, plan.Scope.Type, plan.Mode); err != nil {
		return nil, err
	}
	if err := validation.NamespaceScope(ctx, plan.Scope.Type, plan.Scope.Namespaces, s.listNamespaces); err != nil {
		return nil, err
	}

	resolved, err := s.resolveScope(ctx, plan.Scope.Type, plan.Scope.ApplicationRefs)
	if err != nil {
		return nil, err
	}

	if err := validateTemplatesForPlan(plan); err != nil {
		return nil, err
	}

	now := s.clock()
	phase, expired := WindowPhase(plan, now)
	if expired {
		return nil, validation.Invalid(string(ErrReactivateExpired))
	}
	if RequiresApproval(plan) {
		return s.park(userID, planID, plan, now)
	}

	plan.Phase = phase
	plan.RenderedPolicies = nil
	if phase == plans.PhaseActive {
		if err := s.renderAndDeploy(ctx, plan, resolved); err != nil {
			return nil, err
		}
	}

	if err := s.persistReactivate(ctx, userID, planID, plan, now); err != nil {
		return nil, err
	}
	return s.exporter.Get(planID)
}

// Nothing is deployed for a required plan until an approver decides.
func (s *Service) park(userID, planID string, plan *plans.ProtectionPlan, now time.Time) (*plans.ProtectionPlan, error) {
	patch := BuildPendingPatch(plan, userID, now.Format(globalshared.DefaultTimeFormat))
	stampWindow(patch, plan, now)
	if err := s.exporter.PatchRawOrError(userID, planID, patch); err != nil {
		return nil, err
	}
	parked, err := s.exporter.Get(planID)
	if err != nil {
		return nil, err
	}
	s.logger.Info(fmt.Sprintf(LogPlanParked, planID, userID))
	s.notifier.RequestApproval(parked)
	return parked, nil
}

func (s *Service) Decide(
	ctx context.Context,
	userID, planID string,
	req planseps.DecideProtectionPlanRequest,
) (*plans.ProtectionPlan, error) {
	plan, err := s.exporter.Get(planID)
	if err != nil {
		return nil, err
	}
	if err := ValidateDecision(plan, userID, req); err != nil {
		return nil, err
	}
	if req.Decision == DecisionRejected {
		return s.reject(ctx, userID, plan, req.Comment)
	}
	return s.approve(ctx, userID, plan, req)
}

func (s *Service) reject(
	ctx context.Context,
	userID string,
	plan *plans.ProtectionPlan,
	comment *string,
) (*plans.ProtectionPlan, error) {
	now := s.clock().Format(globalshared.DefaultTimeFormat)
	if err := s.exporter.PatchRawOrError(userID, plan.ID, BuildRejectPatch(plan, userID, *comment, now)); err != nil {
		return nil, err
	}
	s.cleanup(ctx, "reject", plan.ID)
	s.logger.Info(fmt.Sprintf(LogPlanRejected, plan.ID, userID))
	s.notifier.Decided(plan, DecisionRejected, comment)
	return s.exporter.Get(plan.ID)
}

func (s *Service) approve(
	ctx context.Context,
	userID string,
	plan *plans.ProtectionPlan,
	req planseps.DecideProtectionPlanRequest,
) (*plans.ProtectionPlan, error) {
	if err := validation.NamespaceScope(ctx, plan.Scope.Type, plan.Scope.Namespaces, s.listNamespaces); err != nil {
		return nil, err
	}
	resolved, err := s.resolveScope(ctx, plan.Scope.Type, plan.Scope.ApplicationRefs)
	if err != nil {
		return nil, err
	}
	if err := validateTemplatesForPlan(plan); err != nil {
		return nil, err
	}

	now := s.clock()
	phase, expired := WindowPhase(plan, now)
	if expired {
		return nil, validation.Invalid(string(ErrReactivateExpired))
	}
	plan.Phase = phase
	plan.RenderedPolicies = nil
	active := phase == plans.PhaseActive
	if active {
		if err := s.renderAndDeploy(ctx, plan, resolved); err != nil {
			return nil, err
		}
		if err := s.confirmStillPending(ctx, plan.ID, req.RequestedAt); err != nil {
			return nil, err
		}
	}

	patch := BuildApprovePatch(plan, phase, userID, req.Comment, now.Format(globalshared.DefaultTimeFormat))
	stampWindow(patch, plan, now)
	if err := s.exporter.PatchRawOrError(userID, plan.ID, patch); err != nil {
		if active {
			_ = s.applier.CleanupByPlanID(ctx, plan.ID)
		}
		return nil, err
	}
	if active {
		s.StampFirstHealth(plan.ID)
	}
	s.logger.Info(fmt.Sprintf(LogPlanApproved, plan.ID, userID, phase))
	s.notifier.Decided(plan, DecisionApproved, req.Comment)
	return s.exporter.Get(plan.ID)
}

// Defense in depth behind the handler lock: a controller expiry or a material edit that
// landed between the approver's read and the deploy must not leave policies applied.
func (s *Service) confirmStillPending(ctx context.Context, planID, requestedAt string) error {
	current, err := s.exporter.Get(planID)
	switch {
	case err != nil:
	case current.Phase != plans.PhasePendingApproval || current.Approval == nil:
		err = ErrDecisionNotPending
	case current.Approval.RequestedAt != requestedAt:
		err = ErrDecisionStale
	default:
		return nil
	}
	_ = s.applier.CleanupByPlanID(ctx, planID)
	return err
}

func (s *Service) persistReactivate(
	ctx context.Context,
	userID, planID string,
	plan *plans.ProtectionPlan,
	now time.Time,
) error {
	active := plan.Phase == plans.PhaseActive
	if err := s.exporter.PatchRawOrError(userID, planID, buildReactivatePatch(plan, userID, now)); err != nil {
		if active {
			_ = s.applier.CleanupByPlanID(ctx, planID)
		}
		return err
	}
	if active {
		s.StampFirstHealth(planID)
	}
	return nil
}

// The phase a plan's window puts it in at now, and whether the window has already ended. A
// repeating plan's series never ends: between windows it is scheduled.
func WindowPhase(plan *plans.ProtectionPlan, now time.Time) (string, bool) {
	if plan.TimeMode == plans.TimeModeRepeating {
		if _, open := plans.PlanWindow(plan, now); open {
			return plans.PhaseActive, false
		}
		return plans.PhaseScheduled, false
	}
	if plan.TimeMode != plans.TimeModeTimeRange || plan.TimeRange == nil {
		return plans.PhaseActive, false
	}
	startAt, _ := time.Parse(time.RFC3339, plan.TimeRange.StartAt)
	endAt, _ := time.Parse(time.RFC3339, plan.TimeRange.EndAt)
	if !endAt.IsZero() && !endAt.After(now) {
		return constants.EmptyString, true
	}
	if !startAt.IsZero() && startAt.After(now) {
		return plans.PhaseScheduled, false
	}
	return plans.PhaseActive, false
}

func buildReactivatePatch(plan *plans.ProtectionPlan, userID string, now time.Time) map[string]any {
	patch := reactivateShape(plan.Phase, plan.RenderedPolicies, userID, now.Format(globalshared.DefaultTimeFormat))
	keepRecording(patch, plan)
	stampWindow(patch, plan, now)
	return patch
}

func validateTemplatesForPlan(plan *plans.ProtectionPlan) error {
	missing := make([]string, constants.DefaultInitValue, len(plan.Policies))
	for _, policy := range plan.Policies {
		if _, ok := policies.GetRenderer(policy.TemplateID); !ok {
			missing = append(missing, policy.TemplateID)
		}
	}
	if len(missing) > constants.DefaultInitValue {
		return validation.Invalidf(string(ErrReactivateMissingTemplates), missing)
	}
	return nil
}

// Re-reads before deploying: the controller's snapshot may predate a re-park, a cancel or an edit
// that moved the window.
func (s *Service) Activate(ctx context.Context, snapshot *plans.ProtectionPlan) error {
	plan, err := s.exporter.Get(snapshot.ID)
	if err != nil {
		return err
	}
	opened := s.clock()
	if phase, _ := WindowPhase(plan, opened); !Activatable(plan) || phase != plans.PhaseActive {
		s.logger.Info(fmt.Sprintf(LogActivateSkippedStale, plan.ID, plan.Phase))
		return nil
	}

	resolved, err := s.resolveScope(ctx, plan.Scope.Type, plan.Scope.ApplicationRefs)
	if err != nil {
		shared.LogDeployFailure(s.logger, plan, "activate-resolve-scope", err)
		return s.markFailedRemote(plan, err.Error())
	}

	rendered, err := policies.Render(plan, resolved, s.logger)
	if err != nil {
		shared.LogDeployFailure(s.logger, plan, "activate-render", err)
		return s.markFailedRemote(plan, fmt.Sprintf(string(ErrInternal), err))
	}

	names, deployErr := s.deploy(ctx, plan, rendered)
	if deployErr != nil {
		shared.LogDeployFailure(s.logger, plan, "activate-deploy", deployErr)
		_ = s.applier.CleanupByPlanID(ctx, plan.ID)
		return s.markFailedRemote(plan, reasons.UserFacingReason(deployErr))
	}

	now := s.clock().Format(globalshared.DefaultTimeFormat)
	system := SystemActor
	window, _ := plans.PlanWindow(plan, opened)
	patch := planseps.PatchProtectionPlanRequest{
		Phase:            ptrString(plans.PhaseActive),
		StartedAt:        &now,
		StartedBy:        &system,
		RenderedPolicies: names,
		Health:           &plan.Health,
		Window:           fromTimeRange(window),
		LastUpdatedAt:    &now,
		LastUpdatedBy:    &system,
	}
	if err := s.exporter.PatchOrError(SystemActor, plan.ID, patch); err != nil {
		return err
	}
	s.StampFirstHealth(plan.ID)
	s.logger.Info(fmt.Sprintf(LogPlanActivated, plan.ID))
	return nil
}

func (s *Service) Terminate(ctx context.Context, plan *plans.ProtectionPlan) error {
	now := s.clock().Format(globalshared.DefaultTimeFormat)
	if err := s.exporter.PatchRawOrError(SystemActor, plan.ID, BuildTerminatePatch(now)); err != nil {
		return err
	}
	s.cleanup(ctx, "terminate", plan.ID)
	s.reports.CaptureAsync(plan, now, SystemActor, ReasonExpired, reportseps.TriggerEnd)
	s.logger.Info(fmt.Sprintf(LogPlanTerminated, plan.ID))
	return nil
}

// A repeating plan goes back to scheduled with its next window. The next window starts a new
// ledger, so this run is checkpointed before the cleanup and gets its own report.
func (s *Service) CloseWindow(ctx context.Context, snapshot *plans.ProtectionPlan) error {
	plan, err := s.exporter.Get(snapshot.ID)
	if err != nil {
		return err
	}
	closed := s.clock()
	if phase, _ := WindowPhase(plan, closed); plan.TimeMode != plans.TimeModeRepeating ||
		plan.Phase != plans.PhaseActive || phase == plans.PhaseActive {
		s.logger.Info(fmt.Sprintf(LogCloseSkippedStale, plan.ID, plan.Phase))
		return nil
	}
	now := closed.Format(globalshared.DefaultTimeFormat)
	patch := reactivateShape(plans.PhaseScheduled, nil, SystemActor, now)
	stampWindow(patch, plan, closed)
	if err := s.exporter.PatchRawOrError(SystemActor, plan.ID, patch); err != nil {
		return err
	}
	// shortcut: series that end together close one after another, each checkpoint up to the capture
	// timeout; move the checkpoints to a bounded pool when many series share an end time.
	_ = s.checkpoint(ctx, plan)
	s.cleanup(ctx, "window", plan.ID)
	s.reports.CaptureAsync(plan, now, SystemActor, ReasonWindowEnded, reportseps.TriggerWindow)
	s.logger.Info(fmt.Sprintf(LogPlanWindowClosed, plan.ID))
	return nil
}

// Re-reads, so a window an edit has just stamped is never overwritten from an older snapshot.
func (s *Service) RefreshWindow(snapshot *plans.ProtectionPlan) error {
	plan, err := s.exporter.Get(snapshot.ID)
	if err != nil {
		return err
	}
	window, _ := plans.PlanWindow(plan, s.clock())
	if window == nil || (plan.Window != nil && *plan.Window == *window) {
		return nil
	}
	return s.exporter.PatchOrError(SystemActor, plan.ID, planseps.PatchProtectionPlanRequest{Window: fromTimeRange(window)})
}

func (s *Service) GenerateReport(ctx context.Context, userID, planID string) (*reportseps.ReportMeta, error) {
	plan, err := s.exporter.Get(planID)
	if err != nil {
		return nil, err
	}
	if err := reports.ManualAllowed(plan); err != nil {
		return nil, err
	}
	return s.reports.Generate(ctx, plan, userID, reportseps.TriggerManual)
}

// Sequential on purpose; an exporter outage costs one timeout, not one per plan.
func (s *Service) CheckpointReports(ctx context.Context, planList []plans.ProtectionPlan) {
	for i := range planList {
		plan := &planList[i]
		if plan.Phase != plans.PhaseActive || plan.StartedAt == nil || plan.TerminatedAt != nil {
			continue
		}
		if clients.IsExporterFailure(s.checkpoint(ctx, plan)) {
			break
		}
	}
}

func (s *Service) checkpoint(ctx context.Context, plan *plans.ProtectionPlan) error {
	cctx, cancel := context.WithTimeout(ctx, constants.DefaultReportCaptureTimeout)
	defer cancel()
	_, err := s.reports.Checkpoint(cctx, plan)
	if err != nil {
		s.logger.Error(fmt.Sprintf(reports.LogCheckpointFailed, plan.ID, err))
	}
	return err
}

func (s *Service) Clear(ctx context.Context, planID string, keepReports bool) error {
	if _, err := s.exporter.Get(planID); err != nil {
		return err
	}
	s.cleanup(ctx, "clear", planID)
	return s.exporter.DeleteOrError(planID, keepReports)
}

// Cleanup failures are logged, not returned: the lifecycle patch still has to land.
func (s *Service) cleanup(ctx context.Context, stage, planID string) {
	if err := s.applier.CleanupByPlanID(ctx, planID); err != nil {
		s.logger.Error(fmt.Sprintf(LogCleanupFailed, stage, planID, err))
	}
}

func (s *Service) ListAllPlans() ([]plans.ProtectionPlan, error) {
	return s.exporter.List()
}

func (s *Service) buildPlan(
	planID, userID string,
	req *planseps.PrepareProtectionPlanRequest,
	callerOwner bool,
) *plans.ProtectionPlan {
	now := s.clock().Format(globalshared.DefaultTimeFormat)
	scope := plans.ProtectionPlanScope{
		Type:            req.Scope.Type,
		ApplicationRefs: req.Scope.ApplicationRefs,
		Namespaces:      req.Scope.Namespaces,
		Exclusions:      plans.NormalizeExclusions(req.Scope.Exclusions),
	}
	plan := &plans.ProtectionPlan{
		ID:              planID,
		Name:            req.Name,
		Description:     req.Description,
		Severity:        req.Severity,
		Priority:        req.Priority,
		Scope:           scope,
		Policies:        toPolicies(req.Policies),
		Mode:            req.Mode,
		TimeMode:        req.TimeMode,
		TimeRange:       toTimeRange(req.TimeRange),
		ParticipantRefs: req.ParticipantRefs,
		TagRefs:         req.TagRefs,
		CreatedAt:       now,
		CreatedBy:       userID,
		LastUpdatedAt:   now,
		LastUpdatedBy:   userID,
		Health:          plans.HealthUnknown,
	}
	if req.EnvironmentRef != nil {
		plan.EnvironmentRef = *req.EnvironmentRef
	}
	if req.KindRef != nil {
		plan.KindRef = *req.KindRef
	}
	if req.TimeMode == plans.TimeModeRepeating {
		plan.Repeat = req.Repeat
	}
	plan.ApprovalMode = ResolveApprovalMode(req.ApprovalMode, plan.EnvironmentRef, callerOwner, s.singleAdmin)
	return plan
}

func (s *Service) renderAndDeploy(
	ctx context.Context,
	plan *plans.ProtectionPlan,
	resolved map[string]policies.ResolvedApp,
) error {
	rendered, err := policies.Render(plan, resolved, s.logger)
	if err != nil {
		shared.LogDeployFailure(s.logger, plan, "render", err)
		return fmt.Errorf(string(ErrInternal), err)
	}
	names, deployErr := s.deploy(ctx, plan, rendered)
	if deployErr != nil {
		shared.LogDeployFailure(s.logger, plan, "deploy", deployErr)
		_ = s.applier.CleanupByPlanID(ctx, plan.ID)
		return deployErr
	}
	plan.RenderedPolicies = names
	return nil
}

// Without Kyverno (absent, or gone mid-reinstall) a plan records only: it keeps its policy names and
// is stored as recording, and the health loop deploys them once Kyverno serves the kind.
func (s *Service) deploy(
	ctx context.Context,
	plan *plans.ProtectionPlan,
	rendered []policiesv1.NamespacedValidatingPolicy,
) ([]string, error) {
	plan.Health = plans.HealthUnknown
	if s.presence.Available() {
		return s.applier.Deploy(ctx, rendered)
	}
	plan.Health = plans.HealthRecordingOnly
	names := make([]string, constants.DefaultInitValue, len(rendered))
	for i := range rendered {
		names = append(names, rendered[i].Name)
	}
	return names, nil
}

func (s *Service) rollbackOnPersistFailure(ctx context.Context, plan *plans.ProtectionPlan) {
	if len(plan.RenderedPolicies) == constants.DefaultInitValue {
		return
	}
	s.cleanup(ctx, "rollback", plan.ID)
}

func (s *Service) markFailedRemote(plan *plans.ProtectionPlan, reason string) error {
	now := s.clock().Format(globalshared.DefaultTimeFormat)
	if err := s.exporter.PatchRawOrError(SystemActor, plan.ID, BuildFailedPatch(reason, now)); err != nil {
		return err
	}
	return errors.New(reason)
}

func (s *Service) ensureNameAvailable(name, excludePlanID string) error {
	existing, err := s.exporter.List()
	if err != nil {
		return err
	}
	return validation.UniqueName(existing, name, excludePlanID)
}

// These three clear renderedPolicies, which the typed patch drops as an empty slice, so they
// go through the raw patch instead.
func BuildCancelPatch(userID, reason, now string) map[string]any {
	return map[string]any{
		FieldPhase:            plans.PhaseCanceled,
		FieldReason:           stringOrDefault(reason, ReasonCanceledByUser),
		FieldRenderedPolicies: []string{},
		FieldTerminatedAt:     now,
		FieldTerminatedBy:     userID,
		FieldLastUpdatedAt:    now,
		FieldLastUpdatedBy:    userID,
		FieldHealth:           plans.HealthUnknown,
	}
}

func BuildTerminatePatch(now string) map[string]any {
	return map[string]any{
		FieldPhase:            plans.PhaseTerminated,
		FieldReason:           ReasonExpired,
		FieldRenderedPolicies: []string{},
		FieldTerminatedAt:     now,
		FieldTerminatedBy:     SystemActor,
		FieldLastUpdatedAt:    now,
		FieldLastUpdatedBy:    SystemActor,
		FieldHealth:           plans.HealthUnknown,
	}
}

// An active plan whose edited window now starts in the future is parked until the controller
// activates it at startAt.
func BuildScheduledPatch(userID, now string) map[string]any {
	return reactivateShape(plans.PhaseScheduled, nil, userID, now)
}

func BuildFailedPatch(reason, now string) map[string]any {
	return map[string]any{
		FieldPhase:            plans.PhaseFailed,
		FieldReason:           reason,
		FieldRenderedPolicies: []string{},
		FieldLastUpdatedAt:    now,
		FieldLastUpdatedBy:    SystemActor,
		FieldHealth:           plans.HealthUnknown,
	}
}

func (s *Service) resolveScope(
	ctx context.Context,
	scopeType string,
	applicationIDs []string,
) (map[string]policies.ResolvedApp, error) {
	if scopeType != plans.ScopeTypeApplications {
		return nil, nil
	}
	resolved, missing, err := s.resolveApps(ctx, applicationIDs)
	if err != nil {
		return nil, err
	}
	if len(missing) > constants.DefaultInitValue {
		return nil, validation.Invalidf(string(ErrMissingApplications), missing)
	}
	if ignored := applications.Unprotectable(resolved, applicationIDs); len(ignored) > constants.DefaultInitValue {
		return nil, validation.Invalidf(string(ErrIgnoredApplications), ignored)
	}
	return resolved, nil
}

func cancellable(phase string) bool {
	return phase == plans.PhaseActive ||
		phase == plans.PhaseScheduled ||
		phase == plans.PhaseFailed ||
		phase == plans.PhasePendingApproval
}

func reactivatable(phase string) bool {
	return phase == plans.PhaseCanceled ||
		phase == plans.PhaseTerminated ||
		phase == plans.PhaseFailed
}

func shouldRender(plan *plans.ProtectionPlan) bool {
	return plan.Phase == plans.PhaseActive
}

func toPolicies(items []planseps.PolicyRequest) []plans.ProtectionPlanPolicy {
	out := make([]plans.ProtectionPlanPolicy, constants.DefaultInitValue, len(items))
	for _, item := range items {
		out = append(out, plans.ProtectionPlanPolicy{TemplateID: item.TemplateID, Params: item.Params})
	}
	return out
}

func toTimeRange(tr *planseps.TimeRangeRequest) *plans.ProtectionPlanTimeRange {
	if tr == nil {
		return nil
	}
	return &plans.ProtectionPlanTimeRange{StartAt: tr.StartAt, EndAt: tr.EndAt}
}

func toCreateRequest(plan *plans.ProtectionPlan) planseps.CreateProtectionPlanRequest {
	return planseps.CreateProtectionPlanRequest{
		ID:          plan.ID,
		Name:        plan.Name,
		Description: plan.Description,
		Severity:    plan.Severity,
		Priority:    plan.Priority,
		Scope: planseps.ScopeRequest{
			Type:            plan.Scope.Type,
			ApplicationRefs: plan.Scope.ApplicationRefs,
			Namespaces:      plan.Scope.Namespaces,
			Exclusions:      plan.Scope.Exclusions,
		},
		Policies:         toPolicyRequests(plan.Policies),
		Mode:             plan.Mode,
		TimeMode:         plan.TimeMode,
		TimeRange:        fromTimeRange(plan.TimeRange),
		Repeat:           plan.Repeat,
		Phase:            plan.Phase,
		Reason:           plan.Reason,
		RenderedPolicies: plan.RenderedPolicies,
		CreatedAt:        plan.CreatedAt,
		CreatedBy:        plan.CreatedBy,
		LastUpdatedAt:    plan.LastUpdatedAt,
		LastUpdatedBy:    plan.LastUpdatedBy,
		StartedAt:        plan.StartedAt,
		StartedBy:        plan.StartedBy,
		TerminatedAt:     plan.TerminatedAt,
		TerminatedBy:     plan.TerminatedBy,
		Window:           fromTimeRange(plan.Window),
		ParticipantRefs:  plan.ParticipantRefs,
		EnvironmentRef:   plan.EnvironmentRef,
		KindRef:          plan.KindRef,
		TagRefs:          plan.TagRefs,
		ApprovalMode:     plan.ApprovalMode,
		Approval:         toApprovalRequest(plan.Approval),
		Health:           plan.Health,
		HealthCheckedAt:  plan.HealthCheckedAt,
		HealthDetail:     health.ToDetailRequests(plan.HealthDetail),
	}
}

func toPolicyRequests(items []plans.ProtectionPlanPolicy) []planseps.PolicyRequest {
	out := make([]planseps.PolicyRequest, constants.DefaultInitValue, len(items))
	for _, item := range items {
		out = append(out, planseps.PolicyRequest{TemplateID: item.TemplateID, Params: item.Params})
	}
	return out
}

func toApprovalRequest(a *plans.ProtectionPlanApproval) *planseps.ApprovalRequest {
	if a == nil {
		return nil
	}
	history := make([]planseps.ApprovalEventRequest, constants.DefaultInitValue, len(a.History))
	for _, e := range a.History {
		history = append(history, planseps.ApprovalEventRequest{Event: e.Event, By: e.By, At: e.At, Comment: e.Comment})
	}
	return &planseps.ApprovalRequest{
		State:       a.State,
		RequestedBy: a.RequestedBy,
		RequestedAt: a.RequestedAt,
		DecidedBy:   a.DecidedBy,
		DecidedAt:   a.DecidedAt,
		Comment:     a.Comment,
		History:     history,
	}
}

func fromTimeRange(tr *plans.ProtectionPlanTimeRange) *planseps.TimeRangeRequest {
	if tr == nil {
		return nil
	}
	return &planseps.TimeRangeRequest{StartAt: tr.StartAt, EndAt: tr.EndAt}
}

func ptrString(s string) *string { return &s }

func stringOrDefault(value, fallback string) string {
	if value == constants.EmptyString {
		return fallback
	}
	return value
}
