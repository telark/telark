package api

import (
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/resilience"
	"github.com/telark/telark/internal/kcore/shared"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func CheckCustomResourceExistsByName(name string, metadata v1alpha1.Metadata) (bool, error) {
	if err := ValidateResourceName(name); err != nil {
		return false, err
	}

	resourceClient, err := GetResourceClient(metadata)
	if err != nil {
		return false, err
	}

	ctx, cancel := resilience.ContextWithTimeoutCause(constants.CrdGetTimeout)
	defer cancel()

	_, err = resourceClient.Get(ctx, name, k8smetav1.GetOptions{})
	return shared.ExistsFromGetError(err)
}
