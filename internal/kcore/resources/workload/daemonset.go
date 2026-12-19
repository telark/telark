package workload

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8sappsv1 "k8s.io/api/apps/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetDaemonSetsByNamespace(namespace string) ([]k8sappsv1.DaemonSet, error) {
	return k8sclient.List(constants.WorkloadListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8sappsv1.DaemonSetList, error) {
			return c.AppsV1().DaemonSets(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8sappsv1.DaemonSetList) []k8sappsv1.DaemonSet { return l.Items },
		constants.ErrFailedToFetchDaemonsets, namespace)
}
