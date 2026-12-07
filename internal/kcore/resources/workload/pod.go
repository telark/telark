package workload

import (
	"context"
	"fmt"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/internal/kcore/resilience/timeout"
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

func GetPodsByNamespace(namespace string) ([]k8scorev1.Pod, error) {
	client, err := k8sclient.InitKubernetesClient()
	if err != nil {
		return nil, err
	}

	ctx, cancel := timeout.ContextWithTimeoutCause(constants.PodListTimeout)
	defer cancel()

	pods, err := client.CoreV1().Pods(namespace).List(ctx, k8smetav1.ListOptions{})
	if err != nil {
		k8sclient.GetLogger().Error(fmt.Sprintf(string(constants.ErrFailedToFetchPods), namespace, err))
		return nil, err
	}
	return pods.Items, nil
}
