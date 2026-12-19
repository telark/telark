package api

import (
	"context"

	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/resilience"
	"github.com/telark/telark/internal/kcore/shared"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/util/retry"
)

type writeFn func(ctx context.Context, client dynamic.ResourceInterface) (*unstructured.Unstructured, error)

func performRetryingWrite(name string, metadata v1alpha1.Metadata, op writeFn) shared.KubernetesAPIData {
	return performWrite(name, metadata, retry.DefaultRetry, k8serrors.IsConflict, op)
}

func performWrite(
	name string,
	metadata v1alpha1.Metadata,
	backoff wait.Backoff,
	retriable func(error) bool,
	op writeFn,
) shared.KubernetesAPIData {
	prep := prepareNamed(name, metadata)
	if !prep.ok {
		return prep.errEnvelope
	}
	ctx, cancel := resilience.ContextWithTimeoutCause(constants.CrdPatchTimeout)
	defer cancel()

	var resource *unstructured.Unstructured
	rErr := retry.OnError(backoff, retriable, func() error {
		var opErr error
		resource, opErr = op(ctx, prep.client)
		return opErr
	})
	if rErr != nil {
		return errorEnvelope(errors.ErrUpdateRes, name, rErr)
	}
	return okEnvelope(messages.SuccessUpdateRes, name, metadata.Kind, resource)
}
