package pairing_test

import (
	"net/http"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func deleteCases() []scenario {
	gone := deleted(v10)
	single := ev(eventB, bob, model.VerbDelete, resp(objUID, ""), gone1(), at(one))
	return []scenario{
		{name: "delete, immediate/RR policy off: UID proven", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev(eventA, alice, model.VerbDelete, resp(objUID, ""), gone1())},
			want:   []want{{row: row12, outcome: model.OutcomeProven, author: alice, basis: model.BasisUID}}},
		{name: "delete, immediate/RR policy off: answered with the object at the version of its deletion, proven", listed: true,
			writes: []releases.Write{gone}, events: []model.Event{ev(eventA, alice, model.VerbDelete, resp(objUID, v12))},
			want: []want{{row: row12, outcome: model.OutcomeProven, author: alice, basis: model.BasisUID}}},
		{name: "delete, immediate/policy on: answered with the object at the version of its deletion, proven", listed: true,
			writes: []releases.Write{gone}, events: []model.Event{ev(eventA, alice, model.VerbDelete, pol(v10, objUID), resp(objUID, v12))},
			want: []want{{row: row12, outcome: model.OutcomeProven, author: alice}}},
		{name: "delete, immediate/Meta policy off: count by name, approximate", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev(eventA, alice, model.VerbDelete)},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "delete, immediate/policy on: old + UID proven", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev(eventA, alice, model.VerbDelete, pol(v10, objUID))},
			want:   []want{{row: row12, outcome: model.OutcomeProven, author: alice}}},
		{name: "deletecollection/RR policy off: UID per item proven", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev(eventA, alice, model.VerbCollection, nameless(), items(v10))},
			want:   []want{{row: row12, outcome: model.OutcomeProven, author: alice}}},
		{name: "deletecollection/RR policy off: a single delete claiming the same UID, Unknown", listed: true,
			writes: []releases.Write{gone},
			events: []model.Event{ev(eventA, alice, model.VerbCollection, nameless(), items(v10)), single},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}}}},
		{name: "deletecollection/Meta policy off: approximate", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev(eventA, alice, model.VerbCollection, nameless())},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "delete, then recreate with the same name/RR: separate UIDs", listed: true,
			writes: []releases.Write{gone, recreated()},
			events: []model.Event{
				ev(eventA, alice, model.VerbDelete, resp(objUID, ""), gone1()),
				ev(eventB, bob, model.VerbCreate, code(http.StatusCreated), resp(newUID, v20), at(one)),
			},
			want: []want{
				{row: row12, outcome: model.OutcomeProven, author: alice},
				{row: row20, outcome: model.OutcomeProven, author: bob},
			}},
		{name: "delete, then recreate with the same name/policy on: separate UIDs", listed: true,
			writes: []releases.Write{gone, recreated()},
			events: []model.Event{
				ev(eventA, alice, model.VerbDelete, pol(v10, objUID)),
				ev(eventB, bob, model.VerbCreate, code(http.StatusCreated), pol(model.OldNone, newUID), at(one)),
			},
			want: []want{
				{row: row12, outcome: model.OutcomeProven, author: alice},
				{row: row20, outcome: model.OutcomeProven, author: bob},
			}},
	}
}

func pendingDeleteCases() []scenario {
	start := modified(v10, v11)
	start.DeleteStart, start.Terminating, start.DeletedAt = true, true, base
	finish := deleted(v10)
	finish.Terminating, finish.DeletedAt = true, base
	return []scenario{
		{name: "delete with finalizers/RR policy off: UID delete-start, one user approximate", listed: true,
			writes: []releases.Write{start},
			events: []model.Event{ev(eventA, alice, model.VerbDelete, resp(objUID, v11), marked())},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, author: alice, basis: model.BasisUID}}},
		{name: "delete with finalizers/RR policy off: a repeated delete by another user, Unknown", listed: true,
			writes: []releases.Write{start},
			events: []model.Event{
				ev(eventA, alice, model.VerbDelete, resp(objUID, v11), marked()),
				ev(eventB, bob, model.VerbDelete, resp(objUID, v11), marked(), at(one)),
			},
			want: []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}}}},
		{name: "delete with finalizers/Meta policy off: count", listed: true, writes: []releases.Write{start},
			events: []model.Event{ev(eventA, alice, model.VerbDelete)},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "delete with finalizers/policy on: proven, a repeated delete fails the verb fit", listed: true,
			writes: []releases.Write{start},
			events: []model.Event{
				ev(eventA, alice, model.VerbDelete, pol(v10, objUID)),
				ev(eventB, bob, model.VerbDelete, pol(v11, objUID), at(one)),
			},
			want: []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "patch removing the last finalizer/RR policy off: UID delete-finish approximate", listed: true, terminating: true,
			writes: []releases.Write{finish},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v10), gone1(), marked())},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}, note: model.NoteFinalizer}}},
		{name: "patch removing the last finalizer/Meta policy off: count", listed: true, terminating: true,
			writes: []releases.Write{finish},
			events: []model.Event{ev(eventA, alice, model.VerbPatch)},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "patch removing the last finalizer/policy on: approximate", listed: true, terminating: true,
			writes: []releases.Write{finish},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID))},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}, note: model.NoteFinalizer}}},
		{name: "patch removing the last finalizer/policy on: the event its key pairs is no watch gap", listed: true,
			terminating: true, writes: []releases.Write{finish},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID))},
			want:   []want{{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}, basis: model.BasisReplaced}}},
	}
}

// Carol asks for the deletion; alice and bob then race to remove the last finalizer.
func finalizerCases() []scenario {
	start := modified(v10, v11)
	start.DeleteStart, start.Terminating, start.DeletedAt = true, true, base
	finish := deleted(v11)
	finish.Terminating, finish.DeletedAt = true, base
	writes := []releases.Write{start, finish}
	half, skipped := modified(v10, v11), start
	half.Terminating, half.DeletedAt, skipped.Skipped = true, base, true
	asked := ev(eventC, carol, model.VerbDelete, pol(v10, objUID))
	lost := ev(eventA, alice, model.VerbPatch, pol(v11, objUID), at(secondWrite))
	raced := ev(eventB, bob, model.VerbPatch, pol(v11, objUID), at(secondWrite+one))
	started := want{row: row11, outcome: model.OutcomeProven, author: carol}
	return []scenario{
		{name: "last finalizer/policy on: two racing removals, the requester is shown apart", listed: true, writes: writes,
			events: []model.Event{asked, lost, raced},
			want: []want{started, {row: row12, outcome: model.OutcomeApproximate, requester: carol,
				candidates: []string{alice, bob}, note: model.NoteFinalizer}}},
		{name: "last finalizer/RR policy off: two racing removals, the requester is shown apart", listed: true, writes: writes,
			events: []model.Event{
				ev(eventC, carol, model.VerbDelete, resp(objUID, v11), marked()),
				ev(eventA, alice, model.VerbPatch, resp(objUID, v11), gone1(), marked(), at(secondWrite)),
				ev(eventB, bob, model.VerbPatch, resp(objUID, v11), gone1(), marked(), at(secondWrite+one)),
			},
			want: []want{{row: row11, outcome: model.OutcomeApproximate, author: carol},
				{row: row12, outcome: model.OutcomeApproximate, requester: carol, candidates: []string{alice, bob}}}},
		{name: "last finalizer/policy on: the real remover's event is lost, the other is no author", listed: true, writes: writes,
			events: []model.Event{asked, raced},
			want: []want{started, {row: row12, outcome: model.OutcomeApproximate, requester: carol,
				candidates: []string{bob}, note: model.NoteFinalizer}}},
		{name: "last finalizer/both: the answer to the last removal names the version before it, and did not make it", listed: true,
			terminating: true, writes: []releases.Write{half, finish},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v11, objUID), resp(objUID, v11), gone1(), marked(), at(secondWrite))},
			want: []want{{row: row11, outcome: model.OutcomeAuditGap},
				{row: row12, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "last finalizer/policy on: a delete that is no sure start still names who asked", listed: true,
			writes: []releases.Write{skipped, finish}, events: []model.Event{asked},
			want: []want{{row: row11, outcome: model.OutcomeApproximate, author: carol},
				{row: row12, outcome: model.OutcomeApproximate, requester: carol, candidates: []string{carol}}}},
		{name: "last finalizer/policy on: every removal lost is a gap, the requester still shown", listed: true, writes: writes,
			events: []model.Event{asked},
			want:   []want{started, {row: row12, outcome: model.OutcomeAuditGap, requester: carol}}},
	}
}
