package core

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8sautoscalingv2 "k8s.io/api/autoscaling/v2"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetHorizontalPodAutoscalersByNamespace(namespace string) ([]k8sautoscalingv2.HorizontalPodAutoscaler, error) {
	return k8sclient.List(constants.ResourceListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8sautoscalingv2.HorizontalPodAutoscalerList, error) {
			return c.AutoscalingV2().HorizontalPodAutoscalers(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8sautoscalingv2.HorizontalPodAutoscalerList) []k8sautoscalingv2.HorizontalPodAutoscaler {
			return l.Items
		},
		constants.ErrFailedToFetchHPAs, namespace)
}
