package api

import (
	"context"
	"encoding/json"

	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/kcore/shared"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
)

func PatchCustomResource(metadata v1alpha1.Metadata, name string, payload map[string]any) shared.KubernetesAPIData {
	patchBytes, err := json.Marshal(payload)
	if err != nil {
		return errorEnvelopeNoName(errors.ErrRestMarshalPayload, err)
	}

	return performRetryingWrite(name, metadata,
		func(ctx context.Context, client dynamic.ResourceInterface) (*unstructured.Unstructured, error) {
			return client.Patch(ctx, name, types.MergePatchType, patchBytes, k8smetav1.PatchOptions{})
		},
	)
}
