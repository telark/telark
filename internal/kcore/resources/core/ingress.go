package core

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8snetworkingv1 "k8s.io/api/networking/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetIngressesByNamespace(namespace string) ([]k8snetworkingv1.Ingress, error) {
	return k8sclient.List(constants.ResourceListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8snetworkingv1.IngressList, error) {
			return c.NetworkingV1().Ingresses(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8snetworkingv1.IngressList) []k8snetworkingv1.Ingress { return l.Items },
		constants.ErrFailedToFetchIngresses, namespace)
}
