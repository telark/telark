package core

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8scorev1 "k8s.io/api/core/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetConfigMapsByNamespace(namespace string) ([]k8scorev1.ConfigMap, error) {
	return k8sclient.List(constants.ResourceListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8scorev1.ConfigMapList, error) {
			return c.CoreV1().ConfigMaps(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8scorev1.ConfigMapList) []k8scorev1.ConfigMap { return l.Items },
		constants.ErrFailedToFetchConfigMaps, namespace)
}
