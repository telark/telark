package releases

import (
	"encoding/hex"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
)

const secretWords = `(?:password|passwd|passphrase|secret|token|api[-_.]?key|private[-_.]?key|access[-_.]?key|credential|dsn|` +
	`connection[-_.]?string|authorization|cookie)`

var (
	secretNames = []string{
		"password", "passwd", "passphrase", "secret", "token", "apikey", "privatekey", "accesskey", "credential", "dsn",
		"connectionstring", "authorization", "cookie",
	}
	nameNoise = strings.NewReplacer("_", emptyString, "-", emptyString, ".", emptyString)
	// Each shape by a text it always holds: looking for that first is far faster than the expression.
	secretValues = map[string]*regexp.Regexp{
		"PRIVATE KEY": regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY`),
		"eyJ":         regexp.MustCompile(`eyJ[\w-]{8,}\.[\w-]{8,}\.`),
		"AKIA":        regexp.MustCompile(`\bAKIA[A-Z0-9]{16}\b`),
		"ASIA":        regexp.MustCompile(`\bASIA[A-Z0-9]{16}\b`),
		"AIza":        regexp.MustCompile(`\bAIza[\w-]{35}`),
		"gh":          regexp.MustCompile(`\bgh[pousr]_\w{20,}`),
		"://":         regexp.MustCompile(`://[^/\s:@]+:[^/\s@]+@`),
	}
	// A command line, a properties file or a list compared as a whole names its secrets inside the value.
	namedSecrets = namedIn(secretWords)
	randomWord   = regexp.MustCompile(`[A-Za-z0-9+/_=-]{24,}`)
)

func namedIn(words string) *regexp.Regexp {
	return regexp.MustCompile(strings.Join([]string{
		`(?i)` + words + `[\w.-]*(?:["'\\]+\s*[:,]|\s*:\s|\s*=)\s*["'\\]*[^\s"'\\]`,
		`-[\w-]*` + words + `[\w-]*["'\\]*[\s,]+\S`,
	}, "|"))
}

func LikelySecret(path, value string) bool {
	return namesSecret(path) || namesSecret(value) && namedSecrets.MatchString(value) || hasSecretShape(value) || hasRandomWord(value)
}

func namesSecret(text string) bool { return holdsName(text, secretNames) }

func holdsName(text string, names []string) bool {
	text = bareName(text)
	return slices.ContainsFunc(names, func(name string) bool { return strings.Contains(text, name) })
}

func bareName(text string) string { return nameNoise.Replace(strings.ToLower(text)) }

func hasSecretShape(value string) bool {
	for mark, shape := range secretValues {
		if strings.Contains(value, mark) && shape.MatchString(value) {
			return true
		}
	}
	return false
}

// Image digests and hex checksums are not secrets, and compare needs them readable.
func hasRandomWord(value string) bool {
	for _, w := range randomWord.FindAllString(value, -1) {
		if _, err := hex.DecodeString(w); err != nil && mixedClasses(w) && entropy(w) >= minEntropy {
			return true
		}
	}
	return false
}

func mixedClasses(w string) bool {
	return strings.ContainsAny(w, "0123456789") && strings.ToLower(w) != w && strings.ToUpper(w) != w
}

func entropy(w string) float64 {
	seen := map[rune]float64{}
	for _, c := range w {
		seen[c]++
	}
	total, sum := float64(len(w)), float64(none)
	for _, n := range seen {
		sum -= n / total * math.Log2(n/total)
	}
	return sum
}

func render(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return emptyString
	}
	return string(raw)
}
