package shared

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/telark/telark/internal/rest/base"
	"github.com/telark/telark/internal/rest/clients/shared"
	"github.com/telark/telark/internal/rest/endpoints/reports"
	"github.com/telark/telark/internal/rest/response"
)

const marshalPrefix = "error while marshaling JSON payload: "

// Seen in the API: the message read "error while marshaling JSON payload: %v".
func TestMarshalFailureMessageNamesTheCause(t *testing.T) {
	client := shared.New(base.Exporter)
	invalidRaw := json.RawMessage(invalidJSONBody)
	unsupported := map[string]any{"spec": make(chan int)}
	tests := map[string]struct {
		payload any
		send    func() *response.GenericResponse
	}{
		"CreateJSON": {invalidRaw, func() *response.GenericResponse {
			return client.CreateJSON(reports.CreatePlanReport, invalidRaw)
		}},
		"ExecuteRequestWithHeaders": {unsupported, func() *response.GenericResponse {
			return shared.ExecuteRequestWithHeaders(client, base.Post, reports.CreatePlanReport, unsupported, nil)
		}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, cause := json.Marshal(tc.payload)
			if cause == nil {
				t.Fatal("the payload must not encode")
			}
			want := marshalPrefix + cause.Error()
			got := tc.send()
			if got.Status != http.StatusInternalServerError || got.Operation != string(response.OperationError) || got.Message != want {
				t.Fatalf("response = %d %s %q, want 500 %s %q", got.Status, got.Operation, got.Message, response.OperationError, want)
			}
		})
	}
}
