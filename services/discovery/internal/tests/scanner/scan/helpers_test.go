package scan_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/engine"
	"github.com/telark/telark/services/discovery/internal/scanner/scan"
	"github.com/telark/telark/services/discovery/internal/scanner/store"
	"github.com/telark/telark/services/discovery/internal/tests/scanner/testutil"
)

const (
	first, second = "a", "b"

	cveA, cveB = "CVE-1", "CVE-2"

	oldDatabase = 1000
	newDatabase = 2000
	block       = 10 * time.Millisecond
)

type (
	fakeEngine struct {
		sbom       func(token string) error
		match      func() (*engine.Result, error)
		refreshErr error
		onRefresh  func()
		database   int64
		pulls      []string
		matches    int
		refreshes  int
	}

	fakeTokens struct {
		token string
		asked []string
	}

	bench struct {
		t      *testing.T
		mr     *miniredis.Miniredis
		rdb    *goredis.Client
		engine *fakeEngine
		tokens *fakeTokens
		volume *store.Store
		log    *testutil.Recorder
		scans  *scan.Service
	}
)

func (f *fakeEngine) SBOM(_ context.Context, _ imagedata.RegistryImage, token, out string) error {
	f.pulls = append(f.pulls, token)
	if f.sbom != nil {
		if err := f.sbom(token); err != nil {
			return err
		}
	}
	return os.WriteFile(out, []byte("{}"), testutil.FileMode)
}

func (f *fakeEngine) Match(context.Context, string) (*engine.Result, error) {
	f.matches++
	if f.match != nil {
		return f.match()
	}
	return found(cveA), nil
}

func (f *fakeEngine) Refresh(context.Context) error {
	f.refreshes++
	if f.onRefresh != nil {
		f.onRefresh()
		return context.Canceled
	}
	return f.refreshErr
}

func (f *fakeEngine) DatabaseAt() int64 { return f.database }

func (f *fakeTokens) Ask(_ context.Context, repository string, _ time.Duration) string {
	f.asked = append(f.asked, repository)
	return f.token
}

func found(ids ...string) *engine.Result {
	result := &engine.Result{Supported: true, OS: "debian 12"}
	for _, id := range ids {
		result.Findings = append(result.Findings, imagedata.ScanFinding{
			ID: id, Package: "openssl", Version: "1", FixedVersion: "2", Severity: imagedata.SeverityHigh,
		})
	}
	return result
}

// failure is one only the engine makes: a fake Trivy prints what the pinned one does.
func failure(t *testing.T, stderr string) error {
	t.Helper()
	e := engine.New(engine.Settings{
		Binary: testutil.Script(t, "echo '"+stderr+"' >&2; exit 1"), CacheDir: t.TempDir(), TempDir: t.TempDir(),
		ImageTimeout: time.Minute,
	})
	return e.SBOM(t.Context(), imagedata.RegistryImage{Repository: testutil.Repository, Digest: testutil.Digest(first)}, "", "out")
}

func newBench(t *testing.T) *bench {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	volume, _ := testutil.Store(t)
	b := &bench{
		t: t, mr: mr, rdb: rdb, engine: &fakeEngine{database: oldDatabase}, tokens: &fakeTokens{}, volume: volume, log: &testutil.Recorder{},
	}
	b.restart()
	return b
}

func (b *bench) restart() {
	b.scans = scan.New(scan.Settings{
		Redis: b.rdb, Engine: b.engine, Store: b.volume, Tokens: b.tokens, Logger: b.log, Block: block, EngineName: "trivy test",
	})
}

func (b *bench) hold(repository, digest string) imagedata.RegistryImage {
	b.t.Helper()
	b.mr.HSet(imagedata.RepositoryKey(repository), digest, "{}")
	return imagedata.RegistryImage{Repository: repository, Digest: digest}
}

func (b *bench) queue(image imagedata.RegistryImage) {
	b.t.Helper()
	if held, err := b.scans.Queue(b.t.Context(), image); err != nil || !held {
		b.t.Fatalf("held = %t, err = %v", held, err)
	}
}

func (b *bench) step() {
	b.t.Helper()
	if err := b.scans.Step(b.t.Context()); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) summary(digest string) *imagedata.ScanSummary {
	b.t.Helper()
	raw := b.mr.HGet(imagedata.ScanSummaryKey, digest)
	if raw == "" {
		return nil
	}
	var summary imagedata.ScanSummary
	if err := json.Unmarshal([]byte(raw), &summary); err != nil {
		b.t.Fatal(err)
	}
	return &summary
}

func (b *bench) waiting() int {
	entries, _ := b.mr.Stream(imagedata.ScanStream)
	return len(entries)
}

func addArgs(values map[string]any) *goredis.XAddArgs {
	return &goredis.XAddArgs{Stream: imagedata.ScanStream, Values: values}
}
