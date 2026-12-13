package images

import (
	"context"
	"fmt"

	"github.com/telark/telark/internal/kcore/constants"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	runningPodsSelector = "status.phase=Running"
	errListRunningPods  = "list running pods: %w"
)

// ListRunningPods hands fn one page at a time. An expired Continue token (410) ends the walk with an error and never
// falls back to an unpaged list, which would hold every pod of the cluster at once.
func ListRunningPods(ctx context.Context, client kubernetes.Interface, pageSize int64, fn func([]corev1.Pod) error) error {
	opts := metav1.ListOptions{FieldSelector: runningPodsSelector, Limit: pageSize}
	for {
		page, err := client.CoreV1().Pods(metav1.NamespaceAll).List(ctx, opts)
		if err != nil {
			return fmt.Errorf(errListRunningPods, err)
		}
		if err := fn(page.Items); err != nil {
			return err
		}
		if page.Continue == constants.EmptyString {
			return nil
		}
		opts.Continue = page.Continue
	}
}
