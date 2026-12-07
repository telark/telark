package workload

import (
	"context"
	"fmt"

	"github.com/telark/telark/internal/kcore/constants"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func PodSelector(ctx context.Context, client kubernetes.Interface, namespace, kind, name string) (string, error) {
	spec, err := workloadSelector(ctx, client, namespace, kind, name)
	if err != nil {
		return constants.EmptyString, fmt.Errorf(string(constants.ErrWorkloadPodSelector), kind, namespace, name, err)
	}
	selector, err := metav1.LabelSelectorAsSelector(spec)
	if err != nil {
		return constants.EmptyString, fmt.Errorf(string(constants.ErrWorkloadPodSelector), kind, namespace, name, err)
	}
	// A nil selector converts to "nothing" and an empty one to "everything": neither names a workload's pods.
	if spec == nil || selector.Empty() {
		return constants.EmptyString, fmt.Errorf(string(constants.ErrWorkloadPodSelectorEmpty), kind, namespace, name)
	}
	return selector.String(), nil
}

func workloadSelector(
	ctx context.Context,
	c kubernetes.Interface,
	ns, kind, name string,
) (*metav1.LabelSelector, error) {
	switch kind {
	case KindDeployment:
		d, err := c.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		return d.Spec.Selector, nil
	case KindStatefulSet:
		s, err := c.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		return s.Spec.Selector, nil
	case KindDaemonSet:
		d, err := c.AppsV1().DaemonSets(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		return d.Spec.Selector, nil
	default:
		return nil, fmt.Errorf(string(constants.ErrUnsupportedWorkloadKind), kind)
	}
}
