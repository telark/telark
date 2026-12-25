package audit

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const trialPrefix = "audit-check.telark.io/"

type counts struct {
	kept, skipped, retried, same, creates, versions, gone, items int
}

// The events were recorded with a trial policy of another name, which had only the first four digit positions.
func eksEvents(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../testdata/audit-eks-1.37.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), trialPrefix, "pairing.telark.io/")
}

func tally(t *testing.T, lines string) counts {
	t.Helper()
	events, skipped, err := audit.DecodeLines(strings.NewReader(lines), model.InputFile, importer)
	if err != nil {
		t.Fatal(err)
	}
	got := counts{kept: len(events), skipped: skipped}
	for i := range events {
		event := &events[i]
		if event.Policy == nil || event.Importer != importer || event.Input != model.InputFile {
			t.Fatalf("event %d: %+v", i, event)
		}
		got.retried += count(event.Policy.Retried)
		got.same += count(event.Policy.Same)
		got.creates += count(event.Policy.Old == model.OldNone)
		got.versions += count(event.Version != "")
		got.gone += count(event.Gone)
		got.items += len(event.Items)
	}
	return got
}

func count(yes bool) int {
	if yes {
		return one
	}
	return none
}

func counted(retried int) counts {
	return counts{kept: allEvents, retried: retried, same: unchanged, creates: created, versions: versioned, gone: one, items: bulkItems}
}

// 41 events name a replaced version with four digits only, and 4 creates carry an update's marks.
func TestEKSEventsWithoutTheSecondPolicy(t *testing.T) {
	want := counted(retriedAlone)
	equal(t, "counts", tally(t, eksEvents(t)), want)
}

func TestEKSEventsWithBothPolicies(t *testing.T) {
	var lines []string
	for line := range strings.Lines(eksEvents(t)) {
		var event object
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		notes, ok := event["annotations"].(object)
		if !ok {
			t.Fatal("an event has no annotations")
		}
		old, ok := notes[policyOld].(string)
		if !ok {
			t.Fatal("an event has no replaced version")
		}
		if version, err := strconv.ParseUint(old, decimalBase, versionBits); err == nil {
			version >>= firstDigits
			for position := digitBase; position < digitCount; position++ {
				notes[digit(position, version%digitBase)] = yes
				version /= digitBase
			}
		}
		lines = append(lines, encode(t, event))
	}
	want := counted(retriedBoth)
	equal(t, "counts", tally(t, strings.Join(lines, newline)), want)
}
