package workload

import (
	"strings"

	"github.com/telark/telark/internal/kcore/constants"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	KindReplicaSet = "ReplicaSet"
	KindPod        = "Pod"
	KindNode       = "Node"

	nameSeparator = "-"
)

func PodController(pod *corev1.Pod) (kind, name string, ok bool) {
	if pod == nil {
		return constants.EmptyString, constants.EmptyString, false
	}
	ref := metav1.GetControllerOf(pod)
	if ref == nil || ref.Kind == KindNode {
		return KindPod, pod.Name, true
	}
	if ref.Kind == KindReplicaSet {
		if deployment, found := deploymentOf(ref.Name, pod.Labels[appsv1.DefaultDeploymentUniqueLabelKey]); found {
			return KindDeployment, deployment, true
		}
	}
	return ref.Kind, ref.Name, true
}

func OwnedBy(pod *corev1.Pod, kind, name string) bool {
	k, n, ok := PodController(pod)
	return ok && k == kind && n == name
}

func deploymentOf(replicaSet, hash string) (string, bool) {
	if hash == constants.EmptyString {
		return constants.EmptyString, false
	}
	// A ReplicaSet adopted under another name is missed, which leaves its pods out rather than counting a stranger's.
	deployment, found := strings.CutSuffix(replicaSet, nameSeparator+hash)
	return deployment, found && deployment != constants.EmptyString
}
