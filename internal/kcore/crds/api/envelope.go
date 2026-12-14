package api

import (
	"fmt"

	"github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
	"github.com/telark/telark/internal/data/metadata/base"
	crdutils "github.com/telark/telark/internal/kcore/crds/utils"
	"github.com/telark/telark/internal/kcore/shared"
	"k8s.io/client-go/dynamic"
)

type preparedCall struct {
	client      dynamic.ResourceInterface
	errEnvelope shared.KubernetesAPIData
	ok          bool
}

func prepareNamed(name string, metadata base.Metadata) preparedCall {
	if vErr := crdutils.ValidateResourceName(name); vErr != nil {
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

func prepare(metadata base.Metadata) preparedCall {
	client, cErr := crdutils.GetResourceClient(metadata)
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
