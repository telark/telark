package workload

import (
	"context"
	"fmt"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8scorev1 "k8s.io/api/core/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func ListWorkloadPods(
	ctx context.Context,
	client kubernetes.Interface,
	namespace, kind, name string,
) ([]k8scorev1.Pod, string, error) {
	selector, err := PodSelector(ctx, client, namespace, kind, name)
	if err != nil {
		return nil, constants.EmptyString, err
	}

	pods, err := client.CoreV1().Pods(namespace).List(ctx, k8smetav1.ListOptions{LabelSelector: selector})
	if err != nil {
		err = fmt.Errorf(string(constants.ErrFailedToListWorkloadPods), kind, namespace, name, err)
		k8sclient.GetLogger().Error(err.Error())
		return nil, constants.EmptyString, err
	}

	owned := make([]k8scorev1.Pod, constants.EmptySliceLength, len(pods.Items))
	for i := range pods.Items {
		if OwnedBy(&pods.Items[i], kind, name) {
			owned = append(owned, pods.Items[i])
		}
	}
	return owned, selector, nil
}
