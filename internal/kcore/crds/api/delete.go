package api

import (
	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/resilience"
	"github.com/telark/telark/internal/kcore/shared"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func DeleteCustomResourceByName(name string, metadata v1alpha1.Metadata) shared.KubernetesAPIData {
	prep := prepareNamed(name, metadata)
	if !prep.ok {
		return prep.errEnvelope
	}
	ctx, cancel := resilience.ContextWithTimeoutCause(constants.CrdDeleteTimeout)
	defer cancel()

	if err := prep.client.Delete(ctx, name, k8smetav1.DeleteOptions{}); err != nil {
		return errorEnvelope(errors.ErrDeleteRes, name, err)
	}
	return okEnvelope(messages.SuccessDeleteRes, name, metadata.Kind, nil)
}
