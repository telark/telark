package core

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8scorev1 "k8s.io/api/core/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetAllNamespaces() ([]k8scorev1.Namespace, error) {
	return k8sclient.List(constants.NamespaceListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8scorev1.NamespaceList, error) {
			return c.CoreV1().Namespaces().List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8scorev1.NamespaceList) []k8scorev1.Namespace { return l.Items },
		constants.ErrFailedToFetchNamespaces)
}
