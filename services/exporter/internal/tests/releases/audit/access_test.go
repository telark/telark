package audit

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/consumer"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

const inside = "app"

var _ audit.Sink = (*consumer.Consumer)(nil)

func sessionURI(query string) change {
	return set(keyURI, "/api/v1/namespaces/shop/pods/web/exec?"+query)
}

func TestOnlyTheContainerIsReadFromASessionsURI(t *testing.T) {
	command := "command=" + url.QueryEscape("mysql -p"+secretValue)
	for name, c := range map[string]struct{ query, want string }{
		"after the command":   {command + "&container=app", inside},
		"none named":          {command, ""},
		"no container's name": {"container=" + url.QueryEscape("p "+secretValue), ""},
		"in the command":      {"command=" + url.QueryEscape("--container=other") + "&container=app", inside},
		"named twice":         {"container=app&container=" + secretValue, inside},
	} {
		t.Run(name, func(t *testing.T) {
			got := kept(t, encode(t, session(model.SubExec, sessionURI(c.query))))
			equal(t, "container", got.Container, c.want)
			if stored := encode(t, got); strings.Contains(stored, secretValue) || strings.Contains(stored, "mysql") {
				t.Errorf("the event holds the command: %s", stored)
			}
		})
	}
	equal(t, "container of an unreadable URI", kept(t, encode(t, session(model.SubExec, set(keyURI, "")))).Container, "")
}

// The API server tells of a session when it opens and when it closes. Only the second one says how long it was.
func TestASessionIsTakenWhenItCloses(t *testing.T) {
	for _, sub := range []string{model.SubExec, model.SubAttach} {
		opened, closed := encode(t, session(sub, set("stage", "ResponseStarted"))), encode(t, session(sub))
		events, skipped, err := audit.Decode(strings.NewReader(list(opened, closed)), model.InputWebhook, "")
		if err != nil {
			t.Fatal(err)
		}
		writes, sessions := pairing.Split(events)
		if skipped != one || len(writes) != none || len(sessions) != one {
			t.Fatalf("%s: skipped %d, writes %+v, sessions %+v, want one session", sub, skipped, writes, sessions)
		}
		equal(t, "subresource", sessions[none].Subresource, sub)
		if !sessions[none].End.After(sessions[none].Start) {
			t.Errorf("%s: from %s to %s", sub, sessions[none].Start, sessions[none].End)
		}
	}
}

func TestANameFromTheAnswerIsMarked(t *testing.T) {
	named := kept(t, encode(t, event(answer(deployment, live(newVersion)))))
	generated := kept(t, encode(t, event(ref(object{keyName: ""}), answer(deployment, live(newVersion)))))
	equal(t, "requested name", named.Generated, false)
	equal(t, "name from the answer", generated.Generated, true)
}

func TestTruncatedWebhookEventsAreCountedOnce(t *testing.T) {
	cut := note(map[string]string{ingest.TruncatedKey: "true"})
	write, exec, read := encode(t, event(cut)), encode(t, session(model.SubExec, cut)), encode(t, event(cut, set(keyVerb, "get")))
	target := &sink{err: errors.New("disk full")}
	l := start(t, target, nil)
	body := list(write, exec, read, encode(t, event()))
	status, _ := l.post(t, ingest.PathWebhook, webhookToken, jsonType, strings.NewReader(body))
	equal(t, "status of the refused batch", status, http.StatusServiceUnavailable)
	equal(t, "truncated events before one is stored", l.server.Truncated(), none)
	equal(t, "skipped events before one is stored", l.server.Skipped(), none)

	target.mutex.Lock()
	target.err = nil
	target.mutex.Unlock()
	status, _ = l.post(t, ingest.PathWebhook, webhookToken, jsonType, strings.NewReader(body))
	equal(t, "status of the retry", status, http.StatusOK)
	status, _ = l.post(t, ingest.PathImport, importToken, linesType, strings.NewReader(write+newline), named)
	equal(t, "status of the import", status, http.StatusOK)
	equal(t, "truncated events", l.server.Truncated(), two)
	equal(t, "skipped events", l.server.Skipped(), one)
}
