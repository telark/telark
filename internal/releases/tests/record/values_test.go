package record

import (
	"testing"

	"github.com/telark/telark/internal/releases"
)

func TestLikelySecret(t *testing.T) {
	for _, tc := range []struct {
		name, path, value string
		want              bool
	}{
		{"by path", "data.DB_PASSWORD", valueX, true},
		{"by path with noise", "data.api-key", valueX, true},
		{"env entry", "spec.containers[web].env[GITHUB_TOKEN].value", valueX, true},
		{"private key", dataA, "-----BEGIN RSA PRIVATE KEY-----", true},
		{"web token", dataA, "eyJhbGciOiJI.eyJzdWIiOiIx.c2ln", true},
		{"cloud key", dataA, "AKIAABCDEFGHIJKLMNOP", true},
		{"user in a URL", dataA, "postgres://app:pw@db/x", true},
		{"random word", dataA, "q7Zp2LmX9vB4nK8sT1wR6yH3", true},
		{"flag with equals", "args", `["--db-password=hunter2"]`, true},
		{"flag with its value apart", "args", `["--api-key","hunter2"]`, true},
		{"flag in a command line", "command", `sh -c "login --token hunter2"`, true},
		{"properties file", "data.app.properties", "db.url=x\ndb.password = hunter2\n", true},
		{"yaml file", "data.config.yaml", "db:\n  Password: hunter2\n", true},
		{"json file", "data.config.json", `{"clientSecret": "hunter2"}`, true},
		{"whole env list", "env", `[{"name":"DB_PASSWORD","value":"hunter2"}]`, true},
		{"image named after secrets", "image", "ghcr.io/x/external-secrets:v1.2", false},
		{"image digest", "image", "web@sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", false},
		{"long plain word", dataA, "a-long-name-without-any-digit-in-it", false},
		{"repeating word", dataA, "Aa1Aa1Aa1Aa1Aa1Aa1Aa1Aa1", false},
		{"plain text", dataA, "3 replicas", false},
	} {
		if got := releases.LikelySecret(tc.path, tc.value); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestValueJSONCannotHoldIsEmpty(t *testing.T) {
	rec := sealed(t, object(configMap, m{}), object(configMap, m{valueX: make(chan int)}))
	if got := readable(t, &rec); len(got) != one || got[none] != "add x >" {
		t.Errorf("got %q", got)
	}
}
