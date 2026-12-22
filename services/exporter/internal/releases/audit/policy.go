package audit

import (
	"strconv"

	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	policyOld  = ingest.PolicyPrefix + ingest.KeyOld
	policyUID  = ingest.PolicyPrefix + ingest.KeyUID
	policySame = ingest.PolicyPrefix + ingest.KeySame
	policyDry  = ingest.PolicyPrefix + ingest.KeyDry
	dryNo      = ingest.DryNo
)

// The replaced version is the key of every claim, so annotations without a readable one prove nothing.
func policyOf(annotations map[string]string) *model.Policy {
	old := annotations[policyOld]
	version, _ := strconv.ParseUint(old, decimal, uintBits)
	if old != model.OldNone && strconv.FormatUint(version, decimal) != old {
		return nil
	}
	same, judged := annotations[policySame]
	digits := digitsOf(annotations)
	policy := &model.Policy{Old: old, UID: clean(annotations[policyUID], maxIDBytes), Same: same == ingest.SameYes, Digits: digits}
	if old == model.OldNone {
		policy.Retried = judged || digits != nil
	} else {
		policy.Retried = !matches(digits, version)
	}
	return policy
}

func digitsOf(annotations map[string]string) []byte {
	digits, seen := make([]byte, ingest.Positions), false
	for position := range digits {
		prefix := ingest.PolicyPrefix
		if position >= ingest.PolicyPositions {
			prefix = ingest.DigitsPrefix
		}
		for digit := range ingest.DigitBase {
			if _, set := annotations[prefix+ingest.KeyDigit+strconv.Itoa(position)+strconv.Itoa(digit)]; set {
				digits[position] |= one << digit
				seen = true
			}
		}
	}
	if !seen {
		return nil
	}
	return digits
}

// A retry on another version leaves a second digit, or one that isn't the version's own. A missing digit hides one.
func matches(digits []byte, version uint64) bool {
	for _, set := range digits {
		if set != one<<(version%ingest.DigitBase) {
			return false
		}
		version /= ingest.DigitBase
	}
	return len(digits) == ingest.Positions
}
