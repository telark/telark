package images_test

import (
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
)

const (
	nginx126  = "nginx:1.26"
	nginx124  = "nginx:1.24"
	mirror    = "mirror"
	latestTag = "nginx:latest"
	stableTag = "nginx:stable"
	nginxPage = "https://hub.docker.com/_/nginx"
	rowFormat = "row = %+v"
)

// The list row lines up the running versions from the newest, names the newest tag, dates the oldest by its build
// once the registry reader has read it, and carries the repository's live usage and pull secrets.
func TestListRowCarriesTheRunningVersionsUsageAndPullSecrets(t *testing.T) {
	e := newEnv(t)
	newest := sized(pulling(webPod(one, nginx127, one), regcred), quantities("", "100Mi"), quantities("", "200Mi"))
	oldest := pulling(deployed(nsPay, api, one, app(nginx124, three)), mirror, regcred)
	e.pass(t, newest, deployed(nsPay, "batch", one, app(nginx126, two)), oldest)
	e.readings = []metricsv1beta1.PodMetrics{reading(newest, appName, "", "50Mi")}
	c := e.pass(t, newest, oldest)

	row := list(t, c).Data.Repositories[none]
	firstSeen := e.version(t, nginx, digest(three)).FirstSeen
	if row.Running != two || row.NewestTag != tag127 || row.OldestSince != firstSeen || firstSeen == none ||
		row.RegistryURL != nginxPage {
		t.Fatalf(rowFormat, row)
	}
	same(t, "lineup", row.Lineup, []bool{true, false, true})
	same(t, "pull secrets", row.PullSecrets, []string{mirror, regcred})
	same(t, "usage", row.Usage, &imagedata.VersionUsage{
		Containers: one, Used: imagedata.Resources{MemoryBytes: 50 * mib},
		Requests: imagedata.Resources{MemoryBytes: 100 * mib}, Limits: imagedata.Resources{MemoryBytes: 200 * mib},
	})

	// Once the reader has read the oldest version, the next pass dates it by its build.
	store(t, c, report(imagedata.AccessUnset, imagedata.RegistryResult{
		RegistryImage: image(nginx, three), Meta: imagedata.RegistryMeta{State: imagedata.RegistryOK, Created: hourSec},
	}))
	e.pass(t, newest, oldest)
	if got := e.summary(t, nginx).OldestSince; got != hourSec {
		t.Fatalf("oldestSince = %d, want the build %d", got, hourSec)
	}

	// The registry can't be read: the pass still writes the row, dated by first seen.
	e.rdb.AddHook(&hook{fail: on("hmget", imagedata.RegistryKey)})
	e.pass(t, newest, oldest)
	if got := e.summary(t, nginx); got.OldestSince != firstSeen || got.Running != two {
		t.Fatalf(rowFormat, got)
	}
}

// A repository no pod runs any more keeps its pull secrets and shows no running version.
func TestListRowOfARepositoryNoPodRuns(t *testing.T) {
	e := newEnv(t)
	e.pass(t, pulling(webPod(one, nginx127, one), regcred))
	e.pass(t)
	row := e.summary(t, nginx)
	if row.Running != none || row.Lineup != nil || row.NewestTag != "" || row.OldestSince != none || row.Usage != nil {
		t.Fatalf(rowFormat, row)
	}
	same(t, "pull secrets", row.PullSecrets, []string{regcred})
}

// Tags that don't order the versions leave no lineup, and the oldest running version is the one first seen earliest.
func TestListRowWithoutAVersionOrder(t *testing.T) {
	e := newEnv(t)
	e.pass(t, webPod(one, latestTag, one), deployed(nsPay, api, one, app(stableTag, two)))
	stable := e.version(t, nginx, digest(two))
	stable.FirstSeen = hourSec
	e.rdb.HSet(t.Context(), imagedata.RepositoryKey(nginx), digest(two), mustJSON(t, stable))
	e.pass(t, webPod(one, latestTag, one), deployed(nsPay, api, one, app(stableTag, two)))
	row := e.summary(t, nginx)
	if row.Running != two || row.Lineup != nil || row.NewestTag != "" || row.OldestSince != hourSec {
		t.Fatalf(rowFormat, row)
	}
}
