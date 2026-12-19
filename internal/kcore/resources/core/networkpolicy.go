package core

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8snetworkingv1 "k8s.io/api/networking/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetNetworkPoliciesByNamespace(namespace string) ([]k8snetworkingv1.NetworkPolicy, error) {
	return k8sclient.List(constants.ResourceListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8snetworkingv1.NetworkPolicyList, error) {
			return c.NetworkingV1().NetworkPolicies(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8snetworkingv1.NetworkPolicyList) []k8snetworkingv1.NetworkPolicy { return l.Items },
		constants.ErrFailedToFetchNetworkPolicies, namespace)
}
