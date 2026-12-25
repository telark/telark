package pairing_test

import (
	"net/http"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// Events that look like the maker of a write and are not, or not surely.
func refusedClaimCases() []scenario {
	w := []releases.Write{modified(v10, v11)}
	gap := []want{{row: row11, outcome: model.OutcomeAuditGap}}
	possible := func(row string, users ...string) []want {
		return []want{{row: row, outcome: model.OutcomeApproximate, candidates: users}}
	}
	return []scenario{
		{name: "claim/count: a request received after the write was seen", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, at(afterSkew))}, want: gap},
		{name: "claim/PUT that names another version than the replaced one", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v9))}, want: gap},
		{name: "claim/retried request that first saw the replaced version", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID), digits(digitsOf8And10...))}, want: gap},
		{name: "claim/request on an earlier object of the same name", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, "u0"))},
			want:   append([]want{{row: rowA, outcome: model.OutcomeWatchGap, author: alice}}, gap...)},
		{name: "claim/retried request that cannot have seen the replaced version", listed: true,
			writes: []releases.Write{modified(v10, v11), modified(v11, v12)},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v8, objUID), digits(digitsOf8And10...))},
			want:   append(possible(row11, alice), want{row: row12, outcome: model.OutcomeAuditGap})},
		{name: "claim/count: two requests for two writes, the first write gives way", listed: true,
			writes: []releases.Write{modified(v10, v11), modified(v11, v12)},
			events: []model.Event{ev(eventA, alice, model.VerbPatch), ev(eventB, bob, model.VerbPatch, at(beforeSkew))},
			want:   append(possible(row11, alice, bob), possible(row12, alice, bob)...)},
		{name: "claim/count: a request of another field manager is no candidate", listed: true,
			writes: []releases.Write{modified(v10, v11, bumped(""))},
			events: []model.Event{ev(eventA, alice, model.VerbPatch), ev(eventB, bob, model.VerbPatch, fieldManager("helm"), at(one))},
			want:   possible(row11, alice)},
		{name: "claim/count: a create without a name and without a write is no gap",
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless())}},
	}
}

func refusedDeleteCases() []scenario {
	gone, half, start := deleted(v10), modified(v10, v11), modified(v10, v11)
	half.Terminating, half.DeletedAt = true, base
	start.DeleteStart, start.Terminating, start.DeletedAt = true, true, base
	finish := deleted(v10)
	finish.Terminating, finish.DeletedAt = true, base
	gap := []want{{row: row11, outcome: model.OutcomeAuditGap}}
	possible := func(row, note string) []want {
		return []want{{row: row, outcome: model.OutcomeApproximate, candidates: []string{alice}, note: note}}
	}
	return []scenario{
		{name: "claim/policy on: a repeated delete is not sure to have made the change it found", listed: true, terminating: true,
			writes: []releases.Write{half}, events: []model.Event{ev(eventA, alice, model.VerbDelete, pol(v10, objUID))},
			want: possible(row11, "")},
		{name: "claim/RR: a repeated delete answers with the version it found", listed: true, terminating: true,
			writes: []releases.Write{half}, events: []model.Event{ev(eventA, alice, model.VerbDelete, resp(objUID, v11), marked())},
			want: possible(row11, "")},
		{name: "claim/policy on: a delete that failed may have started the deletion", listed: true, writes: []releases.Write{start},
			events: []model.Event{ev(eventA, alice, model.VerbDelete, code(http.StatusServiceUnavailable), pol(v10, objUID))},
			want:   possible(row11, model.NoteFailedRequest)},
		{name: "claim/policy on: a delete that failed may have finished it", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev(eventA, alice, model.VerbDelete, code(http.StatusServiceUnavailable), pol(v10, objUID))},
			want:   possible(row12, model.NoteFailedRequest)},
		{name: "claim/RR: a delete answered with another version did not start the deletion", listed: true,
			writes: []releases.Write{start}, events: []model.Event{ev(eventA, alice, model.VerbDelete, resp(objUID, v10), marked())}, want: gap},
		{name: "claim/RR: a delete answered with another version is not sure to have ended the object", listed: true,
			writes: []releases.Write{gone}, events: []model.Event{ev(eventA, alice, model.VerbDelete, resp(objUID, v10))},
			want: possible(row12, "")},
		{name: "claim/policy on: a delete of a version nobody saw may have started the deletion", listed: true,
			writes: []releases.Write{start}, events: []model.Event{ev(eventA, alice, model.VerbDelete, pol(v9, objUID))},
			want: append(possible(row11, ""), want{row: objUID + "@9", outcome: model.OutcomeWatchGap})},
		{name: "claim/policy on: a patch does not delete an object without finalizers", listed: true, writes: []releases.Write{gone},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID))},
			want: []want{{row: row12, outcome: model.OutcomeAuditGap},
				{row: rowA, outcome: model.OutcomeWatchGap, author: alice}}},
		{name: "claim/policy on: a retried patch may have removed the last finalizer", listed: true, terminating: true,
			writes: []releases.Write{finish},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v8, objUID), digits(digitsOf8And10...))},
			want:   possible(row12, model.NoteFinalizer)},
		{name: "claim/policy on, Meta: deletecollection is annotated with its first object", listed: true,
			writes: []releases.Write{gone}, events: []model.Event{ev(eventA, alice, model.VerbCollection, nameless(), pol(v10, objUID))},
			want: []want{{row: row12, outcome: model.OutcomeApproximate, author: alice, basis: model.BasisUID}}},
	}
}
