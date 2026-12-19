package core

import (
	"context"
	stderrors "errors"

	dataerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8scorev1 "k8s.io/api/core/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetServicesByNamespace(namespace string) ([]k8scorev1.Service, error) {
	// An empty namespace would list the Services of every namespace.
	if namespace == constants.EmptyString {
		return nil, stderrors.New(string(dataerrors.ErrK8sEmptyNsOrResName))
	}
	return k8sclient.List(constants.ServiceListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8scorev1.ServiceList, error) {
			return c.CoreV1().Services(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8scorev1.ServiceList) []k8scorev1.Service { return l.Items },
		constants.ErrFailedToFetchServices, namespace)
}
