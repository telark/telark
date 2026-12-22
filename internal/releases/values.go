package releases

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"regexp"
	"strings"
)

var (
	secretNames = []string{
		"password", "passwd", "passphrase", "secret", "token", "apikey", "privatekey", "accesskey", "credential", "dsn",
		"connectionstring", "authorization", "cookie",
	}
	nameNoise    = strings.NewReplacer("_", emptyString, "-", emptyString, ".", emptyString)
	secretValues = regexp.MustCompile(strings.Join([]string{
		`-----BEGIN [A-Z ]*PRIVATE KEY`, `eyJ[\w-]{8,}\.[\w-]{8,}\.`, `\b(AKIA|ASIA)[A-Z0-9]{16}\b`, `\bAIza[\w-]{35}`,
		`\bgh[pousr]_\w{20,}`, `://[^/\s:@]+:[^/\s@]+@`,
	}, "|"))
	randomWord = regexp.MustCompile(`[A-Za-z0-9+/_=-]{24,}`)
)

// NewValue hashes data under a key made for it alone: once the key is erased, the hash cannot confirm a guess.
func NewValue(data string) Value {
	key := make([]byte, valueKeyBytes)
	_, _ = rand.Read(key) // never fails: crypto/rand ends the process instead
	return Value{Hash: HashValue(key, data), Key: key, Data: data}
}

func HashValue(key []byte, data string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))
}

func LikelySecret(path, value string) bool {
	name := nameNoise.Replace(strings.ToLower(path))
	for _, s := range secretNames {
		if strings.Contains(name, s) {
			return true
		}
	}
	return secretValues.MatchString(value) || hasRandomWord(value)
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
