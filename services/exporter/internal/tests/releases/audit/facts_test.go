package audit

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

type claim struct {
	Verb, Sub, Name, UID, Version, ObjectUID, ObjectVersion, User, Via, Old string
	Gone, Deleted, Same, Retried                                            bool
	Items                                                                   int
}

func claimOf(event *model.Event) claim {
	got := claim{
		Verb: event.Verb, Sub: event.Subresource, Name: event.Name, UID: event.UID, Version: event.Version, ObjectUID: event.ObjectUID,
		ObjectVersion: event.ObjectVersion, User: event.User, Via: event.Via, Gone: event.Gone,
		Deleted: !event.DeletedAt.IsZero(), Items: len(event.Items),
	}
	if event.Policy != nil {
		got.Old, got.Same, got.Retried = event.Policy.Old, event.Policy.Same, event.Policy.Retried
	}
	return got
}

func live(version string) object {
	return object{keyName: objectName, keyUID: uid, keyVersion: version}
}

func ending(version string, finalizers ...string) object {
	return object{keyName: objectName, keyUID: uid, keyVersion: version, "deletionTimestamp": terminated, "finalizers": finalizers}
}

func status(details any) change {
	return set(keyResponse, object{keyKind: statusKind, keyAPIVersion: coreVersion, keyMetadata: object{}, keyDetails: details})
}

type measured struct {
	changes []change
	want    claim
}

func written(edit func(*claim)) claim {
	want := claim{Verb: model.VerbPatch, Name: objectName, UID: uid, Version: newVersion, User: user}
	if edit != nil {
		edit(&want)
	}
	return want
}

var measuredWrites = map[string]measured{
	"create with generateName": {
		[]change{set(keyVerb, model.VerbCreate), code(http.StatusCreated), ref(object{keyName: ""}), answer(deployment, live(newVersion))},
		written(func(c *claim) { c.Verb = model.VerbCreate }),
	},
	"update": {
		[]change{set(keyVerb, model.VerbUpdate), ref(object{keyUID: uid, keyVersion: oldVersion}), answer(deployment, live(newVersion))},
		written(func(c *claim) { c.Verb, c.ObjectUID, c.ObjectVersion = model.VerbUpdate, uid, oldVersion }),
	},
	"update that changes nothing": {
		[]change{set(keyVerb, model.VerbUpdate), ref(object{keyUID: uid, keyVersion: newVersion}), answer(deployment, live(newVersion))},
		written(func(c *claim) { c.Verb, c.ObjectUID, c.ObjectVersion = model.VerbUpdate, uid, newVersion }),
	},
	"patch, also one that changes nothing": {[]change{answer(deployment, live(newVersion))}, written(nil)},
	"apply that creates":                   {[]change{code(http.StatusCreated), answer(deployment, live(newVersion))}, written(nil)},
	"scale": {
		[]change{ref(object{keySubresource: model.SubScale}), answer("Scale", live(newVersion))}, written(func(c *claim) { c.Sub = model.SubScale }),
	},
	"status patch": {
		[]change{ref(object{keySubresource: statusLabel}), answer(deployment, live(newVersion))}, written(func(c *claim) { c.Sub = statusLabel }),
	},
	"metadata client patch": {[]change{answer("PartialObjectMetadata", live(newVersion))}, written(nil)},
	"impersonation": {
		[]change{
			set(keyUser, object{keyUsername: admin}), set("impersonatedUser", object{keyUsername: user}),
			answer(deployment, live(newVersion)),
		},
		written(func(c *claim) { c.Via = admin }),
	},
	"immediate delete": {
		[]change{set(keyVerb, model.VerbDelete), status(object{keyUID: uid})},
		written(func(c *claim) { c.Verb, c.Version, c.Gone = model.VerbDelete, "", true }),
	},
	"delete with a finalizer, also a repeated one": {
		[]change{set(keyVerb, model.VerbDelete), answer(deployment, ending(newVersion, finalizer))},
		written(func(c *claim) { c.Verb, c.Deleted = model.VerbDelete, true }),
	},
	"patch removing the last finalizer": {
		[]change{answer(deployment, ending(oldVersion))},
		written(func(c *claim) { c.Version, c.Deleted, c.Gone = oldVersion, true, true }),
	},
	"bulk delete": {
		[]change{set(keyVerb, model.VerbCollection), ref(object{keyName: ""}), set(keyResponse, object{
			keyItems: []object{{keyMetadata: live(oldVersion)}, {keyMetadata: ending(newVersion, finalizer)}}})},
		claim{Verb: model.VerbCollection, User: user, Items: two},
	},
	"pod delete without grace": {
		[]change{set(keyVerb, model.VerbDelete), ref(object{keyResource: pods, keyGroup: ""}), answer("Pod", ending(newVersion))},
		written(func(c *claim) { c.Verb, c.Deleted, c.Gone = model.VerbDelete, true, true }),
	},
	"Secret at Metadata level": {
		[]change{set(keyLevel, metadata), ref(object{keyResource: "secrets"})}, claim{Verb: model.VerbPatch, Name: objectName, User: user},
	},
}

func TestMeasuredWrites(t *testing.T) {
	for name, c := range measuredWrites {
		t.Run(name, func(t *testing.T) {
			got := kept(t, encode(t, event(c.changes...)))
			equal(t, claimLabel, claimOf(&got), c.want)
			equal(t, "manager", got.Manager, "m1")
		})
	}
}

func TestMeasuredPolicies(t *testing.T) {
	base := claim{Verb: model.VerbPatch, Name: objectName, User: user, Old: oldVersion}
	but := func(edit func(*claim)) claim {
		want := base
		edit(&want)
		return want
	}
	cases := map[string]measured{
		"create": {
			[]change{set(keyVerb, model.VerbCreate), code(http.StatusCreated), note(policy(model.OldNone, ""))},
			but(func(c *claim) { c.Verb, c.Old = model.VerbCreate, model.OldNone }),
		},
		"write":                      {[]change{note(policy(oldVersion, no))}, base},
		"write that changes nothing": {[]change{note(policy(oldVersion, yes))}, but(func(c *claim) { c.Same = true })},
		"delete": {
			[]change{set(keyVerb, model.VerbDelete), note(policy(oldVersion, ""))}, but(func(c *claim) { c.Verb = model.VerbDelete }),
		},
		"bulk delete": {
			[]change{set(keyVerb, model.VerbCollection), ref(object{keyName: ""}), note(policy(oldVersion, ""))},
			but(func(c *claim) { c.Verb, c.Name = model.VerbCollection, "" }),
		},
		"retried write": {[]change{note(with(policy(oldVersion, no), digit(none, otherDigit), yes))}, but(func(c *claim) { c.Retried = true })},
		"apply that starts as a create and retries as an update": {
			[]change{note(policy(model.OldNone, no))}, but(func(c *claim) { c.Old, c.Retried = model.OldNone, true }),
		},
		"write answered 504":           {[]change{code(http.StatusGatewayTimeout), note(policy(oldVersion, no))}, base},
		"dry annotation of a real one": {[]change{note(with(policy(oldVersion, no), policyDry, no))}, base},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := kept(t, encode(t, event(append(c.changes, set(keyLevel, metadata))...)))
			equal(t, claimLabel, claimOf(&got), c.want)
			equal(t, "policy UID", got.Policy.UID, uid)
		})
	}
}

func TestSkippedEvents(t *testing.T) {
	const dryURI = "/apis/apps/v1/namespaces/shop/deployments/web?dryRun=All"
	dryBody := set(keyRequest, object{keyKind: "DeleteOptions", keyDryRun: []string{"All"}})
	cases := map[string][]change{
		"conflict":                      {set(keyVerb, model.VerbUpdate), code(http.StatusConflict)},
		"invalid":                       {code(http.StatusUnprocessableEntity)},
		"denied by another policy":      {code(http.StatusUnprocessableEntity), note(policy(oldVersion, no))},
		"5xx without the policy":        {code(http.StatusInternalServerError)},
		"5xx with other annotations":    {code(http.StatusInternalServerError), note(map[string]string{"authorization.k8s.io/decision": "allow"})},
		"dry run in the query":          {set(keyURI, dryURI), answer(deployment, live(newVersion))},
		"dry run in a delete's body":    {set(keyVerb, model.VerbDelete), dryBody},
		"dry run in a bulk delete":      {set(keyVerb, model.VerbCollection), dryBody},
		"dry run told by the policy":    {note(with(policy(oldVersion, no), policyDry, yes))},
		"dry delete without a body":     {set(keyVerb, model.VerbDelete), set(keyURI, dryURI)},
		"dry delete with a null body":   {set(keyVerb, model.VerbDelete), set(keyURI, dryURI), set(keyRequest, json.RawMessage("null"))},
		"dry delete at Metadata level":  {set(keyVerb, model.VerbDelete), set(keyLevel, metadata), set(keyURI, dryURI)},
		"delete with unreadable option": {set(keyVerb, model.VerbDelete), set(keyRequest, object{keyDryRun: "All"})},
		"eviction":                      {set(keyVerb, model.VerbCreate), ref(object{keySubresource: "eviction"}), code(http.StatusCreated)},
		"binding":                       {set(keyVerb, model.VerbCreate), ref(object{keySubresource: "binding"}), code(http.StatusCreated)},
		"read":                          {set(keyVerb, "get")},
		"earlier stage":                 {set("stage", "RequestReceived")},
		"cluster-scoped":                {ref(object{keyNamespace: ""})},
		"no audit ID":                   {set(keyID, "")},
		"no user":                       {set(keyUser, object{})},
		"no resource":                   {ref(object{keyResource: ""})},
		"no request URI":                {set(keyURI, "")},
		"no code":                       {set("responseStatus", object{})},
		"informational code":            {code(http.StatusContinue)},
		"absurd code":                   {code(one << 40), note(policy(oldVersion, no))},
	}
	for name, changes := range cases {
		t.Run(name, func(t *testing.T) { dropped(t, encode(t, event(changes...))) })
	}
}

// The version of the API a request used is no part of what its write is found by.
func TestSeveralAPIVersionsOfOneObject(t *testing.T) {
	const oldAPI = "v1beta1"
	body := set(keyResponse, object{keyKind: deployment, keyAPIVersion: appsGroup + "/" + oldAPI, keyMetadata: live(newVersion)})
	got := kept(t, encode(t, event(ref(object{keyAPIVersion: oldAPI}), body)))
	want := kept(t, encode(t, event(ref(object{keyAPIVersion: coreVersion}), answer(deployment, live(newVersion)))))
	equal(t, "event", encode(t, got), encode(t, want))
}

func TestADeleteBodyOverridesTheQuery(t *testing.T) {
	got := kept(t, encode(t, event(set(keyVerb, model.VerbDelete), set(keyURI, "/x?dryRun=All"), set(keyRequest, object{keyKind: "DeleteOptions"}))))
	equal(t, keyVerb, got.Verb, model.VerbDelete)
}

func TestATruncatedEventKeepsNoBody(t *testing.T) {
	got := kept(t, encode(t, event(answer(deployment, live(newVersion)), note(map[string]string{"audit.k8s.io/truncated": "true"}))))
	equal(t, claimLabel, claimOf(&got), claim{Verb: model.VerbPatch, Name: objectName, User: user})
}
