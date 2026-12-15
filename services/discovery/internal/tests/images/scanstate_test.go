package images_test

import (
	"encoding/json"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/core/images"
)

func (e *env) scan(t *testing.T, digest string, summary *imagedata.ScanSummary) {
	t.Helper()
	raw, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	e.mr.HSet(imagedata.ScanSummaryKey, digest, string(raw))
}

func scannedWith(critical, high int) *imagedata.ScanSummary {
	return &imagedata.ScanSummary{Repository: hiddenRepo, State: imagedata.ScanScanned, Findings: &imagedata.ScanTotals{
		Total: critical + high, Counts: imagedata.ScanCounts{Critical: critical, High: high},
	}}
}

// inState holds totals whatever the state, as a broken scanner could write them.
func inState(state string) *imagedata.ScanSummary {
	summary := scannedWith(one, none)
	summary.State = state
	return summary
}

func rollup(t *testing.T, c *images.Collector) *imagedata.ScanRollup {
	t.Helper()
	for _, row := range list(t, c).Data.Repositories {
		if row.Repository == nginx {
			return row.Scan
		}
	}
	t.Fatal("nginx is not listed")
	return nil
}

func TestScansAreAbsentWithoutAScanner(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, webPod(one, nginx127, one))
	e.scan(t, digest(one), scannedWith(one, none))
	same(t, "list", list(t, c).Data.Scanning, images.ScanningData{})
	same(t, "row", rollup(t, c), (*imagedata.ScanRollup)(nil))
	same(t, "version", repository(t, c).Data.Versions[none].Scan, (*imagedata.ScanSummary)(nil))
}

func TestListRollsUpTheScanStates(t *testing.T) {
	e, c := scanEnv(t, &peer{})
	same(t, "before any scan", rollup(t, c), &imagedata.ScanRollup{Pending: two})

	e.scan(t, digest(one), scannedWith(one, two))
	e.scan(t, digest(two), scannedWith(one, three))
	same(t, "the worst version", rollup(t, c), &imagedata.ScanRollup{Scanned: two, Worst: scannedWith(one, three).Findings})

	e.scan(t, digest(one), inState(imagedata.ScanFailed))
	e.scan(t, digest(two), inState(imagedata.ScanUnsupported))
	same(t, "no totals", rollup(t, c), &imagedata.ScanRollup{Failed: one, Unsupported: one})

	e.mr.Del(imagedata.ScanSummaryKey)
	e.scanning = scanningOn("docker.io")
	c = e.pass(t, webPod(one, nginx127, one), deployed(nsPay, api, one, app(nginx127, two)))
	same(t, "a skipped registry", rollup(t, c), &imagedata.ScanRollup{Skipped: two})
}

func TestAVersionThatNoLongerRunsWaitsForNoScan(t *testing.T) {
	e, _ := scanEnv(t, &peer{})
	c := e.pass(t, webPod(one, nginx127, one))
	same(t, "row", rollup(t, c), &imagedata.ScanRollup{Pending: one})
}

func TestUnreadableSummariesReadAsPending(t *testing.T) {
	e, c := scanEnv(t, &peer{})
	noTotals := scannedWith(none, none)
	noTotals.Findings = nil
	for name, store := range map[string]func(){
		"broken JSON":            func() { e.mr.HSet(imagedata.ScanSummaryKey, digest(one), brokenJSON) },
		"scanned without totals": func() { e.scan(t, digest(one), noTotals) },
		"an unknown state":       func() { e.scan(t, digest(one), inState(garbled)) },
	} {
		store()
		same(t, name, rollup(t, c), &imagedata.ScanRollup{Pending: two})
	}
}

func TestEveryPageShowsTheScanUnderItsOwnRepository(t *testing.T) {
	e, _ := scanEnv(t, &peer{})
	e.apps = append(e.apps, application(shopApp, shopName, workload(nsShop, deploymentKind, web)))
	c := e.pass(t, webPod(one, nginx127, one), deployed(nsPay, api, one, app(nginx127, two)))
	e.scan(t, digest(one), scannedWith(one, none))
	e.mr.HSet(imagedata.ScanMetaKey, "engine", "trivy", "dbUpdatedAt", "7")
	want := scannedWith(one, none)
	want.Repository = nginx
	scanning := images.ScanningData{Available: true, Enabled: true, Database: &imagedata.ScanMeta{Engine: "trivy", DBUpdatedAt: seven}}

	app := appImages(t, c)
	same(t, "application", []any{app.Containers[none].Scan, app.Scanning}, []any{want, scanning})
	for _, v := range repository(t, c).Data.Versions {
		wanted := want
		if v.Digest != digest(one) {
			wanted = nil
		}
		same(t, v.Digest, v.Scan, wanted)
	}
	compared, err := c.CompareScans(t.Context(), nginx, digest(one), digest(two))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "compare", *compared, images.CompareScans{Scanning: scanning, Scans: images.ScanSides{A: want}})
	hidden, err := c.CompareScans(t.Context(), redisRepo, digest(one), digest(three))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "compare of a hidden repository", hidden.Scans, images.ScanSides{})
}

func TestScanSettingsShowOnThePages(t *testing.T) {
	e, _ := scanEnv(t, &peer{})
	e.scanning.Enabled = false
	c := e.pass(t, webPod(one, nginx127, one))
	same(t, "paused", list(t, c).Data.Scanning, images.ScanningData{Available: true})
	if err := e.mr.Set(imagedata.ScanSettingsKey, brokenJSON); err != nil {
		t.Fatal(err)
	}
	same(t, "an unreadable copy", list(t, c).Data.Scanning, images.ScanningData{Available: true, Enabled: true})
}

func TestScansFailClosed(t *testing.T) {
	for name, breaks := range map[string]func(*env){
		"versions unreadable":  func(e *env) { e.rdb.AddHook(&hook{fail: on("hkeys", imagedata.RepositoryKey(nginx))}) },
		"summaries unreadable": func(e *env) { e.rdb.AddHook(&hook{fail: on("hmget", imagedata.ScanSummaryKey)}) },
		"records unreadable":   func(e *env) { e.rdb.AddHook(&hook{fail: on("hget", imagedata.RepositoryKey(nginx))}) },
		"database unreadable":  func(e *env) { e.mr.HSet(imagedata.ScanMetaKey, "dbUpdatedAt", "x") },
	} {
		t.Run(name, func(t *testing.T) {
			e, c := scanEnv(t, &peer{})
			breaks(e)
			if data, err := c.List(t.Context()); err == nil {
				t.Errorf("list = %+v without an error", data)
			}
		})
	}
	e, c := scanEnv(t, &peer{})
	e.rdb.AddHook(&hook{fail: on("hmget", imagedata.ScanSummaryKey)})
	if _, err := c.CompareScans(t.Context(), nginx, digest(one), digest(two)); err == nil {
		t.Error("compare answered without the summaries")
	}
	e.excludedErr = errInjected
	if _, err := c.CompareScans(t.Context(), nginx, digest(one), digest(two)); err == nil {
		t.Error("compare answered without the excluded namespaces")
	}
}
