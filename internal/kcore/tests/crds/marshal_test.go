package crds

import (
	"encoding/json"
	"testing"

	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/kcore/crds/api"
	"github.com/telark/telark/internal/kcore/shared"
)

const (
	marshalPrefix   = "error while marshaling JSON payload: "
	expectedMessage = "%s: status=%d message=%q err=%v, want %d %q"
)

// Seen in the API: the message read "error while marshaling JSON payload: %v".
func TestPatchMarshalFailureNamesTheCause(t *testing.T) {
	payload := map[string]any{TestSpecKey: make(chan int)}
	_, cause := json.Marshal(payload)
	if cause == nil {
		t.Fatal("the payload must not encode")
	}
	want := marshalPrefix + cause.Error()
	md := widgetMetadata(nil)
	for name, patch := range map[string]func(v1alpha1.Metadata, string, map[string]any) shared.KubernetesAPIData{
		"PatchCustomResource":           api.PatchCustomResource,
		"PatchCustomResourceStatus":     api.PatchCustomResourceStatus,
		"PatchCustomResourceStatusOnce": api.PatchCustomResourceStatusOnce,
	} {
		got := patch(md, TestName, payload)
		if got.Status != shared.StatusInternalServerError || got.Message != want ||
			got.Error == nil || got.Error.Error() != cause.Error() {
			t.Errorf(expectedMessage, name, got.Status, got.Message, got.Error, shared.StatusInternalServerError, want)
		}
	}
}
