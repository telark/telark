package workload

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8sbatchv1 "k8s.io/api/batch/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetJobsByNamespace(namespace string) ([]k8sbatchv1.Job, error) {
	return k8sclient.List(constants.WorkloadListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8sbatchv1.JobList, error) {
			return c.BatchV1().Jobs(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8sbatchv1.JobList) []k8sbatchv1.Job { return l.Items },
		constants.ErrFailedToFetchJobs, namespace)
}
