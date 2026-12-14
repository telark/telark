package api

import (
	"github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
	"github.com/telark/telark/internal/data/metadata/base"
	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/resilience/timeout"
	"github.com/telark/telark/internal/kcore/shared"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func GetCustomResourceByName(name string, metadata base.Metadata) shared.KubernetesAPIData {
	prep := prepareNamed(name, metadata)
	if !prep.ok {
		return prep.errEnvelope
	}
	ctx, cancel := timeout.ContextWithTimeoutCause(constants.CrdGetTimeout)
	defer cancel()

	resource, err := prep.client.Get(ctx, name, k8smetav1.GetOptions{})
	if err != nil {
		return errorEnvelope(errors.ErrGetRes, name, err)
	}
	return okEnvelope(messages.SuccessGetRes, name, metadata.Kind, resource)
}

func ListCustomResources(metadata base.Metadata) shared.KubernetesAPIData {
	prep := prepare(metadata)
	if !prep.ok {
		return prep.errEnvelope
	}
	ctx, cancel := timeout.ContextWithTimeoutCause(constants.CrdListTimeout)
	defer cancel()

	resourceList, err := prep.client.List(ctx, k8smetav1.ListOptions{})
	if err != nil {
		return errorEnvelopeNoName(errors.ErrListRes, err)
	}
	return shared.CreateKubernetesAPIData(shared.StatusOK, string(messages.SuccessListRes), resourceList, nil)
}
