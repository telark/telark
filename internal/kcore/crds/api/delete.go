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

func DeleteCustomResourceByName(name string, metadata base.Metadata) shared.KubernetesAPIData {
	prep := prepareNamed(name, metadata)
	if !prep.ok {
		return prep.errEnvelope
	}
	ctx, cancel := timeout.ContextWithTimeoutCause(constants.CrdDeleteTimeout)
	defer cancel()

	if err := prep.client.Delete(ctx, name, k8smetav1.DeleteOptions{}); err != nil {
		return errorEnvelope(errors.ErrDeleteRes, name, err)
	}
	return okEnvelope(messages.SuccessDeleteRes, name, metadata.Kind, nil)
}
