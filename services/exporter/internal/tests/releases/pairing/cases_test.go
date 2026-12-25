package pairing_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// One case per cell of the plan's case table (section 3.4). Filtering by code, dry run, exec and port-forward
// happens in the audit decoder, before the engine, and is tested with it.
func TestCaseTable(t *testing.T) {
	for _, c := range allCases() {
		t.Run(c.name, func(t *testing.T) {
			check(t, run(c), c)
		})
	}
}

func allCases() []scenario {
	return slices.Concat(createCases(), generatedCases(), updateCases(), patchCases(), noopCases(), rewriteCases(), subresourceCases(),
		deleteCases(), pendingDeleteCases(), finalizerCases(),
		watchGapCases(), otherCases(), refusedClaimCases(), refusedDeleteCases())
}

func createCases() []scenario {
	added := created(objUID, v11)
	return []scenario{
		{name: "create/RR policy off: produced version proven", writes: []releases.Write{added},
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice, basis: model.BasisProduced}}},
		{name: "create/Meta policy off: count, approximate, author Unknown", writes: []releases.Write{added},
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, basis: model.BasisCount, candidates: []string{alice}}}},
		{name: "create/Meta policy off, generateName: the event has no name", writes: []releases.Write{added},
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), nameless())},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, basis: model.BasisCount, candidates: []string{alice}}}},
		{name: "create/policy on, Meta: old=none + UID proven", writes: []releases.Write{added},
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), pol(model.OldNone, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice, basis: model.BasisReplaced}}},
		{name: "create/policy on, RR: old=none + UID proven", writes: []releases.Write{added},
			events: []model.Event{ev(eventA, alice, model.VerbCreate, code(http.StatusCreated), pol(model.OldNone, objUID), resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "SSA create/RR policy off: 201 + produced version proven", writes: []releases.Write{added},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, code(http.StatusCreated), resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice, basis: model.BasisProduced}}},
		{name: "SSA create/Meta policy off: count", writes: []releases.Write{added},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, code(http.StatusCreated))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "SSA create/policy on: proven", writes: []releases.Write{added},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, code(http.StatusCreated), pol(model.OldNone, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "SSA create/policy on, retried as an update: flagged, approximate", listed: true,
			writes: []releases.Write{modified(v10, v11, bumped(""))},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(model.OldNone, "u9"), digits(digitsOf10...))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
	}
}

func updateCases() []scenario {
	w := []releases.Write{modified(v10, v11, bumped(""))}
	return []scenario{
		{name: "PUT with version/RR policy off: proven", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice, basis: model.BasisProduced}}},
		{name: "PUT with version/Meta policy off: replaced version, approximate, Unknown", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v10))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "PUT with version/policy on: proven", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v10), pol(v10, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice, basis: model.BasisReplaced}}},
		{name: "PUT without version/RR policy off: rule 5, one user approximate", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, author: alice, candidates: []string{alice}}}},
		{name: "PUT without version/Meta policy off: count", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate)},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "PUT without version/policy on: proven", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, pol(v10, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "impersonation: the impersonated user is the author, the real one via", listed: true, writes: w,
			events: []model.Event{ev(eventA, bob, model.VerbUpdate, client(v10), resp(objUID, v11), via(alice))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: bob, via: alice}}},
	}
}

func patchCases() []scenario {
	w := []releases.Write{modified(v10, v11, bumped(""))}
	removal := []releases.Write{modified(v10, v11)}
	return []scenario{
		{name: "patch/RR policy off: rule 5, approximate", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, author: alice, candidates: []string{alice}, basis: model.BasisProduced}}},
		{name: "patch/RR policy off: claimant of another field manager is a no-op, audit gap", listed: true, writes: w,
			events: []model.Event{ev(eventB, bob, model.VerbPatch, resp(objUID, v11), fieldManager("helm"))},
			want:   []want{{row: row11, outcome: model.OutcomeAuditGap}}},
		{name: "patch/RR policy off: no bumped entry, one claimant, author Unknown", listed: true, writes: removal,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "patch/RR policy off: two users, author Unknown", listed: true, writes: removal,
			events: []model.Event{
				ev(eventA, alice, model.VerbPatch, resp(objUID, v11)),
				ev(eventB, bob, model.VerbPatch, resp(objUID, v11), at(one)),
			},
			want: []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice, bob}}}},
		{name: "patch/Meta policy off: count", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch)},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "patch/policy on: proven", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "patch/policy on, flagged at RR: rule 5", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v8, objUID), digits(digitsOf8And10...), resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, author: alice, candidates: []string{alice}}}},
		{name: "patch/policy on, flagged at Meta: approximate, Unknown", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v8, objUID), digits(digitsOf8And10...))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "metadata-client patch/RR policy off: rule 5 on the PartialObjectMetadata version", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, author: alice}}},
		{name: "metadata-client patch/policy on: proven", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
	}
}

func noopCases() []scenario {
	w := []releases.Write{modified(v10, v11, bumped(""))}
	return []scenario{
		{name: "no-op PUT/RR policy off: dropped exactly", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v10))}},
		{name: "no-op patch/RR policy off: nothing to claim", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v10))}},
		{name: "no-op patch/Meta policy off: count only", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbPatch)}},
		{name: "no-op/policy on, unflagged same=y: dropped exactly", listed: true,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID), same())}},
		{name: "no-op/policy on, unflagged same=y beside the real write: no claim", listed: true, writes: w,
			events: []model.Event{
				ev(eventA, alice, model.VerbPatch, pol(v10, objUID)),
				ev(eventB, bob, model.VerbPatch, pol(v10, objUID), same(), at(one)),
			},
			want: []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "no-op/policy on, flagged same=y: possible claimant", listed: true, writes: w,
			events: []model.Event{ev(eventB, bob, model.VerbPatch, pol(v8, objUID), same(), digits(digitsOf8And10...))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{bob}}}},
	}
}

func rewriteCases() []scenario {
	rewrite := modified(v10, v11)
	rewrite.VersionOnly = true
	return []scenario{
		{name: "storage rewrite/policy off: rule 5 or count, no claimant, audit gap", listed: true,
			writes: []releases.Write{rewrite},
			want:   []want{{row: row11, outcome: model.OutcomeAuditGap}}},
		{name: "storage rewrite/policy on: unflagged same=y approximate", listed: true, writes: []releases.Write{rewrite},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID), same())},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, author: alice, note: model.NoteRewrite}}},
		{name: "storage rewrite/policy on: never pairs with a write that changed content", listed: true,
			writes: []releases.Write{modified(v10, v11, bumped(""))},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, pol(v10, objUID), same())},
			want:   []want{{row: row11, outcome: model.OutcomeAuditGap}}},
	}
}

func subresourceCases() []scenario {
	scale := []releases.Write{modified(v10, v11, rescaled())}
	status := modified(v10, v11, bumped(model.SubStatus))
	status.StatusOnly = true
	return []scenario{
		{name: "scale/RR policy off: PUT with version proven", listed: true, writes: scale,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, sub(model.SubScale), client(v10), resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "scale/RR policy off: PATCH rule 5", listed: true, writes: scale,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, sub(model.SubScale), resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, author: alice}}},
		{name: "scale/RR policy off: a manager that scaled before moves no entry, author Unknown", listed: true,
			writes: []releases.Write{modified(v10, v11)},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, sub(model.SubScale), resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "scale/RR policy off: a patch of the object did not write the entry of a scale", listed: true, writes: scale,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, resp(objUID, v11))},
			want:   []want{{row: row11, outcome: model.OutcomeAuditGap}}},
		{name: "scale/RR policy off: a request made after the write was seen changed nothing", listed: true, writes: scale,
			events: []model.Event{ev(eventB, bob, model.VerbPatch, sub(model.SubScale), resp(objUID, v11), at(afterSkew))},
			want:   []want{{row: row11, outcome: model.OutcomeAuditGap}}},
		{name: "scale/Meta policy off: count", listed: true, writes: scale,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, sub(model.SubScale))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "scale/policy on: proven", listed: true, writes: scale,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, sub(model.SubScale), pol(v10, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "status patch/RR policy off: stored as a count, no row", listed: true, writes: []releases.Write{status},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, sub(model.SubStatus), resp(objUID, v11))},
			counts: one},
		{name: "status patch/RR policy off: a gap is a row", listed: true, writes: []releases.Write{status},
			want: []want{{row: row11, outcome: model.OutcomeAuditGap}}},
		{name: "status patch/policy on: proven, counted", listed: true, writes: []releases.Write{status},
			events: []model.Event{ev(eventA, alice, model.VerbPatch, sub(model.SubStatus), pol(v10, objUID))},
			counts: one},
	}
}

func otherCases() []scenario {
	w := []releases.Write{modified(v10, v11, bumped(""))}
	put := ev(eventA, alice, model.VerbUpdate, client(v10), resp(objUID, v11))
	return []scenario{
		{name: "Secret without a body/Meta policy off: count", resource: "secrets", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, client(v10))},
			want:   []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice}}}},
		{name: "Secret without a body/policy on: proven", resource: "secrets", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbUpdate, pol(v10, objUID))},
			want:   []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "several API servers: one event delivered twice, before its write", listed: true, writes: w,
			events: []model.Event{put, put}, eventsFirst: true,
			want: []want{{row: row11, outcome: model.OutcomeProven, author: alice}}},
		{name: "committed write, failed request/policy off: audit gap", listed: true, writes: w,
			want: []want{{row: row11, outcome: model.OutcomeAuditGap}}},
		{name: "committed write, failed request/policy on: approximate, request reported failure", listed: true, writes: w,
			events: []model.Event{ev(eventA, alice, model.VerbPatch, code(http.StatusServiceUnavailable), pol(v10, objUID))},
			want: []want{{row: row11, outcome: model.OutcomeApproximate, candidates: []string{alice},
				note: model.NoteFailedRequest}}},
		{name: "write with no audit event: audit gap", listed: true, writes: w,
			want: []want{{row: row11, outcome: model.OutcomeAuditGap}}},
	}
}
