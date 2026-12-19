package planapproval

import (
	stderrors "errors"
	"strings"
	"testing"
	"time"

	apiconstants "github.com/telark/telark/internal/api/constants"
	planseps "github.com/telark/telark/internal/api/endpoints/plans"
	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/plans"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/validation"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const (
	stagingEnvironmentRef = "cat-00002-0001-0002"
	requester             = "user-req"
	approver              = "user-app"
	requestedAt           = "2026-01-01T00:00:00Z"
	decidedAt             = "2026-01-02T00:00:00Z"
	commentText           = "looks fine"
	approvalPatchKeys     = 7
	overflowHistoryLen    = plans.ApprovalHistoryMax + 1
	pastStart             = "2020-01-01T00:00:00Z"
	futureStart           = "2999-01-01T00:00:00Z"
	futureEnd             = "2999-01-02T00:00:00Z"
	singleEvent           = 1
	labelState            = "state"
	labelLastEvent        = "last event"
	labelDecidedBy        = "decidedBy"
	labelHistoryLen       = "history len"
	labelPhase            = "phase"
	labelRequestedBy      = "requestedBy"
)

var testNow = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

func strptr(s string) *string { return &s }

func pendingPlan() *plans.ProtectionPlan {
	return &plans.ProtectionPlan{
		ID:           "plan-1",
		Phase:        plans.PhasePendingApproval,
		ApprovalMode: plans.ApprovalModeRequired,
		Approval: &plans.ProtectionPlanApproval{
			State:       plans.ApprovalStatePending,
			RequestedBy: requester,
			RequestedAt: requestedAt,
			History: []plans.ProtectionPlanApprovalEvent{
				{Event: plans.ApprovalEventRequested, By: requester, At: requestedAt},
			},
		},
	}
}

func approvalOf(t *testing.T, patch map[string]any) map[string]any {
	t.Helper()
	approval, ok := patch[protection.FieldApproval].(map[string]any)
	if !ok {
		t.Fatalf("approval = %v, want a map", patch[protection.FieldApproval])
	}
	return approval
}

func historyOf(t *testing.T, approval map[string]any) []plans.ProtectionPlanApprovalEvent {
	t.Helper()
	history, ok := approval[protection.FieldApprovalHistory].([]plans.ProtectionPlanApprovalEvent)
	if !ok {
		t.Fatalf("history = %v, want a typed slice", approval[protection.FieldApprovalHistory])
	}
	return history
}

func requireNil(t *testing.T, patch map[string]any, key string) {
	t.Helper()
	value, present := patch[key]
	if !present {
		t.Fatalf("%s missing from patch", key)
	}
	if value != nil {
		t.Fatalf("%s = %v, want nil", key, value)
	}
}

// The requester cannot lower the gate: Production always requires approval, and a client-sent
// automatic counts only from an Owner. The old "explicit automatic on production wins" case
// asserted the bypass this replaces.
func TestResolveApprovalMode(t *testing.T) {
	automatic, required := strptr(plans.ApprovalModeAutomatic), strptr(plans.ApprovalModeRequired)
	prod := apiconstants.CategoryIDEnvProduction
	cases := []struct {
		name  string
		req   *string
		env   string
		owner bool
		want  string
	}{
		{"contributor automatic on production", automatic, prod, false, plans.ApprovalModeRequired},
		{"owner automatic on production", automatic, prod, true, plans.ApprovalModeRequired},
		{"contributor required on staging", required, stagingEnvironmentRef, false, plans.ApprovalModeRequired},
		{"contributor automatic on staging", automatic, stagingEnvironmentRef, false, plans.ApprovalModeAutomatic},
		{"owner required on staging", required, stagingEnvironmentRef, true, plans.ApprovalModeRequired},
		{"nil on production derives required", nil, prod, false, plans.ApprovalModeRequired},
		{"nil on staging derives automatic", nil, stagingEnvironmentRef, false, plans.ApprovalModeAutomatic},
		{"nil without environment derives automatic", nil, constants.EmptyString, false, plans.ApprovalModeAutomatic},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testutil.Equal(t, "mode", protection.ResolveApprovalMode(c.req, c.env, c.owner, false), c.want)
			// Single-admin mode: whatever the request, the environment or the caller, no approval is required.
			testutil.Equal(t, "single-admin mode", protection.ResolveApprovalMode(c.req, c.env, c.owner, true),
				plans.ApprovalModeAutomatic)
		})
	}
	testutil.Equal(t, "effective empty", protection.EffectiveApprovalMode(constants.EmptyString), plans.ApprovalModeAutomatic)
	testutil.Equal(t, "effective required", protection.EffectiveApprovalMode(plans.ApprovalModeRequired), plans.ApprovalModeRequired)
	testutil.Equal(t, "requires legacy", protection.RequiresApproval(&plans.ProtectionPlan{}), false)
	testutil.Equal(t, "requires required", protection.RequiresApproval(&plans.ProtectionPlan{ApprovalMode: plans.ApprovalModeRequired}), true)
}

func TestInitialPhaseParksRequiredPlans(t *testing.T) {
	now := testNow

	required := &plans.ProtectionPlan{CreatedBy: requester, ApprovalMode: plans.ApprovalModeRequired}
	protection.InitialPhase(required, now)
	testutil.Equal(t, "required phase", required.Phase, plans.PhasePendingApproval)
	if required.Approval == nil {
		t.Fatal("required plan must carry an approval request")
	}
	testutil.Equal(t, labelState, required.Approval.State, plans.ApprovalStatePending)
	testutil.Equal(t, "requestedBy", required.Approval.RequestedBy, requester)
	testutil.Equal(t, labelHistoryLen, len(required.Approval.History), singleEvent)
	if required.StartedAt != nil || required.StartedBy != nil {
		t.Fatal("pending plan must not be started")
	}

	automatic := &plans.ProtectionPlan{CreatedBy: requester}
	protection.InitialPhase(automatic, now)
	testutil.Equal(t, "automatic phase", automatic.Phase, plans.PhaseActive)
	if automatic.StartedAt == nil || automatic.StartedBy == nil || *automatic.StartedBy != requester {
		t.Fatal("active plan must be started by its creator")
	}
	if automatic.Approval != nil {
		t.Fatal("automatic plan must not carry an approval request")
	}

	scheduled := &plans.ProtectionPlan{
		CreatedBy: requester,
		TimeMode:  plans.TimeModeTimeRange,
		TimeRange: &plans.ProtectionPlanTimeRange{StartAt: futureStart, EndAt: futureEnd},
	}
	protection.InitialPhase(scheduled, now)
	testutil.Equal(t, "scheduled phase", scheduled.Phase, plans.PhaseScheduled)
}

// A series starts active only inside a window and carries the window it is in or waits for, even
// while it waits for approval. Its series never ends, so it is never expired.
func TestInitialPhaseStampsTheSeriesWindow(t *testing.T) {
	// testNow is Thursday 2026-01-01 09:00 in Tokyo.
	const tokyoTen, tokyoEightUTC, tokyoTenUTC = "10:00", "2025-12-31T23:00:00Z", "2026-01-01T01:00:00Z"
	series := func(startTime, endTime, mode string) *plans.ProtectionPlan {
		return &plans.ProtectionPlan{
			CreatedBy:    requester,
			ApprovalMode: mode,
			TimeMode:     plans.TimeModeRepeating,
			Repeat:       &plans.ProtectionPlanRepeat{Days: []string{"thu"}, StartTime: startTime, EndTime: endTime, TimeZone: "Asia/Tokyo"},
		}
	}
	cases := []struct {
		name              string
		plan              *plans.ProtectionPlan
		phase, start, end string
	}{
		{"inside a window", series("08:00", tokyoTen, plans.ApprovalModeAutomatic), plans.PhaseActive,
			tokyoEightUTC, tokyoTenUTC},
		{"between windows", series(tokyoTen, "11:00", plans.ApprovalModeAutomatic), plans.PhaseScheduled,
			tokyoTenUTC, "2026-01-01T02:00:00Z"},
		{"awaiting approval", series("08:00", tokyoTen, plans.ApprovalModeRequired), plans.PhasePendingApproval,
			tokyoEightUTC, tokyoTenUTC},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			protection.InitialPhase(c.plan, testNow)
			testutil.Equal(t, labelPhase, c.plan.Phase, c.phase)
			if c.plan.Window == nil || c.plan.Window.StartAt != c.start || c.plan.Window.EndAt != c.end {
				t.Fatalf("window = %+v, want %s → %s", c.plan.Window, c.start, c.end)
			}
			testutil.Equal(t, "started", c.plan.StartedAt != nil, c.phase == plans.PhaseActive)
			_, expired := protection.WindowPhase(c.plan, testNow.AddDate(constants.DefaultAddValue, 0, 0))
			testutil.Equal(t, "expired", expired, false)
		})
	}
}

func TestBuildApprovePatchActiveAndScheduled(t *testing.T) {
	plan := pendingPlan()
	plan.RenderedPolicies = []string{"pol-1"}

	active := protection.BuildApprovePatch(plan, plans.PhaseActive, approver, strptr(commentText), decidedAt)
	testutil.Equal(t, "active phase", active[protection.FieldPhase], any(plans.PhaseActive))
	testutil.Equal(t, "startedAt", active[protection.FieldStartedAt], any(decidedAt))
	testutil.Equal(t, "startedBy", active[protection.FieldStartedBy], any(approver))
	testutil.Equal(t, "lastUpdatedBy", active[protection.FieldLastUpdatedBy], any(approver))
	testutil.Equal(t, "health", active[protection.FieldHealth], any(plans.HealthUnknown))
	requireNil(t, active, protection.FieldReason)
	requireNil(t, active, protection.FieldTerminatedAt)
	requireNil(t, active, protection.FieldTerminatedBy)
	rendered, ok := active[protection.FieldRenderedPolicies].([]string)
	testutil.Equal(t, "rendered typed", ok, true)
	testutil.Equal(t, "rendered len", len(rendered), singleEvent)
	approval := approvalOf(t, active)
	testutil.Equal(t, labelState, approval[protection.FieldApprovalState], any(plans.ApprovalStateApproved))
	testutil.Equal(t, labelDecidedBy, approval[protection.FieldApprovalDecidedBy], any(approver))
	testutil.Equal(t, "decidedAt", approval[protection.FieldApprovalDecidedAt], any(decidedAt))
	testutil.Equal(t, "comment", approval[protection.FieldApprovalComment], any(commentText))
	testutil.Equal(t, "requestedBy kept", approval[protection.FieldApprovalRequestedBy], any(requester))
	history := historyOf(t, approval)
	testutil.Equal(t, labelHistoryLen, len(history), len(plan.Approval.History)+constants.DefaultAddValue)
	testutil.Equal(t, labelLastEvent, history[len(history)-constants.DefaultAddValue].Event, plans.ApprovalEventApproved)

	scheduled := protection.BuildApprovePatch(plan, plans.PhaseScheduled, approver, nil, decidedAt)
	testutil.Equal(t, "scheduled phase", scheduled[protection.FieldPhase], any(plans.PhaseScheduled))
	requireNil(t, scheduled, protection.FieldStartedAt)
	requireNil(t, scheduled, protection.FieldStartedBy)
	requireNil(t, approvalOf(t, scheduled), protection.FieldApprovalComment)

	plan.Health = plans.HealthRecordingOnly
	recording := protection.BuildApprovePatch(plan, plans.PhaseActive, approver, nil, decidedAt)
	testutil.Equal(t, "health deployed without Kyverno", recording[protection.FieldHealth], any(plans.HealthRecordingOnly))
}

func TestBuildRejectPatch(t *testing.T) {
	plan := pendingPlan()
	patch := protection.BuildRejectPatch(plan, approver, commentText, decidedAt)
	testutil.Equal(t, "phase", patch[protection.FieldPhase], any(plans.PhaseCanceled))
	testutil.Equal(t, "reason", patch[protection.FieldReason], any(commentText))
	testutil.Equal(t, "terminatedBy", patch[protection.FieldTerminatedBy], any(approver))
	testutil.Equal(t, "terminatedAt", patch[protection.FieldTerminatedAt], any(decidedAt))
	approval := approvalOf(t, patch)
	testutil.Equal(t, labelState, approval[protection.FieldApprovalState], any(plans.ApprovalStateRejected))
	testutil.Equal(t, labelDecidedBy, approval[protection.FieldApprovalDecidedBy], any(approver))
	testutil.Equal(t, "comment", approval[protection.FieldApprovalComment], any(commentText))
	history := historyOf(t, approval)
	testutil.Equal(t, labelLastEvent, history[len(history)-constants.DefaultAddValue].Event, plans.ApprovalEventRejected)
}

func TestBuildPendingPatchClearsDecision(t *testing.T) {
	plan := pendingPlan()
	plan.Phase = plans.PhaseCanceled
	plan.Approval.State = plans.ApprovalStateRejected
	plan.Approval.DecidedBy = strptr(approver)
	plan.Approval.DecidedAt = strptr(decidedAt)
	plan.Approval.Comment = strptr(commentText)

	patch := protection.BuildPendingPatch(plan, approver, decidedAt)
	testutil.Equal(t, "phase", patch[protection.FieldPhase], any(plans.PhasePendingApproval))
	testutil.Equal(t, "health", patch[protection.FieldHealth], any(plans.HealthUnknown))
	for _, key := range []string{
		protection.FieldReason,
		protection.FieldTerminatedAt,
		protection.FieldTerminatedBy,
		protection.FieldStartedAt,
		protection.FieldStartedBy,
	} {
		requireNil(t, patch, key)
	}
	rendered, ok := patch[protection.FieldRenderedPolicies].([]string)
	testutil.Equal(t, "rendered typed", ok, true)
	testutil.Equal(t, "rendered empty", len(rendered), constants.DefaultInitValue)

	approval := approvalOf(t, patch)
	testutil.Equal(t, labelState, approval[protection.FieldApprovalState], any(plans.ApprovalStatePending))
	testutil.Equal(t, "requestedBy", approval[protection.FieldApprovalRequestedBy], any(approver))
	testutil.Equal(t, "requestedAt", approval[protection.FieldApprovalRequestedAt], any(decidedAt))
	requireNil(t, approval, protection.FieldApprovalDecidedBy)
	requireNil(t, approval, protection.FieldApprovalDecidedAt)
	requireNil(t, approval, protection.FieldApprovalComment)
	history := historyOf(t, approval)
	testutil.Equal(t, "history kept + requested", len(history), len(plan.Approval.History)+constants.DefaultAddValue)
	testutil.Equal(t, labelLastEvent, history[len(history)-constants.DefaultAddValue].Event, plans.ApprovalEventRequested)
}

func TestApprovalPatchValueAlwaysSevenKeys(t *testing.T) {
	bare := protection.ApprovalPatchValue(&plans.ProtectionPlanApproval{
		State:       plans.ApprovalStatePending,
		RequestedBy: requester,
		RequestedAt: requestedAt,
	})
	testutil.Equal(t, "bare keys", len(bare), approvalPatchKeys)
	requireNil(t, bare, protection.FieldApprovalDecidedBy)
	requireNil(t, bare, protection.FieldApprovalDecidedAt)
	requireNil(t, bare, protection.FieldApprovalComment)
	testutil.Equal(t, "bare history len", len(historyOf(t, bare)), constants.DefaultInitValue)

	full := pendingPlan().Approval
	full.DecidedBy = strptr(approver)
	full.DecidedAt = strptr(decidedAt)
	full.Comment = strptr(commentText)
	value := protection.ApprovalPatchValue(full)
	testutil.Equal(t, "full keys", len(value), approvalPatchKeys)
	testutil.Equal(t, labelDecidedBy, value[protection.FieldApprovalDecidedBy], any(approver))
	testutil.Equal(t, labelHistoryLen, len(historyOf(t, value)), len(full.History))
}

func TestAppendApprovalEventCaps(t *testing.T) {
	var history []plans.ProtectionPlanApprovalEvent
	for i := range overflowHistoryLen {
		at := time.Unix(int64(i), 0).UTC().Format(time.RFC3339)
		history = protection.AppendApprovalEvent(history, plans.ApprovalEventRequested, requester, at, nil)
	}
	testutil.Equal(t, "capped len", len(history), plans.ApprovalHistoryMax)
	testutil.Equal(t, "oldest dropped", history[constants.DefaultInitValue].At, time.Unix(1, 0).UTC().Format(time.RFC3339))
	newest := history[len(history)-constants.DefaultAddValue]
	testutil.Equal(t, "newest kept", newest.At, time.Unix(plans.ApprovalHistoryMax, 0).UTC().Format(time.RFC3339))

	withComment := protection.AppendApprovalEvent(
		nil, plans.ApprovalEventRejected, approver, decidedAt, strptr(commentText))
	testutil.Equal(t, "comment kept", *withComment[constants.DefaultInitValue].Comment, commentText)
}

func planIn(phase, mode string, approval *plans.ProtectionPlanApproval) *plans.ProtectionPlan {
	return &plans.ProtectionPlan{Phase: phase, ApprovalMode: mode, Approval: approval}
}

func TestActivatable(t *testing.T) {
	approved := &plans.ProtectionPlanApproval{State: plans.ApprovalStateApproved}
	pending := &plans.ProtectionPlanApproval{State: plans.ApprovalStatePending}
	cases := []struct {
		name string
		plan *plans.ProtectionPlan
		want bool
	}{
		{"legacy scheduled", planIn(plans.PhaseScheduled, constants.EmptyString, nil), true},
		{"automatic scheduled", planIn(plans.PhaseScheduled, plans.ApprovalModeAutomatic, nil), true},
		{"required approved scheduled", planIn(plans.PhaseScheduled, plans.ApprovalModeRequired, approved), true},
		{"required pending scheduled", planIn(plans.PhaseScheduled, plans.ApprovalModeRequired, pending), false},
		{"required no approval scheduled", planIn(plans.PhaseScheduled, plans.ApprovalModeRequired, nil), false},
		{"pending phase", planIn(plans.PhasePendingApproval, plans.ApprovalModeRequired, approved), false},
		{"canceled phase", planIn(plans.PhaseCanceled, constants.EmptyString, nil), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testutil.Equal(t, "activatable", protection.Activatable(c.plan), c.want)
		})
	}
}

func decide(decision, at string, comment *string) planseps.DecideProtectionPlanRequest {
	return planseps.DecideProtectionPlanRequest{Decision: decision, RequestedAt: at, Comment: comment}
}

func invalid(msg errors.Error) error { return validation.Invalid(string(msg)) }

type decisionCase struct {
	name       string
	plan       *plans.ProtectionPlan
	decider    string
	req        planseps.DecideProtectionPlanRequest
	wantErr    error
	validation bool
}

func decisionCases() []decisionCase {
	notPending := pendingPlan()
	notPending.Phase = plans.PhaseActive
	noApproval := pendingPlan()
	noApproval.Approval = nil
	approve := decide(protection.DecisionApproved, requestedAt, nil)
	reject := decide(protection.DecisionRejected, requestedAt, strptr(commentText))
	longComment := strings.Repeat("x", protection.ApprovalCommentMax+constants.DefaultAddValue)

	return []decisionCase{
		{"approve ok", pendingPlan(), approver, approve, nil, false},
		{"reject ok", pendingPlan(), approver, reject, nil, false},
		{"not pending phase", notPending, approver, approve, protection.ErrDecisionNotPending, false},
		{"nil approval", noApproval, approver, approve, protection.ErrDecisionNotPending, false},
		{
			"requestedAt missing", pendingPlan(), approver,
			decide(protection.DecisionApproved, constants.EmptyString, nil),
			invalid(protection.ErrApprovalRequestedAtRequired), true,
		},
		{
			"stale fingerprint", pendingPlan(), approver,
			decide(protection.DecisionApproved, decidedAt, nil),
			protection.ErrDecisionStale, false,
		},
		{"self decision", pendingPlan(), requester, approve, protection.ErrDecisionSelf, false},
		{
			"invalid decision", pendingPlan(), approver,
			decide("maybe", requestedAt, nil),
			invalid(protection.ErrApprovalInvalidDecision), true,
		},
		{
			"reject without comment", pendingPlan(), approver,
			decide(protection.DecisionRejected, requestedAt, nil),
			invalid(protection.ErrApprovalCommentRequired), true,
		},
		{
			"reject empty comment", pendingPlan(), approver,
			decide(protection.DecisionRejected, requestedAt, strptr(constants.EmptyString)),
			invalid(protection.ErrApprovalCommentRequired), true,
		},
		{
			"comment too long", pendingPlan(), approver,
			decide(protection.DecisionApproved, requestedAt, &longComment),
			invalid(protection.ErrApprovalCommentTooLong), true,
		},
	}
}

func TestValidateDecision(t *testing.T) {
	for _, c := range decisionCases() {
		t.Run(c.name, func(t *testing.T) {
			err := protection.ValidateDecision(c.plan, c.decider, c.req)
			if c.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("want %v, got nil", c.wantErr)
			}
			testutil.Equal(t, "validation error", validation.IsValidation(err), c.validation)
			if c.validation {
				testutil.Equal(t, "message", err.Error(), c.wantErr.Error())
				return
			}
			testutil.Equal(t, "typed error", stderrors.Is(err, c.wantErr), true)
		})
	}
}

// The F2 bypass: a Contributor sending approvalMode=automatic on a Production plan must still be
// parked for an approver instead of deploying on the spot.
func TestContributorAutomaticOnProductionIsParked(t *testing.T) {
	plan := &plans.ProtectionPlan{
		CreatedBy:      requester,
		EnvironmentRef: apiconstants.CategoryIDEnvProduction,
		ApprovalMode:   protection.ResolveApprovalMode(strptr(plans.ApprovalModeAutomatic), apiconstants.CategoryIDEnvProduction, false, false),
	}
	protection.InitialPhase(plan, testNow)
	testutil.Equal(t, labelPhase, plan.Phase, plans.PhasePendingApproval)
	testutil.Equal(t, "started", plan.StartedAt == nil, true)
}

func TestApprovalRequestersSinceLastApproval(t *testing.T) {
	const (
		reactivator = "user-reactivator"
		editor      = "user-editor"
		earlier     = "user-earlier"
	)
	cases := []struct {
		name    string
		history []plans.ProtectionPlanApprovalEvent
		blocked []string
		allowed []string
	}{
		{
			"cancel then reactivation by another user blocks both",
			[]plans.ProtectionPlanApprovalEvent{
				{Event: plans.ApprovalEventRequested, By: requester},
				{Event: plans.ApprovalEventRequested, By: reactivator},
			},
			[]string{requester, reactivator},
			[]string{approver},
		},
		{
			"material edit while canceled blocks the editor",
			[]plans.ProtectionPlanApprovalEvent{
				{Event: plans.ApprovalEventRequested, By: requester},
				{Event: plans.ApprovalEventRejected, By: approver},
				{Event: plans.ApprovalEventRequested, By: editor},
				{Event: plans.ApprovalEventRequested, By: reactivator},
			},
			[]string{requester, editor, reactivator},
			[]string{approver},
		},
		{
			"an approval resets the set",
			[]plans.ProtectionPlanApprovalEvent{
				{Event: plans.ApprovalEventRequested, By: earlier},
				{Event: plans.ApprovalEventApproved, By: approver},
				{Event: plans.ApprovalEventRequested, By: reactivator},
			},
			[]string{reactivator},
			[]string{earlier},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan := pendingPlan()
			plan.Approval.RequestedBy = c.history[len(c.history)-1].By
			plan.Approval.History = c.history
			req := planseps.DecideProtectionPlanRequest{Decision: protection.DecisionApproved, RequestedAt: requestedAt}
			for _, user := range c.blocked {
				testutil.Equal(t, user+" blocked", stderrors.Is(protection.ValidateDecision(plan, user, req), protection.ErrDecisionSelf), true)
			}
			for _, user := range c.allowed {
				testutil.Equal(t, user+" allowed", protection.ValidateDecision(plan, user, req) == nil, true)
			}
		})
	}
}

func TestRecordEditorKeepsStateAndAppendsEditor(t *testing.T) {
	previous := pendingPlan().Approval
	recorded := protection.RecordEditor(previous, approver, decidedAt)
	testutil.Equal(t, labelState, recorded.State, previous.State)
	testutil.Equal(t, labelRequestedBy, recorded.RequestedBy, requester)
	testutil.Equal(t, labelHistoryLen, len(recorded.History), len(previous.History)+singleEvent)
	testutil.Equal(t, labelLastEvent, recorded.History[len(recorded.History)-1].By, approver)
	testutil.Equal(t, "previous untouched", len(previous.History), singleEvent)
}

// The mode reaches the update path through the service, and a service built without it stays strict.
func TestServiceCarriesSingleAdminMode(t *testing.T) {
	testutil.Equal(t, "unset", protection.NewService(protection.ServiceDeps{}).SingleAdmin(), false)
	testutil.Equal(t, "single-admin", protection.NewService(protection.ServiceDeps{SingleAdmin: true}).SingleAdmin(), true)
}
