package releases

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// An error names the setting and the position alone: what someone hides can be telling in itself.
const (
	errHiddenCount = "%s holds more than %d entries"
	errHiddenEntry = "%s[%d] %w"
)

var (
	errHiddenName = fmt.Errorf("must be 1 to %d letters, digits, '.', '_' or '-', with a letter or digit among them", MaxHiddenNameLength)
	errPattern    = fmt.Errorf("must be a Go regular expression of 1 to %d characters", MaxHiddenPatternLength)
	errMatchesAll = errors.New("matches an empty text, so it would hide every value")

	hiddenName = regexp.MustCompile(`^[\w.-]*[A-Za-z0-9][\w.-]*$`)
)

// NewHiding reads what a user hides on top of the built-in rules. A name counts wherever a built-in one does.
func NewHiding(names, patterns []string) (*Hiding, error) {
	if len(names) > MaxHiddenNames {
		return nil, fmt.Errorf(errHiddenCount, SettingHiddenNames, MaxHiddenNames)
	}
	if len(patterns) > MaxHiddenPatterns {
		return nil, fmt.Errorf(errHiddenCount, SettingHiddenPatterns, MaxHiddenPatterns)
	}
	h := &Hiding{}
	words := make([]string, none, len(names))
	for i, name := range names {
		if len(name) > MaxHiddenNameLength || !hiddenName.MatchString(name) {
			return nil, fmt.Errorf(errHiddenEntry, SettingHiddenNames, i, errHiddenName)
		}
		bare := bareName(name)
		h.names = append(h.names, bare)
		words = append(words, strings.Join(strings.Split(bare, emptyString), nameGap))
	}
	h.inside = namedIn(`(?:` + strings.Join(words, "|") + `)`)
	for i, text := range patterns {
		p, err := regexp.Compile(text)
		if err != nil || utf8.RuneCountInString(text) > MaxHiddenPatternLength {
			return nil, fmt.Errorf(errHiddenEntry, SettingHiddenPatterns, i, errPattern)
		}
		if p.MatchString(emptyString) {
			return nil, fmt.Errorf(errHiddenEntry, SettingHiddenPatterns, i, errMatchesAll)
		}
		h.patterns = append(h.patterns, p)
	}
	return h, nil
}

func (h *Hiding) hides(path, value string) bool {
	return h != nil && (holdsName(path, h.names) || holdsName(value, h.names) && h.inside.MatchString(value) ||
		slices.ContainsFunc(h.patterns, func(p *regexp.Regexp) bool { return p.MatchString(value) }))
}
