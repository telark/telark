package audit

import (
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
	"unicode/utf8"

	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	secretValue = "c3VwZXItc2VjcmV0LXZhbHVl"
	bodyToken   = "eyJhbGciOiJSUzI1NiJ9.token"
	pastLimit   = 20_000
	mark        = `"MARK"`
)

func decimal(value uint64) string {
	return strconv.FormatUint(value, decimalBase)
}

// encoding/json refuses to write a value this deep too, so it replaces a mark in the finished text.
func deep(t *testing.T) string {
	t.Helper()
	body := strings.Repeat(`{"a":[`, pastLimit/two) + `"]}\"["` + strings.Repeat("]}", pastLimit/2)
	raw := encode(t, event(set(keyRequest, "MARK"), answer(deployment, live(newVersion))))
	return strings.Replace(raw, mark, body, one)
}

func TestANestedBodyCostsNoEvent(t *testing.T) {
	plain := encode(t, event(set(keyID, secondID), answer(deployment, live(newVersion))))
	batch := list(deep(t), plain)
	inputs := map[string]func() ([]model.Event, int, error){
		"list": func() ([]model.Event, int, error) {
			return audit.Decode(strings.NewReader(batch), model.InputWebhook, "")
		},
		"list one byte at a time": func() ([]model.Event, int, error) {
			return audit.Decode(iotest.OneByteReader(strings.NewReader(batch)), model.InputWebhook, "")
		},
		"lines": func() ([]model.Event, int, error) {
			unclosed := strings.Repeat("[", pastLimit) + newline + `{"a":"unclosed \` + newline
			return audit.DecodeLines(strings.NewReader(unclosed+deep(t)+"\n\n"+plain), model.InputFile, importer)
		},
	}
	for name, decode := range inputs {
		t.Run(name, func(t *testing.T) {
			events, _, err := decode()
			if err != nil || len(events) != two {
				t.Fatalf("kept %d events: %v", len(events), err)
			}
			equal(t, "first version", events[none].Version, newVersion)
			equal(t, "second ID", events[one].ID, secondID)
		})
	}
}

func TestACustomResourceCannotForgeItsKeys(t *testing.T) {
	forged := object{
		keyKind: "Widget", "\u212Aind": statusKind, keyAPIVersion: "example.com/v1", "apiVer\u017Fion": coreVersion,
		"Metadata": object{"deletionTimestamp": terminated, keyUID: otherUID}, keyMetadata: live(newVersion), "Details": object{keyUID: otherUID},
	}
	want := claim{Verb: model.VerbPatch, Name: objectName, UID: uid, Version: newVersion, User: user}
	got := kept(t, encode(t, event(set(keyResponse, forged))))
	equal(t, claimLabel, claimOf(&got), want)
	bulk := kept(t, encode(t, event(set(keyVerb, model.VerbCollection), set(keyResponse, object{keyItems: []object{forged}}))))
	equal(t, keyItems, len(bulk.Items), one)
	equal(t, "item", bulk.Items[none], model.Item{Name: objectName, UID: uid, Version: newVersion})
}

func TestBodiesNeverLeaveTheDecoder(t *testing.T) {
	secret := object{keyKind: "Secret", keyAPIVersion: coreVersion, "data": object{"password": secretValue}, "stringData": object{"token": bodyToken},
		keyMetadata: object{keyName: objectName, keyUID: uid, keyVersion: newVersion,
			"annotations": object{"kubectl.kubernetes.io/last-applied-configuration": secretValue}, "labels": object{"t": bodyToken}}}
	refused := object{keyKind: statusKind, keyAPIVersion: coreVersion, "message": secretValue,
		keyDetails: object{keyUID: uid, "causes": []object{{"message": bodyToken}}}}
	events := map[string]object{
		"write":             event(set(keyRequest, secret), set(keyResponse, secret)),
		"bulk delete":       event(set(keyVerb, model.VerbCollection), set(keyResponse, object{keyKind: "SecretList", keyItems: []object{secret}})),
		"status message":    event(set(keyVerb, model.VerbDelete), set(keyResponse, refused)),
		"other annotations": event(note(with(policy(oldVersion, no), "authorization.k8s.io/reason", secretValue+bodyToken))),
		"query":             event(set(keyURI, "/x?token="+bodyToken+"&v="+secretValue)),
	}
	for name, raw := range events {
		t.Run(name, func(t *testing.T) {
			stored := encode(t, kept(t, encode(t, raw)))
			if strings.Contains(stored, secretValue) || strings.Contains(stored, bodyToken) {
				t.Errorf("the event holds a value of the bodies: %s", stored)
			}
		})
	}
}

func session(sub string, changes ...change) object {
	all := append([]change{
		set(keyVerb, model.VerbCreate), code(http.StatusSwitchingProtocols),
		ref(object{keyResource: pods, keyGroup: "", keySubresource: sub}),
		set(keyURI, "/api/v1/namespaces/shop/pods/web/"+sub+"?command="+secretValue+"&dryRun=All&fieldManager="+bodyToken),
		set(keyRequest, object{"command": secretValue}), set(keyResponse, object{keyKind: "PodExecOptions", "command": secretValue}),
	}, changes...)
	return event(all...)
}

func TestASessionInAPodKeepsWhoWhenAndWhere(t *testing.T) {
	for _, sub := range []string{model.SubExec, model.SubAttach} {
		t.Run(sub, func(t *testing.T) {
			got := kept(t, encode(t, session(sub, set("impersonatedUser", object{keyUsername: admin}))))
			at, err := time.Parse(time.RFC3339Nano, received)
			if err != nil {
				t.Fatal(err)
			}
			end, err := time.Parse(time.RFC3339Nano, staged)
			if err != nil {
				t.Fatal(err)
			}
			want := model.Event{
				ID: firstID, Input: model.InputWebhook, Verb: model.VerbCreate, Code: http.StatusSwitchingProtocols, User: admin, Via: user,
				Resource: pods, Subresource: sub, Namespace: namespace, Name: objectName, Received: at, Stage: end,
			}
			equal(t, "access event", encode(t, got), encode(t, want))
		})
	}
	websocket := kept(t, encode(t, session(model.SubExec, set(keyVerb, "get"))))
	equal(t, "websocket pod", websocket.Name, objectName)
}

func TestOtherPodRequestsAreSkipped(t *testing.T) {
	podRef := func(fields object) change {
		merged := object{keyResource: pods, keyGroup: "", keySubresource: model.SubExec}
		maps.Copy(merged, fields)
		return ref(merged)
	}
	for name, raw := range map[string]object{
		"port-forward": session("portforward"),
		"proxy":        session("proxy"),
		"token request": event(set(keyVerb, model.VerbCreate),
			ref(object{keyResource: "serviceaccounts", keyGroup: "", keySubresource: "token"})),
		"exec elsewhere":    session(model.SubExec, podRef(object{keyGroup: appsGroup})),
		"exec of no pod":    session(model.SubExec, podRef(object{keyName: ""})),
		"no namespace":      session(model.SubExec, podRef(object{keyNamespace: ""})),
		"denied exec":       session(model.SubExec, code(http.StatusForbidden)),
		"failed exec":       session(model.SubExec, code(http.StatusInternalServerError)),
		"exec still open":   session(model.SubExec, set("stage", "ResponseStarted")),
		"exec without user": session(model.SubExec, set(keyUser, object{})),
	} {
		t.Run(name, func(t *testing.T) { dropped(t, encode(t, raw)) })
	}
}

func TestHostileValuesAreSkipped(t *testing.T) {
	plain := encode(t, event())
	bulk := set(keyVerb, model.VerbCollection)
	cases := map[string]string{
		"huge code":               strings.Replace(plain, `"code":200`, `"code":1e999`, one),
		"fractional code":         strings.Replace(plain, `"code":200`, `"code":200.5`, one),
		"year outside RFC 3339":   strings.Replace(plain, received, "99999-01-02T03:04:05Z", one),
		"far future":              strings.Replace(plain, staged, "9999-12-31T23:59:59-23:59", one),
		"year zero":               strings.Replace(plain, received, "0000-01-01T00:00:00+23:59", one),
		"no time":                 strings.Replace(plain, received, "0001-01-01T00:00:00Z", one),
		"another type":            `{"auditID":{},"verb":[]}`,
		"not an object":           `[1,2]`,
		"null":                    `null`,
		"response of a string":    encode(t, event(set(keyResponse, "text"))),
		"response kind of a list": encode(t, event(set(keyResponse, object{keyKind: []int{one}}))),
		"metadata of a list":      encode(t, event(set(keyResponse, object{keyMetadata: []int{one}}))),
		"details of a list":       encode(t, event(set(keyVerb, model.VerbDelete), status([]int{one}))),
		"items of a string":       encode(t, event(bulk, set(keyResponse, object{keyItems: "x"}))),
		"item metadata of a list": encode(t, event(bulk, set(keyResponse, object{keyItems: []object{{keyMetadata: []int{one}}}}))),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) { dropped(t, raw) })
	}
}

func TestTheClocksMayDiffer(t *testing.T) {
	ahead := time.Now().Add(time.Minute).Format(time.RFC3339Nano)
	got := kept(t, encode(t, event(set(keyReceived, ahead), set(keyStaged, ahead))))
	equal(t, "zone", got.Received.Location(), time.UTC)
}

func TestADuplicateKeyTakesItsLastValue(t *testing.T) {
	raw := strings.Replace(encode(t, event()), `"verb":"patch"`, `"verb":"create","verb":"patch"`, one)
	equal(t, keyVerb, kept(t, raw).Verb, model.VerbPatch)
}

func TestNamesAreBoundedAndStayDistinct(t *testing.T) {
	raw := strings.Replace(encode(t, event(set("userAgent", "a\nb\x7f"+strings.Repeat(wide, longName)+"/1"), set(keyURI, anyURI),
		set(keyUser, object{keyUsername: "ali\nce"}))), firstID, "audit\xff"+strings.Repeat(wide, longID), one)
	got := kept(t, raw)
	equal(t, keyUser, got.User, "ali\uFFFDce")
	equal(t, "manager", got.Manager, "ab"+strings.Repeat(wide, managerRest))
	if len(got.ID) > idLimit || !utf8.ValidString(got.ID) || len(got.Agent) > agentLimit || !utf8.ValidString(got.Agent) {
		t.Errorf("ID %q, agent %q", got.ID, got.Agent)
	}
}

func TestABulkDeleteKeepsABoundedList(t *testing.T) {
	items := "[" + strings.Repeat(`{"metadata":{"uid":"u"}},`, itemLimit) + `{}]`
	raw := encode(t, event(set(keyVerb, model.VerbCollection), set(keyResponse, object{keyItems: "MARK"})))
	got := kept(t, strings.Replace(raw, mark, items, one))
	equal(t, keyItems, len(got.Items), itemLimit)
	equal(t, "cut", got.ItemsCut, true)
}

func TestRefusedBodies(t *testing.T) {
	bodies := map[string]string{
		"empty": "", "not JSON": "hello", "a list": "[]", "another kind": `{"kind":"List","apiVersion":"v1","items":[]}`,
		"another version": `{"kind":"EventList","apiVersion":"audit.k8s.io/v1beta1","items":[]}`,
		"items object":    `{"kind":"EventList","apiVersion":"audit.k8s.io/v1","items":{}}`,
		"items missing":   `{"kind":"EventList","apiVersion":"audit.k8s.io/v1","items"`,
		"kind number":     `{"kind":1}`,
		"cut item":        `{"kind":"EventList","items":[{"a":`,
		"cut items":       `{"kind":"EventList","items":[{}`,
		"cut list":        `{"kind":"EventList"`,
		"cut key":         `{"kind":"EventList","ap`,
		"second list":     list() + list(),
		"too many events": list(strings.TrimSuffix(strings.Repeat(encode(t, event())+",", ingest.MaxEvents+one), ",")),
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			if events, _, err := audit.Decode(strings.NewReader(body), model.InputWebhook, ""); err == nil {
				t.Errorf("kept %d events", len(events))
			}
		})
	}
}

// The reason of a refusal is logged, so it may not repeat what the body holds.
func TestARefusalRepeatsNothingOfItsBody(t *testing.T) {
	head := `{"kind":"EventList","apiVersion":"audit.k8s.io/v1","items":[`
	for name, body := range map[string]string{
		"not JSON":        secretValue,
		"a text":          strconv.Quote(secretValue),
		"another kind":    `{"kind":` + strconv.Quote(secretValue) + `}`,
		"another version": `{"kind":"EventList","apiVersion":` + strconv.Quote(secretValue) + `}`,
		"kind of a type":  `{"kind":{"` + secretValue + `":1}}`,
		"broken key":      `{"` + secretValue + `"1`,
		"broken item":     head + secretValue,
		"cut item":        head + `{"requestObject":"` + secretValue,
		"broken end":      head + `{"requestObject":"` + secretValue + `"}}`,
		"more after it":   head + `]}` + strconv.Quote(secretValue),
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := audit.Decode(strings.NewReader(body), model.InputWebhook, "")
			if err == nil || strings.Contains(err.Error(), secretValue) {
				t.Errorf("the refusal is %v", err)
			}
		})
	}
}

func TestRefusedLines(t *testing.T) {
	broken := errors.New("connection lost")
	if _, _, err := audit.DecodeLines(iotest.ErrReader(broken), model.InputFile, importer); !errors.Is(err, broken) {
		t.Errorf("a lost connection: %v", err)
	}
	many := strings.Repeat(encode(t, event())+newline, ingest.MaxEvents+one)
	if _, _, err := audit.DecodeLines(strings.NewReader(many), model.InputFile, importer); err == nil {
		t.Error("a file batch over the event limit was kept")
	}
}
