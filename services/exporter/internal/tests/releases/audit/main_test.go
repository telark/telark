package audit

import (
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	importer   = "ops-admin"
	namespace  = "shop"
	objectName = "web"
	uid        = "6f0f6f6e-0f0f-4d4d-8a8a-0123456789ab"
	otherUID   = "11111111-2222-4333-8444-555555555555"
	oldVersion = "278"
	newVersion = "279"
	received   = "2026-01-02T03:04:05.000001Z"
	staged     = "2026-01-02T03:04:05.100001Z"
	terminated = "2026-01-02T03:04:05Z"
	bodies     = "RequestResponse"
	metadata   = "Metadata"
	digitCount = 9
)

const (
	admin          = "admin"
	anyURI         = "/x"
	appsGroup      = "apps"
	appsVersion    = "apps/v1"
	claimLabel     = "claim"
	coreVersion    = "v1"
	deployment     = "Deployment"
	deployments    = "deployments"
	finalizer      = "example.com/hold"
	firstID        = "audit-1"
	keyAPIVersion  = "apiVersion"
	keyDetails     = "details"
	keyDryRun      = "dryRun"
	keyGroup       = "apiGroup"
	keyID          = "auditID"
	keyItems       = "items"
	keyKind        = "kind"
	keyLevel       = "level"
	keyMetadata    = "metadata"
	keyName        = "name"
	keyNamespace   = "namespace"
	keyReceived    = "requestReceivedTimestamp"
	keyRequest     = "requestObject"
	keyResource    = "resource"
	keyResponse    = "responseObject"
	keyStaged      = "stageTimestamp"
	keySubresource = "subresource"
	keyUID         = "uid"
	keyURI         = "requestURI"
	keyUser        = "user"
	keyUsername    = "username"
	keyVerb        = "verb"
	keyVersion     = "resourceVersion"
	missingFile    = "/nonexistent"
	newline        = "\n"
	no             = "n"
	pods           = "pods"
	policyDry      = "pairing.telark.io/dry"
	policyOld      = "pairing.telark.io/old"
	policySame     = "pairing.telark.io/same"
	retriedLabel   = "retried"
	secondID       = "audit-2"
	statusKind     = "Status"
	statusLabel    = "status"
	user           = "alice"
	wide           = "é"
	yes            = "y"
)

const (
	none = 0
	one  = 1
	two  = 2

	digitBase   = 4
	otherDigit  = 3
	firstDigits = 8
	decimalBase = 10
	loopback    = 127
	fileMode    = 0o600
	allEvents   = 69
	longName    = 100
	longID      = 200
	managerRest = 63
	idLimit     = 128
	agentLimit  = 128
	versionBits = 64
	// The recorded events that count as retried without the second policy, and with both.
	retriedAlone = 45
	retriedBoth  = 17
	unchanged    = 4
	created      = 28
	versioned    = 16
	bulkItems    = 3
	itemLimit    = 5000
	longZeros    = 100_000
)

type object = map[string]any

type change func(event object)

func event(changes ...change) object {
	raw := object{
		keyKind: "Event", keyAPIVersion: "audit.k8s.io/v1", keyLevel: bodies, keyID: firstID, "stage": "ResponseComplete",
		keyURI: "/apis/apps/v1/namespaces/shop/deployments/web?fieldManager=m1", keyVerb: model.VerbPatch,
		keyUser: object{keyUsername: user, "groups": []string{"devs"}}, "sourceIPs": []string{"192.0.2.1"}, "userAgent": "kubectl/v1.37.0 (linux)",
		"objectRef":      object{keyResource: deployments, keyNamespace: namespace, keyName: objectName, keyGroup: appsGroup},
		"responseStatus": object{"code": longID},
		keyReceived:      received, keyStaged: staged,
	}
	for _, apply := range changes {
		apply(raw)
	}
	return raw
}

func set(key string, value any) change {
	return func(event object) { event[key] = value }
}

func ref(fields object) change {
	return func(event object) {
		merged := object{keyResource: deployments, keyNamespace: namespace, keyName: objectName, keyGroup: appsGroup}
		maps.Copy(merged, fields)
		event["objectRef"] = merged
	}
}

func code(status int) change {
	return set("responseStatus", object{"code": status})
}

func answer(kind string, meta object) change {
	return set(keyResponse, object{keyKind: kind, keyAPIVersion: appsVersion, keyMetadata: meta, "spec": object{"replicas": one}})
}

func note(annotations map[string]string) change {
	return set("annotations", annotations)
}

func policy(old, same string) map[string]string {
	notes := map[string]string{ingest.PolicyPrefix + ingest.KeyOld: old, ingest.PolicyPrefix + ingest.KeyUID: uid}
	if same != "" {
		notes[ingest.PolicyPrefix+ingest.KeySame] = same
	}
	if version, err := strconv.ParseUint(old, decimalBase, versionBits); err == nil {
		digits(notes, version)
	}
	return notes
}

func digits(notes map[string]string, version uint64) {
	for position := range digitCount {
		notes[digit(position, version%digitBase)] = yes
		version /= digitBase
	}
}

func digit(position int, value uint64) string {
	prefix := "pairing.telark.io/"
	if position > otherDigit {
		prefix = "pairing-digits.telark.io/"
	}
	return fmt.Sprintf("%sr%d%d", prefix, position, value)
}

func with(notes map[string]string, key, value string) map[string]string {
	notes[key] = value
	return notes
}

func encode(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func list(events ...string) string {
	return `{"kind":"EventList","apiVersion":"audit.k8s.io/v1","metadata":{},"items":[` + strings.Join(events, ",") + `]}`
}

func decodeText(t *testing.T, raw string) (events []model.Event, skipped int) {
	t.Helper()
	events, skipped, err := audit.Decode(strings.NewReader(list(raw)), model.InputWebhook, "")
	if err != nil {
		t.Fatal(err)
	}
	return events, skipped
}

func kept(t *testing.T, raw string) model.Event {
	t.Helper()
	events, skipped := decodeText(t, raw)
	if len(events) != one || skipped != none {
		t.Fatalf("kept %d and skipped %d events, want 1 and 0", len(events), skipped)
	}
	return events[none]
}

func dropped(t *testing.T, raw string) {
	t.Helper()
	if events, skipped := decodeText(t, raw); len(events) != none || skipped != one {
		t.Errorf("kept %+v and skipped %d events, want none and 1", events, skipped)
	}
}

func equal[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", name, got, want)
	}
}
