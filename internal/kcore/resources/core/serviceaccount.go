package core

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8scorev1 "k8s.io/api/core/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetServiceAccountsByNamespace(namespace string) ([]k8scorev1.ServiceAccount, error) {
	return k8sclient.List(constants.ResourceListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8scorev1.ServiceAccountList, error) {
			return c.CoreV1().ServiceAccounts(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8scorev1.ServiceAccountList) []k8scorev1.ServiceAccount { return l.Items },
		constants.ErrFailedToFetchServiceAccounts, namespace)
}
