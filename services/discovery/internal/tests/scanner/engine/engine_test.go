package engine_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/engine"
	"github.com/telark/telark/services/discovery/internal/tests/scanner/testutil"
)

const (
	none = iota
	one
	two
	three

	first    = "a"
	debian   = "debian"
	maxText  = 512
	argsFile = "args"
	argsText = "args = %s"
	sbom     = "sbom"
	out      = "out"
)

// The fake records its arguments and environment beside itself, then does what the body says.
const (
	record = `d=$(dirname "$0"); echo "$@" >> "$d/args"; env >> "$d/env"
o=""; p=""; for a; do [ "$p" = "--output" ] && o=$a; p=$a; done` + "\n"
	limit    = 20 * time.Second
	updated  = `{"Version":2,"UpdatedAt":"2026-12-14T07:10:27.921487845Z"}`
	updateAt = 1797232227
	osReport = `{"Metadata":{"OS":{"Family":"debian","Name":"12.11","EOSL":true}},"Results":[
{"Target":"/data/tmp/sbom (debian 12.11)","Class":"os-pkgs","Type":"debian","Vulnerabilities":[
{"VulnerabilityID":"CVE-1","PkgName":"openssl","InstalledVersion":"3.0","FixedVersion":"3.1",
"Severity":"HIGH","SeveritySource":"debian","Status":"fixed","Title":"a\nb","PrimaryURL":"https://avd.example.com/CVE-1"},
{"VulnerabilityID":"CVE-1","PkgName":"openssl","InstalledVersion":"3.0","Severity":"HIGH"},
{"VulnerabilityID":"CVE-2","PkgName":"zlib","InstalledVersion":"1.0","Severity":"NEGLIGIBLE","PrimaryURL":"javascript:alert(1)"}]},
{"Target":"app/lib.jar","Class":"lang-pkgs","Type":"jar","Vulnerabilities":[
{"VulnerabilityID":"CVE-3","PkgName":"log4j","InstalledVersion":"2.0","Severity":"CRITICAL"}]}]}`
	ghsa         = "ghsa"
	scoredReport = `{"Results":[{"Class":"os-pkgs","Type":"debian","Vulnerabilities":[
{"VulnerabilityID":"CVE-1","PkgName":"openssl","InstalledVersion":"3.0","Severity":"HIGH","SeveritySource":%q,"CVSS":%s}]}]}`
)

func trivy(t *testing.T, body string) (engineUnderTest *engine.Trivy, bin, cache string) {
	t.Helper()
	bin = testutil.Script(t, record+body)
	cache = t.TempDir()
	return engine.New(engine.Settings{
		Binary: bin, CacheDir: cache, TempDir: t.TempDir(), MaxImageMB: 100, ImageTimeout: limit, MatchTimeout: limit, DBTimeout: limit,
		DBRepository: "mirror.example.com/trivy-db:2", JavaRepository: "mirror.example.com/trivy-java-db:1",
	}), bin, cache
}

func recorded(t *testing.T, bin, name string) string {
	t.Helper()
	raw, err := fs.ReadFile(os.DirFS(filepath.Dir(bin)), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func image() imagedata.RegistryImage {
	return imagedata.RegistryImage{Repository: testutil.Repository, Digest: testutil.Digest(first)}
}

func TestSBOMPullsByDigestWithoutTelarksSecrets(t *testing.T) {
	t.Setenv("REDIS_PASSWORD", "valkey-secret")
	t.Setenv("TELARK_SCANNER_SIGNING_KEY", "signing-secret")
	t.Setenv("SSL_CERT_FILE", "/etc/ca.crt")
	e, bin, _ := trivy(t, `echo '{}' > "$o"`)
	out := filepath.Join(t.TempDir(), sbom)
	if err := e.SBOM(t.Context(), image(), "pull-token", out); err != nil {
		t.Fatal(err)
	}
	args, env := recorded(t, bin, argsFile), recorded(t, bin, "env")
	for _, want := range []string{
		"--disable-telemetry", "--skip-version-check", "--image-src=remote", "--format=cyclonedx", "--skip-db-update",
		"--max-image-size=100MB", "--platform=linux/" + runtime.GOARCH, "-- " + testutil.Repository + "@" + testutil.Digest(first),
	} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q: %s", want, args)
		}
	}
	if strings.Contains(args, "pull-token") || strings.Contains(args, "secret") {
		t.Errorf("args hold a token or scan for secrets: %s", args)
	}
	if !strings.Contains(env, "TRIVY_REGISTRY_TOKEN=pull-token") || !strings.Contains(env, "SSL_CERT_FILE=/etc/ca.crt") {
		t.Errorf("env lacks the token or the CA file: %s", env)
	}
	if strings.Contains(env, "-secret") {
		t.Errorf("env holds the pod's secrets: %s", env)
	}
}

func TestSBOMRefusesWhatIsNoReference(t *testing.T) {
	e, _, _ := trivy(t, "")
	for _, bad := range []imagedata.RegistryImage{
		{Repository: "--config=/x", Digest: testutil.Digest(first)}, {Repository: "nginx", Digest: testutil.Digest(first)},
		{Repository: testutil.Repository, Digest: "latest"},
	} {
		if err := e.SBOM(t.Context(), bad, "", out); err == nil {
			t.Errorf("%+v was run", bad)
		}
	}
}

func TestSBOMDownloadsTheJavaIndexOnce(t *testing.T) {
	body := `case "$*" in *--download-java-db-only*) touch "$d/java"; exit 0;; esac
[ -f "$d/java" ] || { echo "ERROR [javadb] The first run cannot skip downloading Java DB" >&2; exit 1; }`
	e, bin, _ := trivy(t, body)
	if err := e.SBOM(t.Context(), image(), "", out); err != nil {
		t.Fatal(err)
	}
	if args := recorded(t, bin, argsFile); !strings.Contains(args, "--java-db-repository=mirror.example.com/trivy-java-db:1") {
		t.Fatalf(argsText, args)
	}
	e, _, _ = trivy(t, `echo "The first run cannot skip downloading Java DB" >&2; case "$*" in *only*) echo "dial tcp: no route" >&2;; esac; exit 1`)
	if err := e.SBOM(t.Context(), image(), "", out); err == nil {
		t.Fatal("a missing java index is no success")
	}
}

func TestFailuresAreNamed(t *testing.T) {
	tests := []struct {
		name, body, want string
		token            bool
	}{
		{"refused", `echo "* remote error: GET https://r/v2/: UNAUTHORIZED: authentication required" >&2; exit 1`, imagedata.RegistryAuth, true},
		{"denied", `echo "* remote error: GET https://ghcr.io/token?x: DENIED: requested access" >&2; exit 1`, imagedata.RegistryAuth, true},
		{"rate limit", `echo "TOOMANYREQUESTS: You have reached your pull rate limit" >&2; exit 1`, imagedata.RegistryUnreachable, true},
		{"missing", `echo "remote error: GET x: MANIFEST_UNKNOWN: manifest unknown" >&2; exit 1`, imagedata.RegistryMissing, false},
		{"away", `echo 'remote error: Get "https://r.invalid/v2/": dial tcp: no such host' >&2; exit 1`, imagedata.RegistryUnreachable, false},
		{"size", `echo "compressed image size 3.34MB exceeds maximum allowed size 1MB" >&2; exit 1`, imagedata.RegistryTooLarge, false},
		{"platform", `echo "no child with platform linux/s390x in index" >&2; exit 1`, imagedata.ScanPlatform, false},
		{"no database", `echo "The first run cannot skip downloading DB" >&2; exit 1`, imagedata.ScanNoDatabase, false},
		{"trivy's own timeout", `echo "Provide a higher timeout value" >&2; exit 1`, imagedata.ScanTimeout, false},
		{"killed for memory", `kill -9 $$`, imagedata.RegistryTooLarge, false},
		{"anything else", `head -c 20000 /dev/zero | tr '\0' x >&2; echo boom >&2; exit 1`, imagedata.ScanError, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _, _ := trivy(t, tt.body)
			err := e.SBOM(t.Context(), image(), "", out)
			if got := engine.ReasonOf(err); got != tt.want || engine.NeedsToken(err) != tt.token {
				t.Fatalf("reason = %q, token = %t, err = %v", got, engine.NeedsToken(err), err)
			}
			if len(err.Error()) > 1000 {
				t.Fatalf("the error holds %d bytes of output", len(err.Error()))
			}
		})
	}
	if got := engine.ReasonOf(engine.TooLarge(two)); got != imagedata.RegistryTooLarge {
		t.Fatalf("reason = %q", got)
	}
}

func TestRunStops(t *testing.T) {
	bin := testutil.Script(t, "exec sleep 30")
	e := engine.New(engine.Settings{
		Binary: bin, TempDir: t.TempDir(), CacheDir: t.TempDir(), ImageTimeout: 50 * time.Millisecond, MatchTimeout: limit,
	})
	if got := engine.ReasonOf(e.SBOM(t.Context(), image(), "", out)); got != imagedata.ScanTimeout {
		t.Fatalf("reason = %q, want timeout", got)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := e.Match(ctx, sbom); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the caller's", err)
	}
}

func TestMatchReadsFindings(t *testing.T) {
	e, bin, _ := trivy(t, "cat > \"$o\" <<'JSON'\n"+osReport+"\nJSON\n")
	got, err := e.Match(t.Context(), "/data/sbom")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Supported || got.OS != "debian 12.11" || !got.OSEndOfLife {
		t.Fatalf("result = %+v", got)
	}
	want := []imagedata.ScanFinding{
		{
			ID: "CVE-1", Package: "openssl", Version: "3.0", FixedVersion: "3.1", Severity: imagedata.SeverityHigh, SeveritySource: debian,
			Status: "fixed", Title: "ab", URL: "https://avd.example.com/CVE-1", Type: debian,
		},
		{ID: "CVE-2", Package: "zlib", Version: "1.0", Severity: imagedata.SeverityUnknown, Type: debian},
		{ID: "CVE-3", Package: "log4j", Version: "2.0", Severity: imagedata.SeverityCritical, Type: "jar", Target: "app/lib.jar"},
	}
	if !slices.Equal(got.Findings, want) {
		t.Errorf("findings = %+v, want %+v", got.Findings, want)
	}
	if args := recorded(t, bin, argsFile); !strings.Contains(args, "--scanners=vuln") || !strings.Contains(args, "--skip-db-update") {
		t.Errorf(argsText, args)
	}
}

func TestMatchBoundsText(t *testing.T) {
	e, _, _ := trivy(t, `target=$(head -c 900 /dev/zero | tr '\0' x)
printf '{"Results":[{"Class":"lang-pkgs","Target":"%s","Vulnerabilities":[{"VulnerabilityID":"C"}]}]}' "$target" > "$o"`)
	got, err := e.Match(t.Context(), sbom)
	if err != nil || len(got.Findings) != one || len(got.Findings[none].Target) != maxText {
		t.Fatalf("result = %+v, err = %v", got, err)
	}
}

// The client's answer cap counts bytes as JSON, where "<" takes six.
func TestMatchBoundsTextAsJSON(t *testing.T) {
	e, _, _ := trivy(t, `target=$(head -c 900 /dev/zero | tr '\0' '<')
printf '{"Results":[{"Class":"lang-pkgs","Target":"%s","Vulnerabilities":[{"VulnerabilityID":"C"}]}]}' "$target" > "$o"`)
	got, err := e.Match(t.Context(), sbom)
	if err != nil || len(got.Findings) != one || got.Findings[none].Target != strings.Repeat("<", maxText/len(`\u003c`)) {
		t.Fatalf("result = %+v, err = %v", got, err)
	}
}

func TestMatchTellsUnsupportedFromClean(t *testing.T) {
	for body, want := range map[string]bool{`{"Metadata":{}}`: false, `{"Metadata":{"OS":{"Family":"alpine","Name":"3.22"}},"Results":[]}`: true} {
		e, _, _ := trivy(t, `echo '`+body+`' > "$o"`)
		if got, err := e.Match(t.Context(), sbom); err != nil || got.Supported != want {
			t.Errorf("%s: %+v, %v", body, got, err)
		}
	}
	for _, body := range []string{`echo '{' > "$o"`, `true`} {
		e, _, _ := trivy(t, body)
		if _, err := e.Match(t.Context(), sbom); err == nil {
			t.Errorf("%s: no error", body)
		}
	}
}

func TestRefreshUpdatesWhatIsThere(t *testing.T) {
	e, bin, cache := trivy(t, "")
	if err := e.Refresh(t.Context()); err != nil || e.DatabaseAt() != none {
		t.Fatalf("err = %v, database = %d", err, e.DatabaseAt())
	}
	args := recorded(t, bin, argsFile)
	if strings.Contains(args, "java-db-only") || !strings.Contains(args, "--db-repository=mirror.example.com/trivy-db:2") {
		t.Fatalf(argsText, args)
	}
	for _, dir := range []string{"db", "java-db"} {
		if err := os.MkdirAll(filepath.Join(cache, dir), testutil.DirMode); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cache, dir, "metadata.json"), []byte(updated), testutil.FileMode); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Refresh(t.Context()); err != nil || !strings.Contains(recorded(t, bin, argsFile), "--download-java-db-only") {
		t.Fatalf("err = %v, want the java index updated too", err)
	}
	checkDatabaseAt(t, e, updateAt)
	if err := os.WriteFile(filepath.Join(cache, "db", "metadata.json"), []byte("{"), testutil.FileMode); err != nil {
		t.Fatal(err)
	}
	checkDatabaseAt(t, e, none)
}

func checkDatabaseAt(t *testing.T, e *engine.Trivy, want int64) {
	t.Helper()
	if got := e.DatabaseAt(); got != want {
		t.Fatalf("database = %d, want %d", got, want)
	}
}

func TestEngineNeedsItsFolders(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none")
	for _, settings := range []engine.Settings{
		{Binary: "trivy", TempDir: missing, CacheDir: missing, ImageTimeout: limit, MatchTimeout: limit},
		{Binary: missing, TempDir: t.TempDir(), CacheDir: missing, ImageTimeout: limit, MatchTimeout: limit},
	} {
		e := engine.New(settings)
		_, err := e.Match(t.Context(), sbom)
		if err == nil || e.SBOM(t.Context(), image(), "", out) == nil || e.DatabaseAt() != none {
			t.Errorf("%+v: err = %v", settings, err)
		}
	}
	if engine.ReasonOf(os.ErrNotExist) != imagedata.ScanError {
		t.Error("an unknown failure has a reason of its own")
	}
}

func TestMatchReadsTheScore(t *testing.T) {
	for name, tc := range map[string]struct {
		source string
		cvss   string
		want   string
	}{
		"the severity's source first": {source: ghsa, cvss: `{"nvd":{"V3Score":9.8},"ghsa":{"V3Score":7.5}}`, want: "7.5"},
		"then nvd":                    {source: debian, cvss: `{"nvd":{"V3Score":6.1},"redhat":{"V3Score":8.1}}`, want: "6.1"},
		"then the highest":            {source: debian, cvss: `{"redhat":{"V3Score":5.3},"ghsa":{"V3Score":8.1}}`, want: "8.1"},
		"version 4 alone":             {source: ghsa, cvss: `{"ghsa":{"V40Score":8.7}}`, want: "8.7"},
		"version 3 over 4":            {source: ghsa, cvss: `{"ghsa":{"V3Score":7.5,"V40Score":8.7}}`, want: "7.5"},
		"no score":                    {source: debian, cvss: `{"nvd":{"V2Score":5}}`, want: "0"},
	} {
		t.Run(name, func(t *testing.T) {
			e, _, _ := trivy(t, "cat > \"$o\" <<'JSON'\n"+fmt.Sprintf(scoredReport, tc.source, tc.cvss)+"\nJSON\n")
			got, err := e.Match(t.Context(), "/data/sbom")
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Findings) != 1 || fmt.Sprint(got.Findings[0].Score) != tc.want {
				t.Errorf("findings = %+v, want score %s", got.Findings, tc.want)
			}
		})
	}
}

func TestAnUnknownFailureIsLoggedWithoutControlCharacters(t *testing.T) {
	e, _, _ := trivy(t, `printf 'FATAL\033[31m\tbad\r\nforged\n' >&2; exit 1`)
	err := e.Refresh(t.Context())
	if err == nil || err.Error() != `trivy failed: "FATAL [31m bad  forged"` {
		t.Fatalf("err = %v", err)
	}
}
