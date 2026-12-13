package images_test

import (
	"fmt"
	"strings"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	corev1 "k8s.io/api/core/v1"
)

const (
	busyboxRepo   = "docker.io/library/busybox"
	storedRepo    = "docker.io/library/stored"
	bigRepo       = "docker.io/team/big"
	bigImage      = "team/big:1"
	lastSmallRepo = "docker.io/team/app0999"
	tagsDigest    = 50
	soloDigest    = 60
	extraDigest   = 100
	storedDigest  = 900
	podsPerStep   = 10
	longName      = 251
	labelMax      = 63
	longImagePath = 440
	budgetPods    = 420
	budgetSlack   = 64 << 10
	lastBudgetKey = "images:wc:shop/deployment/w0419"
)

func wantTruncated(t *testing.T, e *env, want string) {
	t.Helper()
	same(t, "meta truncated", e.meta(t)[metaTruncated], want)
}

func barePods(count int, image func(i int) string, d func(i int) int) []*corev1.Pod {
	pods := make([]*corev1.Pod, count, count+two)
	for i := range pods {
		pods[i] = pod(nsShop, fmt.Sprintf("p%04d", i), nil, app(image(i), d(i)))
	}
	return pods
}

func fixed[T any](v T) func(int) T {
	return func(int) T { return v }
}

func next(i int) int {
	return i + one
}

// These caps shorten a list inside a record; the record itself is whole, so the pass is not truncated.
func TestPerRecordCaps(t *testing.T) {
	e := newEnv(t)
	var pods []*corev1.Pod
	for i := range imagedata.MaxDigestsPerContainer + one {
		// Digest i+1 runs on one pod fewer than the digest before it, so the last digest holds the fewest.
		for n := range imagedata.MaxDigestsPerContainer + one - i {
			pods = append(pods, webPod(i*podsPerStep+n, nginx127, next(i)))
		}
	}
	for i := range imagedata.MaxTagsPerVersion + one {
		pods = append(pods, pod("tags", fmt.Sprintf("p%02d", i), nil, app(fmt.Sprintf("redis:7.%d", i), tagsDigest)))
	}
	for i := range imagedata.MaxNamespacesPerRepository + one {
		pods = append(pods, pod(fmt.Sprintf("ns%02d", i), "solo", nil, app("busybox:1.36", soloDigest)))
	}
	e.pass(t, pods...)

	got := e.web(t)
	same(t, "container digests", []any{len(got.Digests), got.Digests[none]},
		[]any{imagedata.MaxDigestsPerContainer, imagedata.DigestPods{Digest: digest(one), Pods: five}})
	tags := e.version(t, redisRepo, digest(tagsDigest)).Tags
	same(t, "version tags, by name on a tie", []any{len(tags), tags[none]}, []any{imagedata.MaxTagsPerVersion, "7.0"})
	busybox := e.version(t, busyboxRepo, digest(soloDigest))
	same(t, "version workloads and their real total", []any{len(busybox.Workloads), busybox.WorkloadsTotal, busybox.Workloads[none].Namespace},
		[]any{imagedata.MaxWorkloadRefsPerVersion, imagedata.MaxNamespacesPerRepository + one, "ns00"})
	sum := e.summary(t, busyboxRepo)
	same(t, "row namespaces", []any{len(sum.Namespaces), sum.Workloads},
		[]any{imagedata.MaxNamespacesPerRepository, imagedata.MaxNamespacesPerRepository + one})
	wantTruncated(t, e, no)
}

func TestVersionCapKeepsRunningVersionsFirst(t *testing.T) {
	e := newEnv(t)
	stored := imagedata.Version{Digest: digest(storedDigest), LastSeen: farFuture}
	e.mr.HSet(imagedata.RepositoryKey(nginx), stored.Digest, mustJSON(t, stored))
	pods := barePods(imagedata.MaxVersionsPerRepository, fixed(nginx127), next)
	e.pass(t, pods...)
	versions := e.hash(t, imagedata.RepositoryKey(nginx))
	same(t, "versions, the one no pod runs dropped", []any{len(versions), versions[stored.Digest]},
		[]any{imagedata.MaxVersionsPerRepository, ""})
	wantTruncated(t, e, no)

	e.pass(t, append(pods, pod(nsShop, "extra-1", nil, app(nginx127, extraDigest)), pod(nsShop, "extra-2", nil, app(nginx127, extraDigest)))...)
	versions = e.hash(t, imagedata.RepositoryKey(nginx))
	same(t, "versions, the two-pod one in and the last one-pod one out",
		[]any{len(versions), versions[digest(extraDigest)] != "", versions[digest(imagedata.MaxVersionsPerRepository)]},
		[]any{imagedata.MaxVersionsPerRepository, true, ""})
	wantTruncated(t, e, yes)
	same(t, "row versions", e.summary(t, nginx).Versions, imagedata.MaxVersionsPerRepository)
}

func TestContainersPerWorkloadCap(t *testing.T) {
	e := newEnv(t)
	e.pass(t, deployed(nsShop, web, one, named(imagedata.MaxContainersPerWorkload+one)...))
	fields := e.hash(t, webKey)
	same(t, "containers, the last by name dropped", []any{len(fields), fields["c/c32"]}, []any{imagedata.MaxContainersPerWorkload, ""})
	wantTruncated(t, e, yes)
}

func TestRepositoryCap(t *testing.T) {
	e := newEnv(t)
	e.mr.HSet(imagedata.SummaryKey, storedRepo, mustJSON(t, imagedata.RepositorySummary{Repository: storedRepo}))
	e.mr.HSet(imagedata.RepositoryKey(storedRepo), digest(one), mustJSON(t, imagedata.Version{Digest: digest(one), LastSeen: farFuture}))
	pods := barePods(imagedata.MaxRepositories, func(i int) string { return fmt.Sprintf("team/app%04d:1", i) }, fixed(one))
	e.pass(t, pods...)
	sum := e.hash(t, imagedata.SummaryKey)
	same(t, "repositories, the one no pod runs dropped", []any{len(sum), sum[storedRepo], e.mr.Exists(imagedata.RepositoryKey(storedRepo))},
		[]any{imagedata.MaxRepositories, "", false})
	wantTruncated(t, e, no)

	e.pass(t, append(pods, pod(nsShop, "big-1", nil, app(bigImage, one)), pod(nsShop, "big-2", nil, app(bigImage, one)))...)
	sum = e.hash(t, imagedata.SummaryKey)
	same(t, "repositories, the two-pod one in and the last by name out",
		[]any{len(sum), sum[bigRepo] != "", sum[lastSmallRepo], e.mr.Exists(imagedata.RepositoryKey(lastSmallRepo))},
		[]any{imagedata.MaxRepositories, true, "", false})
	wantTruncated(t, e, yes)
}

func TestOversizedRecordIsNeverStored(t *testing.T) {
	e := newEnv(t)
	pods := make([]*corev1.Pod, imagedata.MaxWorkloadRefsPerVersion, imagedata.MaxWorkloadRefsPerVersion+one)
	for i := range pods {
		pods[i] = pod(strings.Repeat("s", labelMax), fmt.Sprintf("%s%02d", strings.Repeat("n", longName), i), nil,
			ctr{name: strings.Repeat("c", labelMax), image: nginx127, id: registryID(nginx127, one)})
	}
	e.pass(t, append(pods, deployed(nsShop, web, one, app(redis74, two)))...)
	same(t, "a version over 8 KiB", []any{e.mr.Exists(imagedata.RepositoryKey(nginx)), e.hash(t, imagedata.SummaryKey)[nginx]}, []any{false, ""})
	same(t, "the other repository's pods", e.summary(t, redisRepo).Pods, one)
	wantTruncated(t, e, yes)
}

// One workload more than 20,000 containers need at 32 containers each.
func TestWorkloadContainerCap(t *testing.T) {
	e := newEnv(t)
	containers := named(imagedata.MaxContainersPerWorkload)
	pods := make([]*corev1.Pod, imagedata.MaxWorkloadContainers/imagedata.MaxContainersPerWorkload+one)
	for i := range pods {
		pods[i] = deployed(nsShop, fmt.Sprintf("w%04d", i), one, containers...)
	}
	e.pass(t, pods...)
	stored := none
	for _, key := range workloadKeys(e) {
		stored += len(e.hash(t, key))
	}
	same(t, "containers stored", stored, imagedata.MaxWorkloadContainers)
	same(t, "the last workload by name exists", e.mr.Exists(imagedata.WorkloadKey(nsShop, kindDeployment, "w0625")), false)
	wantTruncated(t, e, yes)
}

// About 42 KiB per workload hash: 420 of them pass the 16 MiB a pass may hold.
func TestPassByteBudget(t *testing.T) {
	e := newEnv(t)
	repository := "registry.example/" + strings.Repeat("a", longImagePath)
	containers := named(imagedata.MaxContainersPerWorkload)
	for i := range containers {
		containers[i].image, containers[i].id = repository+":"+tag127, digest(one)
	}
	e.mr.HSet(lastBudgetKey, appField, "{}")
	pods := make([]*corev1.Pod, budgetPods)
	for i := range pods {
		pods[i] = deployed(nsShop, fmt.Sprintf("w%04d", i), one, containers...)
	}
	e.pass(t, pods...)
	keys := workloadKeys(e)
	bytes := none
	for _, key := range append(keys, imagedata.RepositoryKey(repository)) {
		for _, value := range e.hash(t, key) {
			bytes += len(value)
		}
	}
	same(t, "some workloads kept and some dropped", len(keys) > none && len(keys) < budgetPods, true)
	same(t, "the budget filled and not passed", bytes <= imagedata.MaxPassBytes && bytes > imagedata.MaxPassBytes-budgetSlack, true)
	same(t, "the first workload by name and the stored hash of a dropped one",
		[]bool{e.mr.Exists(imagedata.WorkloadKey(nsShop, kindDeployment, "w0000")), e.mr.Exists(lastBudgetKey)}, []bool{true, false})
	wantTruncated(t, e, yes)
}
