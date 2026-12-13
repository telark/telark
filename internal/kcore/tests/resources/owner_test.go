package resources

import (
	"testing"

	"github.com/telark/telark/internal/kcore/resources/workload"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	podHash   = "7d9f6b"
	kindJob   = "Job"
	webName   = "web"
	webAPI    = "web-api"
	podSuffix = "-x2"
	sep       = "-"
)

// ownedPod builds a pod whose controller is kind/name; an empty kind gives a bare pod.
func ownedPod(name, kind, owner string, labels map[string]string) *corev1.Pod {
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: TestWorkloadNamespace, Labels: labels}}
	if kind != "" {
		controller := true
		pod.OwnerReferences = []metav1.OwnerReference{{Kind: kind, Name: owner, Controller: &controller}}
	}
	return pod
}

func hashLabels() map[string]string {
	return map[string]string{appsv1.DefaultDeploymentUniqueLabelKey: podHash}
}

func TestPodController(t *testing.T) {
	notController := ownedPod("orphan", "", "", nil)
	notController.OwnerReferences = []metav1.OwnerReference{{Kind: workload.KindReplicaSet, Name: "rs"}}
	cases := []struct {
		name     string
		pod      *corev1.Pod
		kind     string
		owner    string
		resolved bool
	}{
		{"deployment through its ReplicaSet",
			ownedPod(webName+sep+podHash+podSuffix, workload.KindReplicaSet, webName+sep+podHash, hashLabels()),
			workload.KindDeployment, webName, true},
		{"web-api is not web",
			ownedPod(webAPI+sep+podHash+podSuffix, workload.KindReplicaSet, webAPI+sep+podHash, hashLabels()),
			workload.KindDeployment, webAPI, true},
		{"statefulset", ownedPod("db-0", workload.KindStatefulSet, "db", nil), workload.KindStatefulSet, "db", true},
		{"daemonset", ownedPod("agent-x2", workload.KindDaemonSet, "agent", nil), workload.KindDaemonSet, "agent", true},
		{"job", ownedPod("migrate-x2", kindJob, "migrate", nil), kindJob, "migrate", true},
		{"foreign ReplicaSet keeps its own name",
			ownedPod("rs-x2", workload.KindReplicaSet, "standalone", hashLabels()),
			workload.KindReplicaSet, "standalone", true},
		{"ReplicaSet without the hash label",
			ownedPod(webName+sep+podHash+podSuffix, workload.KindReplicaSet, webName+sep+podHash, nil),
			workload.KindReplicaSet, webName + sep + podHash, true},
		{"ReplicaSet named only by the hash",
			ownedPod(podHash+podSuffix, workload.KindReplicaSet, sep+podHash, hashLabels()),
			workload.KindReplicaSet, sep + podHash, true},
		{"bare pod", ownedPod("debug", "", "", nil), workload.KindPod, "debug", true},
		{"owner reference that is not a controller", notController, workload.KindPod, "orphan", true},
		{"static pod owned by its node",
			ownedPod("etcd-minikube", workload.KindNode, "minikube", nil), workload.KindPod, "etcd-minikube", true},
		{"no pod", nil, "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kind, owner, ok := workload.PodController(tc.pod)
			if kind != tc.kind || owner != tc.owner || ok != tc.resolved {
				t.Fatalf("PodController = (%q, %q, %t), want (%q, %q, %t)", kind, owner, ok, tc.kind, tc.owner, tc.resolved)
			}
		})
	}
}

func TestOwnedBy(t *testing.T) {
	webPod := ownedPod(webName+sep+podHash+podSuffix, workload.KindReplicaSet, webName+sep+podHash, hashLabels())
	apiPod := ownedPod(webAPI+sep+podHash+podSuffix, workload.KindReplicaSet, webAPI+sep+podHash, hashLabels())
	cases := []struct {
		name  string
		pod   *corev1.Pod
		kind  string
		owner string
		want  bool
	}{
		{"web owns its pod", webPod, workload.KindDeployment, webName, true},
		{"web does not own web-api's pod", apiPod, workload.KindDeployment, webName, false},
		{"same name, other kind", webPod, workload.KindStatefulSet, webName, false},
		{"no pod", nil, workload.KindDeployment, webName, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := workload.OwnedBy(tc.pod, tc.kind, tc.owner); got != tc.want {
				t.Fatalf("OwnedBy(%q, %q) = %t, want %t", tc.kind, tc.owner, got, tc.want)
			}
		})
	}
}
