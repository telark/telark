package audit

import (
	"strings"
	"testing"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func policyOf(t *testing.T, notes map[string]string) *model.Policy {
	t.Helper()
	got := kept(t, encode(t, event(note(notes))))
	return got.Policy
}

func TestDigitsAtEveryPosition(t *testing.T) {
	for position := range digitCount {
		for value := range uint64(digitBase) {
			version := value << (two * position)
			notes := policy(decimal(version), no)
			got := policyOf(t, notes)
			equal(t, retriedLabel, got.Retried, false)
			equal(t, "digit", got.Digits[position], byte(one)<<value)
			notes[digit(position, (value+one)%4)] = yes
			equal(t, "retried with a second digit", policyOf(t, notes).Retried, true)
			delete(notes, digit(position, value))
			equal(t, "retried with only another version's digit", policyOf(t, notes).Retried, true)
			delete(notes, digit(position, (value+one)%4))
			equal(t, "retried without a digit", policyOf(t, notes).Retried, true)
		}
	}
}

func TestWithoutDigits(t *testing.T) {
	bare := map[string]string{policyOld: oldVersion, policySame: no}
	equal(t, retriedLabel, policyOf(t, bare).Retried, true)
	create := map[string]string{policyOld: model.OldNone, digit(one, two): yes}
	equal(t, "retried create", policyOf(t, create).Retried, true)
}

func TestUnreadableReplacedVersions(t *testing.T) {
	for _, old := range []string{"", "x", "-1", "+5", "1e3", "007", "18446744073709551616", strings.Repeat("0", longZeros) + "5"} {
		if got := policyOf(t, map[string]string{policyOld: old, policySame: yes}); got != nil {
			t.Errorf("a policy with the replaced version %.20q: %+v", old, got)
		}
	}
}
