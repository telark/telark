package diffpure

import (
	"context"
	"testing"
	"time"

	appresource "github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/applications/history/diff"
	"github.com/telark/telark/services/discovery/internal/core/applications/history/manifestdiff"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	annotatedUser  = "alice"
	storedReplicas = 1
	freshReplicas  = 2
	annotationAge  = 10 * time.Minute
)

func annotatedDeployment(replicas int, lastModifiedAt time.Time) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1",
		"kind":       kindDeployment,
		"metadata": map[string]any{
			"name": workloadAPI, "namespace": diffNamespace,
			"annotations": map[string]any{constants.AnnotationLastModifiedAt: lastModifiedAt.UTC().Format(time.RFC3339)},
		},
		"spec": map[string]any{"replicas": int64(replicas)},
	}}
}

func annotatedApp(lastModifiedAt time.Time, image string) appresource.Application {
	return appresource.Application{
		Name:      "scaled",
		Resources: []appresource.Resource{{Namespace: diffNamespace, Kind: kindDeployment, Name: workloadAPI}},
		Images:    []string{image},
		History: appresource.ApplicationHistory{
			Generation:     constants.ThreeValue,
			LastModifiedBy: annotatedUser,
			LastModifiedAt: lastModifiedAt.UTC().Format(time.RFC3339),
		},
	}
}

// The admission that stamps the last-modified annotation never sees a /scale write, so
// the app's annotation still names an earlier change: three scale entries shared its
// timestamp and author. A spec that changed under an unchanged annotation takes the
// detection time and no author; an annotated write keeps its attribution.
func TestDiffApplicationsScaleWriteIsNotAttributedToStaleAnnotation(t *testing.T) {
	earlier := time.Now().Add(-annotationAge)
	annotated := earlier.Add(annotationAge / constants.TwoValue)
	cases := []struct {
		name         string
		oldAnnotated time.Time
		wantBy       string
	}{
		{name: "annotated write", oldAnnotated: earlier, wantBy: annotatedUser},
		{name: "scale write", oldAnnotated: annotated, wantBy: constants.EmptyString},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stored := annotatedApp(annotated, diffImage)
			fresh := annotatedApp(annotated, "nginx:2.0")
			opts := &diff.DiffOptions{
				PrewrittenGeneration: sealedGeneration,
				PrewrittenSnapshots: []appresource.ApplicationSnapshot{
					{Generation: sealedGeneration, ID: "s4", Namespace: diffNamespace, Path: "prod/s4.json"},
				},
				ManifestPairs: []manifestdiff.ManifestPair{{
					Old: annotatedDeployment(storedReplicas, tc.oldAnnotated),
					New: annotatedDeployment(freshReplicas, annotated),
				}},
				FromCoalescingFlush: true,
			}
			created := constants.DefaultInitValue
			history, _, outcome := diff.DiffApplications(context.Background(), diff.DiffDeps{
				ReadBaseline:        noopBaseline,
				CreateSnapshot:      recordingCreate(&created),
				GetSnapshotManifest: emptyManifest,
				Redis:               newRedis(t),
			}, &stored, fresh, opts)
			testutil.Equal(t, outcomeField, outcome, diff.OutcomeAuthored)
			entry := diff.LastChangeLogEntry(history)
			testutil.Equal(t, "changedBy", entry.ChangedBy, tc.wantBy)
			detected, err := time.Parse(time.RFC3339, entry.DetectedAt)
			testutil.Equal(t, "detectedAt parses", err, nil)
			wantAnnotated := tc.wantBy != constants.EmptyString
			testutil.Equal(t, "detectedAt is the annotation time", detected.Equal(annotated.Truncate(time.Second)), wantAnnotated)
		})
	}
}
