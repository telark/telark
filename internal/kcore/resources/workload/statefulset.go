package workload

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8sappsv1 "k8s.io/api/apps/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetStatefulSetsByNamespace(namespace string) ([]k8sappsv1.StatefulSet, error) {
	return k8sclient.List(constants.WorkloadListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8sappsv1.StatefulSetList, error) {
			return c.AppsV1().StatefulSets(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8sappsv1.StatefulSetList) []k8sappsv1.StatefulSet { return l.Items },
		constants.ErrFailedToFetchStatefulsets, namespace)
}
