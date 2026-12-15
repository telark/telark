package images_test

import (
	"fmt"
	"strings"
	"testing"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	corev1 "k8s.io/api/core/v1"
)

const (
	privateImage = "Registry.example.com:5000/team/api:1"
	privateRepo  = "Registry.example.com:5000/team/api"
	privateHost  = "registry.example.com:5000"
	rescanHours  = 24
	sha512Length = 128
)

func scanningOn(skip ...string) *telarkconfig.ScanningConfig {
	return &telarkconfig.ScanningConfig{Enabled: true, RescanIntervalHours: rescanHours, SkipRegistries: skip}
}

// jobs lists the stream as `<repository>@<digest>`, the oldest first.
func (e *env) jobs(t *testing.T) []string {
	t.Helper()
	entries, err := e.rdb.XRange(t.Context(), imagedata.ScanStream, "-", "+").Result()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(entries))
	for i := range entries {
		out[i] = fmt.Sprintf("%v@%v", entries[i].Values[imagedata.ScanFieldRepository], entries[i].Values[imagedata.ScanFieldDigest])
	}
	return out
}

func job(repository string, n int) string { return repository + "@" + digest(n) }

func scanPods() []*corev1.Pod {
	return []*corev1.Pod{
		webPod(one, nginx127, one), webPod(two, nginx127, one),
		deployed(nsPay, api, one, app(privateImage, two)),
	}
}

func TestPassQueuesEachRunningVersionOnce(t *testing.T) {
	e := newEnv(t)
	e.pass(t, scanPods()...)
	same(t, "jobs without a scanner", e.jobs(t), []string{})
	if e.mr.Exists(imagedata.ScanSettingsKey) {
		t.Error("the scan settings were written without a scanner")
	}

	e.scanning = scanningOn()
	want := []string{job(nginx, one), job(privateRepo, two)}
	for range two {
		e.pass(t, scanPods()...)
		same(t, "jobs once scanning is on", e.jobs(t), want)
	}

	e.mr.Del(imagedata.ScanStream)
	e.mr.HSet(imagedata.ScanSummaryKey, digest(one), "{}")
	e.pass(t, scanPods()...)
	same(t, "jobs after a scan", e.jobs(t), want[one:])
}

func TestPassQueuesOneJobForADigestInTwoRepositories(t *testing.T) {
	e := newEnv(t)
	e.scanning = scanningOn()
	e.pass(t, webPod(one, nginx127, one), webPod(two, nginx127, one), deployed(nsPay, api, one, app(privateImage, one)))
	same(t, "jobs", e.jobs(t), []string{job(nginx, one)})

	skipped := newEnv(t)
	skipped.scanning = scanningOn("docker.io")
	skipped.pass(t, webPod(one, nginx127, one), webPod(two, nginx127, one), deployed(nsPay, api, one, app(privateImage, one)))
	same(t, "jobs with the first repository skipped", skipped.jobs(t), []string{job(privateRepo, one)})
}

func TestPassQueuesOnlyWhatTheScannerTakes(t *testing.T) {
	sha512 := ctr{name: appName, image: nginx127, id: "docker.io/library/nginx@sha512:" + strings.Repeat("a", sha512Length)}
	local := ctr{name: appName, image: nginx127, id: digest(three)}
	e := newEnv(t)
	e.pass(t, webPod(one, nginx125, two))
	e.scanning = scanningOn()
	e.pass(t, webPod(one, nginx127, one), deployed(nsPay, api, one, sha512), deployed(nsPay, web, one, local))
	stored := e.hash(t, imagedata.RepositoryKey(nginx))
	if len(stored) != four {
		t.Fatalf("the inventory holds %d versions, want the running, the stopped, the sha512 and the local one", len(stored))
	}
	same(t, "jobs", e.jobs(t), []string{job(nginx, one)})
}

func TestPassAppliesTheScanSettings(t *testing.T) {
	cases := map[string]struct {
		conf *telarkconfig.ScanningConfig
		want []string
	}{
		"paused":                    {&telarkconfig.ScanningConfig{RescanIntervalHours: rescanHours}, []string{}},
		"Docker Hub skipped":        {scanningOn("docker.io"), []string{job(privateRepo, two)}},
		"a host with its port":      {scanningOn(privateHost), []string{job(nginx, one)}},
		"a host without its port":   {scanningOn("registry.example.com"), []string{job(nginx, one), job(privateRepo, two)}},
		"part of a host is no host": {scanningOn("docker"), []string{job(nginx, one), job(privateRepo, two)}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.scanning = tc.conf
			e.pass(t, scanPods()...)
			same(t, "jobs", e.jobs(t), tc.want)
		})
	}
}

func TestPassWritesTheScanSettingsWhenTheyDiffer(t *testing.T) {
	e := newEnv(t)
	sets := none
	e.rdb.AddHook(&hook{fail: func(cmd goredis.Cmder) bool {
		if on("set", imagedata.ScanSettingsKey)(cmd) {
			sets++
		}
		return false
	}})
	step := func(what string, wantSets int) {
		t.Helper()
		e.pass(t)
		raw, err := e.mr.Get(imagedata.ScanSettingsKey)
		if err != nil {
			t.Fatal(err)
		}
		same(t, what, raw, mustJSON(t, e.scanning))
		same(t, what+": writes", sets, wantSets)
	}
	e.scanning = scanningOn(privateHost)
	step("first pass", one)
	step("unchanged", one)
	e.scanning = &telarkconfig.ScanningConfig{RescanIntervalHours: rescanHours}
	step("changed", two)
	e.mr.Del(imagedata.ScanSettingsKey)
	step("lost by Valkey", three)
	e.scanning = scanningOn()
	e.listErr = errInjected
	step("changed while the pods can't be listed", four)
}

func TestPassFillsTheScanStreamToItsBound(t *testing.T) {
	e := newEnv(t)
	e.scanning = scanningOn()
	for range imagedata.MaxScanQueue - one {
		if _, err := e.mr.XAdd(imagedata.ScanStream, "*", []string{imagedata.ScanFieldDigest, "waiting"}); err != nil {
			t.Fatal(err)
		}
	}
	e.pass(t, scanPods()...)
	got := e.jobs(t)
	same(t, "queue length", len(got), imagedata.MaxScanQueue)
	same(t, "the job that fits", got[len(got)-one], job(nginx, one))
	e.pass(t, scanPods()...)
	same(t, "queue length once full", len(e.jobs(t)), imagedata.MaxScanQueue)
}

func TestPassKeepsTheInventoryWhenScansCannotBeQueued(t *testing.T) {
	const unsynced = "[images] scan settings not synced, no version queued for a scan: injected"
	cases := map[string]struct {
		confErr error
		fail    func(goredis.Cmder) bool
		warn    string
	}{
		"settings unreadable":       {errInjected, nil, unsynced},
		"stored settings unread":    {nil, on("get", imagedata.ScanSettingsKey), unsynced},
		"settings not stored":       {nil, on("set", imagedata.ScanSettingsKey), unsynced},
		"stream unreadable":         {nil, on("xrange", ""), "[images] versions not queued for a scan, next pass tries again: injected"},
		"summaries unreadable":      {nil, on("hkeys", ""), "[images] versions not queued for a scan, next pass tries again: injected"},
		"jobs refused by the store": {nil, on("xadd", ""), "[images] versions not queued for a scan, next pass tries again: images store: injected"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.scanning, e.scanningErr = scanningOn(), tc.confErr
			e.rdb.AddHook(&hook{fail: tc.fail})
			e.pass(t, scanPods()...)
			same(t, "warning", e.log.lastWarn(), tc.warn)
			same(t, "complete", e.meta(t)[imagedata.MetaComplete], yes)
			same(t, "jobs", e.jobsStored(t), none)
		})
	}
}

// jobsStored counts past the hook, which may refuse the stream's reads.
func (e *env) jobsStored(t *testing.T) int {
	t.Helper()
	if !e.mr.Exists(imagedata.ScanStream) {
		return none
	}
	entries, err := e.mr.Stream(imagedata.ScanStream)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}
