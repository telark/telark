package audit

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"k8s.io/apimachinery/pkg/util/validation"
)

var (
	verbs        = []string{model.VerbCreate, model.VerbUpdate, model.VerbPatch, model.VerbDelete, model.VerbCollection}
	subresources = []string{emptyString, model.SubStatus, model.SubScale}
)

func reduce(raw []byte) (model.Event, bool) {
	var in rawEvent
	if json.Unmarshal(raw, &in) != nil {
		return model.Event{}, false
	}
	if entersPod(&in) {
		return access(&in), complete(&in) && in.ObjectRef.Name != emptyString && opened(&in)
	}
	policy := policyOf(in.Annotations)
	if !complete(&in) || !relevant(&in) || !concluded(in.ResponseStatus.Code, policy != nil) {
		return model.Event{}, false
	}
	query, ok := queryOf(in.RequestURI)
	if !ok || dryRun(&in, query) {
		return model.Event{}, false
	}
	event := model.Event{
		ID:            clean(in.AuditID, maxIDBytes),
		Verb:          in.Verb,
		Code:          in.ResponseStatus.Code,
		Agent:         clean(in.UserAgent, maxAgentBytes),
		Manager:       managerOf(query, in.UserAgent),
		Group:         clean(in.ObjectRef.Group, maxNameBytes),
		Resource:      clean(in.ObjectRef.Resource, maxNameBytes),
		Subresource:   in.ObjectRef.Subresource,
		Namespace:     clean(in.ObjectRef.Namespace, maxNameBytes),
		Name:          clean(in.ObjectRef.Name, maxNameBytes),
		ObjectUID:     clean(in.ObjectRef.UID, maxIDBytes),
		ObjectVersion: clean(in.ObjectRef.ResourceVersion, maxVersionBytes),
		Policy:        policy,
		Truncated:     in.truncated(),
		Received:      in.Received.UTC(),
		Stage:         in.StageTimestamp.UTC(),
	}
	event.User, event.Via = authorOf(&in)
	if !in.hasBodies(levelResponse) || !present(in.ResponseObject) {
		return event, true
	}
	return event, respond(&event, in.ResponseObject)
}

func entersPod(in *rawEvent) bool {
	return in.ObjectRef.Group == emptyString && in.ObjectRef.Resource == model.ResourcePods &&
		(in.ObjectRef.Subresource == model.SubExec || in.ObjectRef.Subresource == model.SubAttach)
}

// The request URI holds the command, so only the container is read from it. Its dryRun is no reason to skip: exec ignores it.
func access(in *rawEvent) model.Event {
	event := model.Event{
		ID:          clean(in.AuditID, maxIDBytes),
		Verb:        clean(in.Verb, maxNameBytes),
		Code:        in.ResponseStatus.Code,
		Resource:    model.ResourcePods,
		Subresource: in.ObjectRef.Subresource,
		Namespace:   clean(in.ObjectRef.Namespace, maxNameBytes),
		Name:        clean(in.ObjectRef.Name, maxNameBytes),
		Container:   containerOf(in.RequestURI),
		Truncated:   in.truncated(),
		Received:    in.Received.UTC(),
		Stage:       in.StageTimestamp.UTC(),
	}
	event.User, event.Via = authorOf(in)
	return event
}

// A session opens only in a container that exists, so anything but a container's name is not worth the risk of keeping it.
func containerOf(uri string) string {
	query, _ := queryOf(uri)
	name := query.Get(queryTarget)
	if len(validation.IsDNS1123Label(name)) > none {
		return emptyString
	}
	return name
}

// A session that opened answers 101, and its last stage comes when it closes.
func opened(in *rawEvent) bool {
	code := in.ResponseStatus.Code
	return in.Stage == stageComplete && in.ObjectRef.Namespace != emptyString &&
		(code == http.StatusSwitchingProtocols || code >= http.StatusOK && code < http.StatusMultipleChoices)
}

func authorOf(in *rawEvent) (user, via string) {
	user = clean(in.User.Username, maxUserBytes)
	if in.ImpersonatedUser.Username == emptyString {
		return user, emptyString
	}
	return clean(in.ImpersonatedUser.Username, maxUserBytes), user
}

func complete(in *rawEvent) bool {
	return in.AuditID != emptyString && in.User.Username != emptyString && in.ObjectRef.Resource != emptyString &&
		plausible(in.Received) && plausible(in.StageTimestamp)
}

// A stamp far ahead would hold the input's position in the future, and one outside years 0 to 9999 can't be stored.
func plausible(at time.Time) bool {
	return at.Unix() > none && time.Until(at) < maxAhead
}

func relevant(in *rawEvent) bool {
	return (in.Stage == stageComplete || in.Stage == stagePanic) && in.ObjectRef.Namespace != emptyString &&
		slices.Contains(verbs, in.Verb) && slices.Contains(subresources, in.ObjectRef.Subresource)
}

// A 5xx can hide a committed write, and only the policy says which one.
func concluded(code int, judged bool) bool {
	return code >= http.StatusOK && code < http.StatusBadRequest || judged && code >= http.StatusInternalServerError && code < maxCode
}

func queryOf(uri string) (url.Values, bool) {
	parsed, err := url.ParseRequestURI(uri)
	if err != nil {
		return nil, false
	}
	return parsed.Query(), true
}

// The API server reads a delete's options from the body when it has one, and ignores the query then.
func dryRun(in *rawEvent, query url.Values) bool {
	if in.Annotations[policyDry] != emptyString && in.Annotations[policyDry] != dryNo {
		return true
	}
	deletes := in.Verb == model.VerbDelete || in.Verb == model.VerbCollection
	if deletes && in.hasBodies(levelRequest, levelResponse) && present(in.RequestObject) {
		options, ok := fields(in.RequestObject)
		var stages []string
		return !ok || !field(options, keyDryRun, &stages) || len(stages) > none
	}
	return query.Has(queryDryRun)
}

func present(body json.RawMessage) bool {
	return len(body) > none && string(body) != nullValue
}

func (in *rawEvent) hasBodies(levels ...string) bool {
	return !in.truncated() && slices.Contains(levels, in.Level)
}

func (in *rawEvent) truncated() bool {
	_, cut := in.Annotations[ingest.TruncatedKey]
	return cut
}

func respond(event *model.Event, body json.RawMessage) bool {
	var kind, version string
	object, ok := fields(body)
	if !ok || !field(object, keyKind, &kind) || !field(object, keyVersion, &version) {
		return false
	}
	switch {
	case event.Verb == model.VerbCollection:
		return listed(event, object)
	case kind == statusKind && version == coreVersion:
		return acknowledged(event, object)
	}
	var meta rawMeta
	if !field(object, keyMetadata, &meta) {
		return false
	}
	event.UID = clean(meta.UID, maxIDBytes)
	// A version without its UID names no object.
	if event.UID != emptyString {
		event.Version = clean(meta.ResourceVersion, maxVersionBytes)
	}
	event.DeletedAt = meta.DeletionTimestamp
	event.Gone = !meta.DeletionTimestamp.IsZero() && len(meta.Finalizers) == none
	if event.Name == emptyString {
		event.Name = clean(meta.Name, maxNameBytes)
		event.Generated = event.Name != emptyString
	}
	return true
}

func acknowledged(event *model.Event, status map[string]json.RawMessage) bool {
	var details rawDetails
	if !field(status, keyDetails, &details) {
		return false
	}
	if event.Verb == model.VerbDelete && event.Code < http.StatusBadRequest {
		event.UID = clean(details.UID, maxIDBytes)
		event.Gone = event.UID != emptyString
	}
	return true
}

func listed(event *model.Event, list map[string]json.RawMessage) bool {
	var items []map[string]json.RawMessage
	if !field(list, keyItems, &items) {
		return false
	}
	event.ItemsCut = len(items) > maxItems
	kept := items[:min(len(items), maxItems)]
	event.Items = make([]model.Item, len(kept))
	for i := range kept {
		var meta rawMeta
		if !field(kept[i], keyMetadata, &meta) {
			return false
		}
		event.Items[i] = model.Item{
			Name:        clean(meta.Name, maxNameBytes),
			UID:         clean(meta.UID, maxIDBytes),
			Version:     clean(meta.ResourceVersion, maxVersionBytes),
			Terminating: !meta.DeletionTimestamp.IsZero(),
		}
	}
	return true
}

// The API server names a write's manager the same way (managerOrUserAgent in its endpoints/handlers).
func managerOf(query url.Values, agent string) string {
	if manager := query.Get(queryManager); manager != emptyString {
		return clean(manager, maxManagerBytes)
	}
	prefix, _, _ := strings.Cut(agent, slash)
	return cut(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return dropRune
	}, prefix), maxManagerBytes)
}

// A control character is replaced, not dropped, so no name becomes another one's.
func clean(text string, limit int) string {
	return cut(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return utf8.RuneError
		}
		return r
	}, text), limit)
}

func cut(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
