package workload

import (
	"context"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	k8sbatchv1 "k8s.io/api/batch/v1"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func GetCronJobsByNamespace(namespace string) ([]k8sbatchv1.CronJob, error) {
	return k8sclient.List(constants.WorkloadListTimeout,
		func(ctx context.Context, c *kubernetes.Clientset) (*k8sbatchv1.CronJobList, error) {
			return c.BatchV1().CronJobs(namespace).List(ctx, k8smetav1.ListOptions{})
		},
		func(l *k8sbatchv1.CronJobList) []k8sbatchv1.CronJob { return l.Items },
		constants.ErrFailedToFetchJobs, namespace)
}
