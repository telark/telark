package reportsapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/exporter/internal/constants"
	reportshandler "github.com/telark/telark/services/exporter/internal/handlers/reports"
	"github.com/telark/telark/services/exporter/internal/managers/envs"
	reportsutil "github.com/telark/telark/services/exporter/internal/utils/reports"
	snaputil "github.com/telark/telark/services/exporter/internal/utils/snapshot"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

const (
	storagePath      = "/reports/storage"
	storagePVC       = "reports-claim"
	storageNamespace = "ops"
	missingDir       = "absent"
	noReports        = 0
	oneReport        = 1
	noBytes          = 0
	claimCapacity    = "1Mi"
	claimBytes       = 1 << 20
	claimAPIVersion  = "v1"
	claimKind        = "PersistentVolumeClaim"
	createStep       = "create"
	snapshotBytes    = 4096
	snapshotFileMode = 0o600

	statsRefreshEnv    = "SNAPSHOT_STATS_REFRESH_SEC"
	statsWalkedPerRead = "0"
)

type storageSpace struct {
	Bytes   uint64   `json:"bytes"`
	Percent *float64 `json:"percent"`
}

type storageInfo struct {
	Total        storageSpace `json:"totalPVCSpace"`
	Consumed     storageSpace `json:"consumedSpace"`
	Available    storageSpace `json:"availableSpace"`
	Reports      int          `json:"totalReports"`
	PVCName      string       `json:"pvcName"`
	PVCNamespace string       `json:"pvcNamespace"`
}

func readStorage(t *testing.T) storageInfo {
	t.Helper()
	rec := httptest.NewRecorder()
	reportshandler.GetReportsStorage()(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, storagePath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf(statusFmt, "storage", rec.Code, http.StatusOK)
	}
	return decodeData[storageInfo](t, rec)
}

func setClaim(t *testing.T) {
	t.Helper()
	claim := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": claimAPIVersion,
		"kind":       claimKind,
		"metadata":   map[string]any{"name": storagePVC, "namespace": storageNamespace},
		"status":     map[string]any{"capacity": map[string]any{"storage": claimCapacity}},
	}}
	k8sclient.SetDynamicClient(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), claim))
	t.Cleanup(func() { k8sclient.SetDynamicClient(nil) })
}

func TestReportsStorageCountsReportsAndNamesTheClaim(t *testing.T) {
	t.Setenv(constants.ReportsPVCNameEnv, storagePVC)
	t.Setenv(constants.ReportsPVCNamespaceEnv, storageNamespace)
	setRoot(t)
	if empty := readStorage(t); empty.Reports != noReports || empty.Consumed.Bytes != noBytes {
		t.Fatalf("empty volume = %+v, want no reports and no bytes", empty)
	}
	if rec := create(t, createBody(t, actor)); rec.Code != http.StatusOK {
		t.Fatalf(statusFmt, createStep, rec.Code, http.StatusOK)
	}
	got := readStorage(t)
	if got.Reports != oneReport || got.Consumed.Bytes == noBytes {
		t.Fatalf("after one report = %+v, want 1 report and some bytes", got)
	}
	// No cluster here: the capacity reads as zero and the percentages are left out.
	if got.Total.Bytes != noBytes || got.Available.Bytes != noBytes || got.Consumed.Percent != nil {
		t.Fatalf("unknown capacity = %+v, want zeros without percentages", got)
	}
	if got.PVCName != storagePVC || got.PVCNamespace != storageNamespace {
		t.Fatalf("claim = %s/%s, want %s/%s", got.PVCNamespace, got.PVCName, storageNamespace, storagePVC)
	}
}

func TestReportsStorageReadsTheClaimCapacity(t *testing.T) {
	t.Setenv(constants.ReportsPVCNameEnv, storagePVC)
	t.Setenv(constants.ReportsPVCNamespaceEnv, storageNamespace)
	setClaim(t)
	setRoot(t)
	if rec := create(t, createBody(t, actor)); rec.Code != http.StatusOK {
		t.Fatalf(statusFmt, createStep, rec.Code, http.StatusOK)
	}
	got := readStorage(t)
	if got.Total.Bytes != claimBytes || got.Consumed.Bytes == noBytes || got.Available.Bytes != claimBytes-got.Consumed.Bytes {
		t.Fatalf("known capacity = %+v, want %d total split into consumed and available", got, claimBytes)
	}
	if got.Consumed.Percent == nil || got.Available.Percent == nil || got.Total.Percent != nil {
		t.Fatalf("known capacity = %+v, want percentages on consumed and available only", got)
	}
}

// Both kinds share the claim: each answer reports its own use, and both the same space left.
func TestStorageLeftCountsSnapshotsAndReports(t *testing.T) {
	for _, env := range []string{constants.ReportsPVCNameEnv, constants.SnapshotsPVCNameEnv} {
		t.Setenv(env, storagePVC)
	}
	for _, env := range []string{constants.ReportsPVCNamespaceEnv, constants.SnapshotsPVCNamespaceEnv} {
		t.Setenv(env, storageNamespace)
	}
	setClaim(t)
	setRoot(t)
	snapshots := t.TempDir()
	t.Setenv(constants.SnapshotsPathEnv, snapshots)
	t.Setenv(statsRefreshEnv, statsWalkedPerRead)
	envs.InitSnapshotsPath()
	envs.InitSnapshotStatsRefreshInterval()
	if err := os.WriteFile(filepath.Join(snapshots, "V1.json"), make([]byte, snapshotBytes), snapshotFileMode); err != nil {
		t.Fatal(err)
	}
	if rec := create(t, createBody(t, actor)); rec.Code != http.StatusOK {
		t.Fatalf(statusFmt, createStep, rec.Code, http.StatusOK)
	}
	reports, infos := readStorage(t), snaputil.BuildSnapshotInfos()
	left := claimBytes - snapshotBytes - reports.Consumed.Bytes
	if reports.Consumed.Bytes == noBytes || reports.Available.Bytes != left {
		t.Fatalf("reports = %+v, want %d bytes left", reports, left)
	}
	if infos.ConsumedSpace.Bytes != snapshotBytes || infos.AvailableSpace.Bytes != left {
		t.Fatalf("snapshots = %+v, want %d bytes used and %d left", infos, snapshotBytes, left)
	}
	available, total, percent := snaputil.GetStorageInfo()
	used := fmt.Sprintf("%d%%", (claimBytes-left)*100/claimBytes)
	if available != snaputil.FormatBytes(left) || total != snaputil.FormatBytes(claimBytes) || percent != used {
		t.Fatalf("storage info = %s of %s, %s used, want %s used", available, total, percent, used)
	}
}

func TestReportsStorageAnswersWhenTheVolumeIsMissing(t *testing.T) {
	t.Setenv(constants.ReportsPathEnv, filepath.Join(t.TempDir(), missingDir))
	envs.InitReportsPath()
	if got := readStorage(t); got.Reports != noReports || got.Consumed.Bytes != noBytes {
		t.Fatalf("missing volume = %+v, want zeros", got)
	}
}

func TestReportsUsageCountsKeptReports(t *testing.T) {
	root := setRoot(t)
	if rec := create(t, createBody(t, actor)); rec.Code != http.StatusOK {
		t.Fatalf(statusFmt, createStep, rec.Code, http.StatusOK)
	}
	if err := reportsutil.Keep(root, planID, keptName); err != nil {
		t.Fatalf("keep: %v", err)
	}
	used, count, err := reportsutil.Usage(root)
	if err != nil || count != oneReport || used == noBytes {
		t.Fatalf("usage = %d bytes, %d reports, %v; want some bytes and 1 report", used, count, err)
	}
	if _, _, err := reportsutil.Usage(filepath.Join(root, missingDir)); err == nil {
		t.Fatal("usage of a missing root returned no error")
	}
}
