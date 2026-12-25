package record

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/contract"
)

const (
	hiddenName  = "License_Code"
	namesOnly   = "features.releases.hiddenNames"
	patternOnly = "features.releases.hiddenPatterns"
	longText    = 4090
	hiddenA     = "add data.a ><secret>"
	firstOne    = "[0]"
)

func hiding(t *testing.T, names, patterns []string) *releases.Hiding {
	t.Helper()
	h, err := releases.NewHiding(names, patterns)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHidingAddsToTheRules(t *testing.T) {
	h := hiding(t, []string{hiddenName, "tan"}, []string{`acct-\d{4}`, `^\$$`})
	for _, tc := range []struct{ name, key, value, want string }{
		{"a name, whatever its noise and case", "LICENSE-code", valueX, "add data.LICENSE-code ><secret>"},
		{"a name inside a longer one", "old.licensecode.2", valueX, "add data.old.licensecode.2 ><secret>"},
		{"a name in a properties file", nameA, "mode=x\nlicense.code = 7", hiddenA},
		{"a name in a flag", nameA, `["--license-code","7"]`, hiddenA},
		{"a name in plain words", nameA, "the license code is due", "add data.a >the license code is due"},
		{"a pattern", nameA, "pay acct-1234 now", hiddenA},
		{"a pattern in the name of a field", "acct-1234", "", "add <secret> >"},
		{"a pattern across the cut", nameA, strings.Repeat("- ", longText/two) + "acct-1234", hiddenA},
		{"a dollar", nameA, "$", hiddenA},
		{"a built-in rule", "password", valueX, "add data.password ><secret>"},
		{"nothing", nameA, "acct-12", "add data.a >acct-12"},
	} {
		changes, texts, _ := h.Diff(object(configMap, m{dataField: m{}}), object(configMap, m{dataField: m{tc.key: tc.value}}), hashKey)
		rec := releases.Record{Producer: "p", Seq: one, Resource: "configmaps", Write: &releases.Write{Changes: changes}}
		releases.Sealing{Keys: contract.Keys(t)}.Seal(&rec, texts)
		if got := readable(t, &rec); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestHidingRefuses(t *testing.T) {
	nameError := " must be 1 to 64 letters, digits, '.', '_' or '-', with a letter or digit among them"
	patternError := " must be a Go regular expression of 1 to 256 characters"
	matchesAll := " matches an empty text, so it would hide every value"
	for _, tc := range []struct {
		names, patterns []string
		want            string
	}{
		{names: slices.Repeat([]string{nameA}, releases.MaxHiddenNames+one), want: namesOnly + " holds more than 50 entries"},
		{patterns: slices.Repeat([]string{nameA}, releases.MaxHiddenPatterns+one), want: patternOnly + " holds more than 20 entries"},
		{names: []string{nameA, ""}, want: namesOnly + "[1]" + nameError},
		{names: []string{"-._"}, want: namesOnly + firstOne + nameError},
		{names: []string{"a b"}, want: namesOnly + firstOne + nameError},
		{names: []string{strings.Repeat(nameA, releases.MaxHiddenNameLength+one)}, want: namesOnly + firstOne + nameError},
		{patterns: []string{nameA, nameB, "acct(" + valueX}, want: patternOnly + "[2]" + patternError},
		{patterns: []string{`(?=a)`}, want: patternOnly + firstOne + patternError},
		{patterns: []string{strings.Repeat("é", releases.MaxHiddenPatternLength+one)}, want: patternOnly + firstOne + patternError},
		{patterns: []string{""}, want: patternOnly + firstOne + matchesAll},
		{patterns: []string{"a*"}, want: patternOnly + firstOne + matchesAll},
	} {
		h, err := releases.NewHiding(tc.names, tc.patterns)
		if h != nil || err == nil || err.Error() != tc.want {
			t.Errorf("got %v, want %q", err, tc.want)
		}
	}
}

func TestHidingTakesTheLargestLists(t *testing.T) {
	names, patterns := make([]string, none, releases.MaxHiddenNames), make([]string, none, releases.MaxHiddenPatterns)
	for i := range releases.MaxHiddenNames {
		names = append(names, fmt.Sprintf("%0*d", releases.MaxHiddenNameLength, i))
	}
	for i := range releases.MaxHiddenPatterns {
		patterns = append(patterns, fmt.Sprintf("%0*d", releases.MaxHiddenPatternLength, i))
	}
	hiding(t, names, append(patterns[:releases.MaxHiddenPatterns-one], strings.Repeat("é", releases.MaxHiddenPatternLength)))
}
