package scan_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/engine"
	"github.com/telark/telark/services/discovery/internal/scanner/scan"
	"github.com/telark/telark/services/discovery/internal/tests/scanner/testutil"
)

const (
	none = iota
	one
	two

	shortHours  = 6
	dayHours    = 24
	summaryText = "summary = %+v"
)

func TestAJobIsPulledOnceAndMatched(t *testing.T) {
	b := newBench(t)
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.queue(image)
	b.step()
	got := b.summary(image.Digest)
	if got == nil || got.State != imagedata.ScanScanned || got.Findings.Total != one || got.Findings.Fixable.High != one ||
		got.DBUpdatedAt != oldDatabase || got.Repository != image.Repository {
		t.Fatalf(summaryText, got)
	}
	if b.waiting() != none {
		t.Fatal("a finished job stays in the stream")
	}
	b.queue(image)
	b.step()
	if len(b.engine.pulls) != one || b.engine.matches != two {
		t.Fatalf("pulls = %d, matches = %d, want one pull and a match for each job", len(b.engine.pulls), b.engine.matches)
	}
}

func TestAJobOutsideTheInventoryIsDropped(t *testing.T) {
	b := newBench(t)
	if held, err := b.scans.Queue(t.Context(), imagedata.RegistryImage{Repository: "x", Digest: "latest"}); held || err != nil {
		t.Fatalf("held = %t, err = %v", held, err)
	}
	b.rdb.XAdd(t.Context(), addArgs(map[string]any{"repository": "evil.test/a\nb", "digest": testutil.Digest(first)}))
	b.rdb.XAdd(t.Context(), addArgs(map[string]any{"other": "x"}))
	b.step()
	b.step()
	if len(b.engine.pulls) != none || b.waiting() != none {
		t.Fatalf("pulls = %d, waiting = %d", len(b.engine.pulls), b.waiting())
	}
	if !strings.Contains(b.log.Text(), `"evil.test/a\nb"`) {
		t.Fatalf("log = %s", b.log.Text())
	}
}

func TestAPrivateImageIsPulledWithAToken(t *testing.T) {
	b := newBench(t)
	refused := failure(t, "* remote error: GET https://r/v2/: UNAUTHORIZED: authentication required")
	b.engine.sbom = func(token string) error {
		if token == "" {
			return refused
		}
		return nil
	}
	image := b.hold(testutil.Private, testutil.Digest(first))
	b.queue(image)
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanFailed || got.Reason != imagedata.RegistryAuth || got.Findings != nil {
		t.Fatalf("without a token: %+v", got)
	}
	b.tokens.token = "t0ken"
	b.queue(image)
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanScanned {
		t.Fatalf("with a token: %+v", got)
	}
	if len(b.tokens.asked) != two || b.engine.pulls[len(b.engine.pulls)-one] != "t0ken" {
		t.Fatalf("asked = %v, pulls = %v", b.tokens.asked, b.engine.pulls)
	}
}

func TestAnUnsupportedImageHasNoTotals(t *testing.T) {
	b := newBench(t)
	b.engine.match = func() (*engine.Result, error) { return &engine.Result{}, nil }
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.queue(image)
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanUnsupported || got.Findings != nil {
		t.Fatalf(summaryText, got)
	}
	if raw := b.mr.HGet(imagedata.ScanSummaryKey, image.Digest); strings.Contains(raw, "total") || strings.Contains(raw, "findings") {
		t.Fatalf("the stored summary shows totals: %s", raw)
	}
}

func TestAFailedMatchKeepsTheLastResult(t *testing.T) {
	b := newBench(t)
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.engine.match = func() (*engine.Result, error) { return nil, errors.New("boom") }
	b.queue(image)
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanFailed || got.Reason != imagedata.ScanError {
		t.Fatalf(summaryText, got)
	}
	b.engine.match = nil
	b.queue(image)
	b.step()
	b.engine.match = func() (*engine.Result, error) { return nil, errors.New("boom") }
	b.queue(image)
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanScanned || got.Findings.Total != one {
		t.Fatalf(summaryText, got)
	}
}

func TestAScanThatStopsTheContainerIsTooLarge(t *testing.T) {
	b := newBench(t)
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.queue(image)
	for range two {
		ctx, cancel := context.WithCancel(t.Context())
		// The process ends inside the pull: nothing after it runs, so the attempt stays on the volume.
		b.engine.sbom = func(string) error { cancel(); return ctx.Err() }
		if _, err := b.volume.Begin(image.Digest); err != nil {
			t.Fatal(err)
		}
	}
	b.engine.sbom = nil
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanFailed || got.Reason != imagedata.RegistryTooLarge || len(b.engine.pulls) != none {
		t.Fatalf("summary = %+v after %d pulls", got, len(b.engine.pulls))
	}
	if n, _ := b.volume.Begin(image.Digest); n != none {
		t.Fatal("the attempts were not cleared")
	}
}

func TestAShutdownKeepsTheJob(t *testing.T) {
	b := newBench(t)
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.queue(image)
	b.step()
	image = b.hold(testutil.Repository, testutil.Digest(second))
	b.queue(image)
	ctx, cancel := context.WithCancel(t.Context())
	b.engine.sbom = func(string) error { cancel(); return ctx.Err() }
	b.scans.Run(ctx)
	if b.summary(image.Digest) != nil || b.waiting() != one {
		t.Fatal("a shutdown ended the job")
	}
	b.engine.sbom = nil
	b.restart()
	b.step()
	if got := b.summary(image.Digest); got == nil || got.State != imagedata.ScanScanned || b.waiting() != none {
		t.Fatalf("the next process left the job: %+v", got)
	}
}

func TestARefreshMatchesAgainWithoutAPull(t *testing.T) {
	b := newBench(t)
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.queue(image)
	b.step()
	first := b.summary(image.Digest)
	b.engine.database = newDatabase
	b.engine.match = func() (*engine.Result, error) { return found(cveA, cveB), nil }
	time.Sleep(time.Second)
	b.restart()
	b.step()
	got := b.summary(image.Digest)
	if len(b.engine.pulls) != one || got.DBUpdatedAt != newDatabase || got.Findings.Total != two {
		t.Fatalf("pulls = %d, summary = %+v", len(b.engine.pulls), got)
	}
	if got.Findings.New.High != one || got.Findings.NewAt <= first.ScannedAt || got.FirstScannedAt != first.FirstScannedAt {
		t.Fatalf("the disclosed finding is not marked: %+v", got.Findings)
	}
	matches := b.engine.matches
	b.restart()
	b.step()
	if b.engine.matches != matches || b.mr.HGet(imagedata.ScanMetaKey, "versions") != "1" || b.mr.HGet(imagedata.ScanMetaKey, "dbState") != "ok" {
		t.Fatalf("an unchanged database was matched again, or the meta is wrong: %d matches", b.engine.matches)
	}
}

func TestARefreshIsDueOnlyAfterTheInterval(t *testing.T) {
	b := newBench(t)
	b.step()
	b.step()
	if b.engine.refreshes != one {
		t.Fatalf("refreshes = %d", b.engine.refreshes)
	}
}

func TestAFailedRefreshIsReported(t *testing.T) {
	b := newBench(t)
	b.engine.refreshErr, b.engine.database = failure(t, "dial tcp: i/o timeout"), none
	b.step()
	if got := b.mr.HGet(imagedata.ScanMetaKey, "dbState"); got != imagedata.RegistryUnreachable {
		t.Fatalf("state = %q", got)
	}
}

func TestCatchUpSettlesTheVolumeWithTheInventory(t *testing.T) {
	b := newBench(t)
	kept, gone := b.hold(testutil.Repository, testutil.Digest(first)), b.hold(testutil.Repository, testutil.Digest(second))
	for _, image := range []imagedata.RegistryImage{kept, gone} {
		b.queue(image)
		b.step()
	}
	b.mr.HDel(imagedata.RepositoryKey(gone.Repository), gone.Digest)
	b.restart()
	b.step()
	if !b.volume.HasSBOM(gone.Digest) {
		t.Fatal("a version went before discovery finished a pass")
	}
	b.mr.HSet(imagedata.MetaKey, imagedata.MetaComplete, "1")
	b.mr.Del(imagedata.ScanSummaryKey)
	b.restart()
	b.step()
	if b.volume.HasSBOM(gone.Digest) || b.summary(gone.Digest) != nil || b.summary(kept.Digest) == nil {
		t.Fatal("want the version that left gone, and the other's lost summary back")
	}
	lost, large := b.hold(testutil.Repository, testutil.Digest("c")), b.hold(testutil.Repository, testutil.Digest("d"))
	b.mr.HSet(imagedata.ScanSummaryKey, lost.Digest, `{"repository":"`+lost.Repository+`","state":"scanned"}`)
	b.mr.HSet(imagedata.ScanSummaryKey, large.Digest, `{"repository":"`+large.Repository+`","state":"failed","reason":"too_large"}`)
	b.mr.HSet(imagedata.ScanSummaryKey, testutil.Digest("e"), `{`)
	b.restart()
	b.step()
	if !b.volume.HasSBOM(lost.Digest) || b.volume.HasSBOM(large.Digest) || b.summary(testutil.Digest("e")) != nil {
		t.Fatal("want the lost SBOM pulled again, the too large one left alone and the broken summary gone")
	}
}

func TestAShutdownEndsARefresh(t *testing.T) {
	b := newBench(t)
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.queue(image)
	b.step()
	ctx, cancel := context.WithCancel(t.Context())
	b.engine.database = newDatabase
	b.engine.match = func() (*engine.Result, error) { cancel(); return nil, ctx.Err() }
	b.restart()
	b.scans.Run(ctx)
	if got := b.summary(image.Digest); got.State != imagedata.ScanScanned || got.DBUpdatedAt != oldDatabase {
		t.Fatalf(summaryText, got)
	}
	ctx, cancel = context.WithCancel(t.Context())
	b.engine.onRefresh = cancel
	b.restart()
	if err := b.scans.Step(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestSettingsPauseTheScanner(t *testing.T) {
	b := newBench(t)
	b.queue(b.hold(testutil.Repository, testutil.Digest(first)))
	for raw, hours := range map[string]int{
		`{"enabled":false,"rescanIntervalHours":6}`: shortHours, `{"enabled":false,"rescanIntervalHours":1000}`: dayHours,
	} {
		_ = b.mr.Set(imagedata.ScanSettingsKey, raw)
		if conf, err := b.scans.Config(t.Context()); err != nil || conf.Enabled || conf.RescanIntervalHours != hours {
			t.Fatalf("%s: %+v, %v", raw, conf, err)
		}
	}
	b.step()
	if b.engine.refreshes != none || b.waiting() != one {
		t.Fatal("a paused scanner worked")
	}
	_ = b.mr.Set(imagedata.ScanSettingsKey, "nonsense")
	if conf, err := b.scans.Config(t.Context()); err != nil || !conf.Enabled {
		t.Fatalf("%+v, %v", conf, err)
	}
}

func TestBrokenFilesAreReplaced(t *testing.T) {
	b := newBench(t)
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.queue(image)
	b.step()
	root := filepath.Dir(b.volume.CacheDir())
	name := strings.TrimPrefix(image.Digest, imagedata.DigestPrefix) + ".json.gz"
	for _, dir := range []string{"sbom", "report"} {
		if err := os.WriteFile(filepath.Join(root, dir, name), []byte("broken"), testutil.FileMode); err != nil {
			t.Fatal(err)
		}
	}
	b.restart()
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanFailed || b.volume.HasSBOM(image.Digest) {
		t.Fatalf(summaryText, got)
	}
	b.restart()
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanScanned || len(b.engine.pulls) != two {
		t.Fatalf("summary = %+v after %d pulls", got, len(b.engine.pulls))
	}
}

func TestValkeyFailuresKeepTheWorkerAlive(t *testing.T) {
	b := newBench(t)
	b.step()
	b.mr.SetError("LOADING")
	if b.scans.Step(t.Context()) == nil {
		t.Fatal("a failing Valkey went unnoticed")
	}
	if _, err := b.scans.Queue(t.Context(), imagedata.RegistryImage{Digest: testutil.Digest(first)}); err == nil {
		t.Fatal("a job was queued nowhere")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	b.scans.Run(ctx)
	if !strings.Contains(b.log.Text(), "[scan] valkey: ") {
		t.Fatalf("log = %s", b.log.Text())
	}
}

func TestCompare(t *testing.T) {
	version := func(digest string, ids ...string) *imagedata.ScanReport {
		return &imagedata.ScanReport{Digest: digest, Findings: found(ids...).Findings}
	}
	got := scan.Compare(version(first, cveA, cveB), version(second, cveB, "CVE-3", "CVE-4"))
	if got.A != first || got.B != second || got.Introduced.Total != two || got.Resolved.Total != one || got.Unchanged.Total != one ||
		got.Introduced.Fixable.High != two || got.Resolved.Items[none].ID != cveA || got.Unchanged.Items[none].ID != cveB {
		t.Fatalf("diff = %+v", got)
	}
}
