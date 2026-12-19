package api

import (
	"fmt"

	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/kcore/shared"
	"k8s.io/client-go/dynamic"
)

type preparedCall struct {
	client      dynamic.ResourceInterface
	errEnvelope shared.KubernetesAPIData
	ok          bool
}

func prepareNamed(name string, metadata v1alpha1.Metadata) preparedCall {
	if vErr := ValidateResourceName(name); vErr != nil {
		return preparedCall{
			errEnvelope: shared.CreateKubernetesAPIData(
				shared.StatusBadRequest,
				string(errors.ErrResourceNameCannotBeEmpty),
				nil, vErr,
			),
		}
	}
	return prepare(metadata)
}

func prepare(metadata v1alpha1.Metadata) preparedCall {
	client, cErr := GetResourceClient(metadata)
	if cErr != nil {
		return preparedCall{errEnvelope: shared.HandleClientError(cErr)}
	}
	return preparedCall{client: client, ok: true}
}

func errorEnvelope(tpl errors.Error, name string, err error) shared.KubernetesAPIData {
	return shared.CreateKubernetesAPIData(
		shared.StatusInternalServerError,
		fmt.Sprintf(string(tpl), name, err),
		nil, err,
	)
}

func errorEnvelopeNoName(tpl errors.Error, err error) shared.KubernetesAPIData {
	return shared.CreateKubernetesAPIData(
		shared.StatusInternalServerError,
		fmt.Sprintf(string(tpl), err),
		nil, err,
	)
}

func okEnvelope(tpl messages.Message, name, kind string, resource any) shared.KubernetesAPIData {
	return shared.CreateKubernetesAPIData(
		shared.StatusOK,
		fmt.Sprintf(string(tpl), name, kind),
		resource, nil,
	)
}
