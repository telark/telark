package api

import (
	"github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
	"github.com/telark/telark/internal/data/metadata/base"
	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/resilience/timeout"
	"github.com/telark/telark/internal/kcore/shared"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func CreateCustomResource(template *unstructured.Unstructured, metadata base.Metadata) shared.KubernetesAPIData {
	prep := prepare(metadata)
	if !prep.ok {
		return prep.errEnvelope
	}
	ctx, cancel := timeout.ContextWithTimeoutCause(constants.CrdCreateTimeout)
	defer cancel()

	resource, err := prep.client.Create(ctx, template, k8smetav1.CreateOptions{})
	if err != nil {
		if k8serrors.IsAlreadyExists(err) {
			return shared.CreateKubernetesAPIData(shared.StatusConflict, string(errors.ErrResExists), nil, nil)
		}
		return errorEnvelope(errors.ErrCreateRes, template.GetName(), err)
	}
	return okEnvelope(messages.SuccessCreateRes, template.GetName(), metadata.Kind, resource)
}
