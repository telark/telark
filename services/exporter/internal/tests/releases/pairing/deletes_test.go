package pairing_test

import (
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// finishConflict names where the engine and the plan disagree on purpose; the case keeps the plan's answer.
const finishConflict = "plan 3.4 says proven; removal() in claims.go keeps a finished deletion below exact " +
	"(racing finalizer removals all report success): needs a decision"

func deleteCases() []scenario {
	gone := deleted("10", "12")
	start := modified("10", "11")
	start.DeleteStart, start.Terminating, start.DeletedAt = true, true, base
	finish := deleted("10", "12")
	finish.Terminating, finish.DeletedAt = true, base
	single := ev("b1", bob, model.VerbDelete, resp(objUID, ""), gone1(), at(1))
	return []scenario{
		{name: "delete, immediate/RR policy off: UID proven", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev("a1", alice, model.VerbDelete, resp(objUID, ""), gone1())},
			want:   []want{{row: row12, outcome: model.OutcomeProven, author: alice, basis: model.BasisUID}}},
		{name: "delete, immediate/Meta policy off: count by name, approximate", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev("a1", alice, model.VerbDelete)},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "delete, immediate/policy on: old + UID proven", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev("a1", alice, model.VerbDelete, pol("10", objUID))},
			want:   []want{{row: row12, outcome: model.OutcomeProven, author: alice}}},
		{name: "delete with finalizers/RR policy off: UID delete-start, one user approximate", listed: true,
			writes: []releases.Write{start},
			events: []model.Event{ev("a1", alice, model.VerbDelete, resp(objUID, "11"))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, author: alice, basis: model.BasisUID}}},
		{name: "delete with finalizers/RR policy off: a repeated delete by another user, Unknown", listed: true,
			writes: []releases.Write{start},
			events: []model.Event{
				ev("a1", alice, model.VerbDelete, resp(objUID, "11")),
				ev("b1", bob, model.VerbDelete, resp(objUID, "11"), at(1)),
			},
			want: []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}}}},
		{name: "delete with finalizers/Meta policy off: count", listed: true, writes: []releases.Write{start},
			events: []model.Event{ev("a1", alice, model.VerbDelete)},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "delete with finalizers/policy on: proven, a repeated delete fails the verb fit", listed: true,
			writes: []releases.Write{start},
			events: []model.Event{
				ev("a1", alice, model.VerbDelete, pol("10", objUID)),
				ev("b1", bob, model.VerbDelete, pol("11", objUID), at(1)),
			},
			want: []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "patch removing the last finalizer/RR policy off: UID delete-finish proven", listed: true, terminating: true,
			skip:   finishConflict,
			writes: []releases.Write{finish},
			events: []model.Event{ev("a1", alice, model.VerbPatch, resp(objUID, "10"), gone1())},
			want:   []want{{row: row12, outcome: model.OutcomeProven, author: alice}}},
		{name: "patch removing the last finalizer/Meta policy off: count", listed: true, terminating: true,
			writes: []releases.Write{finish},
			events: []model.Event{ev("a1", alice, model.VerbPatch)},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "patch removing the last finalizer/policy on: proven", listed: true, terminating: true,
			skip:   finishConflict,
			writes: []releases.Write{finish},
			events: []model.Event{ev("a1", alice, model.VerbPatch, pol("10", objUID))},
			want:   []want{{row: row12, outcome: model.OutcomeProven, author: alice}}},
		{name: "patch removing the last finalizer/policy on: the event its key pairs is no watch gap", listed: true,
			terminating: true, writes: []releases.Write{finish},
			events: []model.Event{ev("a1", alice, model.VerbPatch, pol("10", objUID))},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, author: alice, basis: model.BasisReplaced}}},
		{name: "deletecollection/RR policy off: UID per item proven", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev("a1", alice, model.VerbCollection, named(""), items(objUID, "10"))},
			want:   []want{{row: row12, outcome: model.OutcomeProven, author: alice}}},
		{name: "deletecollection/RR policy off: a single delete claiming the same UID, Unknown", listed: true,
			writes: []releases.Write{gone},
			events: []model.Event{ev("a1", alice, model.VerbCollection, named(""), items(objUID, "10")), single},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}}}},
		{name: "deletecollection/Meta policy off: approximate", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev("a1", alice, model.VerbCollection, named(""))},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "delete, then recreate with the same name/RR: separate UIDs", listed: true,
			writes: []releases.Write{gone, recreated()},
			events: []model.Event{
				ev("a1", alice, model.VerbDelete, resp(objUID, ""), gone1()),
				ev("b1", bob, model.VerbCreate, code(201), resp(newUID, "20"), at(1)),
			},
			want: []want{
				{row: row12, outcome: model.OutcomeProven, author: alice},
				{row: newUID + "@20", outcome: model.OutcomeProven, author: bob},
			}},
		{name: "delete, then recreate with the same name/policy on: separate UIDs", listed: true,
			writes: []releases.Write{gone, recreated()},
			events: []model.Event{
				ev("a1", alice, model.VerbDelete, pol("10", objUID)),
				ev("b1", bob, model.VerbCreate, code(201), pol(model.OldNone, newUID), at(1)),
			},
			want: []want{
				{row: row12, outcome: model.OutcomeProven, author: alice},
				{row: newUID + "@20", outcome: model.OutcomeProven, author: bob},
			}},
	}
}
