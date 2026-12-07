package resources

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/kcore/resources/workload"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	labelApp       = "app"
	labelTier      = "tier"
	labelDNS       = "k8s-app"
	labelComponent = "app.kubernetes.io/component"
	labelInstance  = "app.kubernetes.io/instance"
	tierFrontend   = "frontend"
	kubeDNS        = "kube-dns"
	coreDNS        = "coredns"
	kyverno        = "kyverno"
	admission      = "admission-controller"
	background     = "background-controller"
	dbName         = "db"
	agentName      = "agent"
	webSelector    = "app=web,tier in (frontend)"
	eq             = "="
	missing        = "gone"
)

var errAPIDown = errors.New("api server down")

func withLabels(pod *corev1.Pod, labels map[string]string) *corev1.Pod {
	for k, v := range labels {
		pod.Labels[k] = v
	}
	return pod
}

// deploymentPod is a pod of Deployment name through its ReplicaSet, carrying labels.
func deploymentPod(name, suffix string, labels map[string]string) *corev1.Pod {
	pod := ownedPod(name+sep+podHash+suffix, workload.KindReplicaSet, name+sep+podHash, hashLabels())
	return withLabels(pod, labels)
}

func selectorOf(labels map[string]string, exprs ...metav1.LabelSelectorRequirement) *metav1.LabelSelector {
	return &metav1.LabelSelector{MatchLabels: labels, MatchExpressions: exprs}
}

func deployment(name string, selector *metav1.LabelSelector) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: TestWorkloadNamespace},
		Spec:       appsv1.DeploymentSpec{Selector: selector},
	}
}

// cluster holds workloads whose selectors also list strangers' pods: web-api under web's labels, a backend tier,
// a bare pod, a second Kyverno controller, and coredns pods whose names don't carry their label value.
func cluster() *fake.Clientset {
	web := map[string]string{labelApp: webName, labelTier: tierFrontend}
	frontend := metav1.LabelSelectorRequirement{
		Key: labelTier, Operator: metav1.LabelSelectorOpIn, Values: []string{tierFrontend},
	}
	dns := map[string]string{labelDNS: kubeDNS}
	kyvernoAdmission := map[string]string{labelComponent: admission, labelInstance: kyverno}
	agent := map[string]string{labelApp: agentName}
	db := map[string]string{labelApp: dbName}

	bare := withLabels(ownedPod("web-debug", "", "", map[string]string{}), web)
	return fake.NewClientset(
		deployment(webName, selectorOf(map[string]string{labelApp: webName}, frontend)),
		deployment(coreDNS, selectorOf(dns)),
		deployment(kyverno+sep+admission, selectorOf(kyvernoAdmission)),
		deployment("everything", selectorOf(nil)),
		deployment("unselected", nil),
		deployment("bad-operator", selectorOf(nil, metav1.LabelSelectorRequirement{Key: labelApp, Operator: "Near"})),
		&appsv1.StatefulSet{
			ObjectMeta: metav1.ObjectMeta{Name: dbName, Namespace: TestWorkloadNamespace},
			Spec:       appsv1.StatefulSetSpec{Selector: selectorOf(db)},
		},
		&appsv1.DaemonSet{
			ObjectMeta: metav1.ObjectMeta{Name: agentName, Namespace: TestWorkloadNamespace},
			Spec:       appsv1.DaemonSetSpec{Selector: selectorOf(agent)},
		},
		deploymentPod(webName, podSuffix, web),
		deploymentPod(webAPI, podSuffix, web),
		deploymentPod(webName, "-backend", map[string]string{labelApp: webName, labelTier: "backend"}),
		bare,
		deploymentPod(coreDNS, podSuffix, dns),
		deploymentPod(coreDNS, "-y7", dns),
		deploymentPod(kyverno+sep+admission, podSuffix, kyvernoAdmission),
		deploymentPod(kyverno+sep+background, podSuffix, map[string]string{labelComponent: background, labelInstance: kyverno}),
		withLabels(ownedPod(dbName+"-0", workload.KindStatefulSet, dbName, map[string]string{}), db),
		withLabels(ownedPod(agentName+podSuffix, workload.KindDaemonSet, agentName, map[string]string{}), agent),
	)
}

func TestListWorkloadPods(t *testing.T) {
	client := cluster()
	cases := []struct {
		name     string
		kind     string
		workload string
		selector string
		pods     []string
	}{
		{"web keeps its own frontend pod", workload.KindDeployment, webName, webSelector,
			[]string{webName + sep + podHash + podSuffix}},
		{"coredns pods match by selector, not by name", workload.KindDeployment, coreDNS, labelDNS + eq + kubeDNS,
			[]string{coreDNS + sep + podHash + podSuffix, coreDNS + sep + podHash + "-y7"}},
		{"kyverno admission controller only", workload.KindDeployment, kyverno + sep + admission,
			labelComponent + eq + admission + "," + labelInstance + eq + kyverno,
			[]string{kyverno + sep + admission + sep + podHash + podSuffix}},
		{"statefulset", workload.KindStatefulSet, dbName, labelApp + eq + dbName, []string{dbName + "-0"}},
		{"daemonset", workload.KindDaemonSet, agentName, labelApp + eq + agentName, []string{agentName + podSuffix}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pods, selector, err := workload.ListWorkloadPods(t.Context(), client, TestWorkloadNamespace, tc.kind, tc.workload)
			if err != nil || selector != tc.selector {
				t.Fatalf("ListWorkloadPods = selector %q, %v; want %q", selector, err, tc.selector)
			}
			names := make([]string, 0, len(pods))
			for i := range pods {
				names = append(names, pods[i].Name)
			}
			slices.Sort(names)
			if !slices.Equal(names, tc.pods) {
				t.Fatalf("ListWorkloadPods pods = %q, want %q", names, tc.pods)
			}
		})
	}
}

func TestPodSelectorRefusesWhatNamesNoPods(t *testing.T) {
	client := cluster()
	cases := []struct {
		name     string
		kind     string
		workload string
		want     string
	}{
		{"empty selector", workload.KindDeployment, "everything", "Deployment apps/everything has no pod selector"},
		{"nil selector", workload.KindDeployment, "unselected", "Deployment apps/unselected has no pod selector"},
		{"invalid operator", workload.KindDeployment, "bad-operator", "pod selector of Deployment apps/bad-operator: "},
		{"missing workload", workload.KindDeployment, missing, "pod selector of Deployment apps/gone: "},
		{"missing statefulset", workload.KindStatefulSet, missing, "pod selector of StatefulSet apps/gone: "},
		{"missing daemonset", workload.KindDaemonSet, missing, "pod selector of DaemonSet apps/gone: "},
		{"unsupported kind", "CronJob", "nightly", `unsupported workload kind "CronJob"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			selector, err := workload.PodSelector(t.Context(), client, TestWorkloadNamespace, tc.kind, tc.workload)
			if err == nil || selector != "" || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("PodSelector = %q, %v; want an error containing %q", selector, err, tc.want)
			}
			if _, _, err := workload.ListWorkloadPods(t.Context(), client, TestWorkloadNamespace, tc.kind, tc.workload); err == nil {
				t.Fatal("ListWorkloadPods without a selector must fail")
			}
		})
	}
}

func TestListWorkloadPodsReportsListFailure(t *testing.T) {
	client := cluster()
	client.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errAPIDown
	})
	pods, selector, err := workload.ListWorkloadPods(t.Context(), client, TestWorkloadNamespace, workload.KindDeployment, webName)
	if !errors.Is(err, errAPIDown) || pods != nil || selector != "" ||
		err.Error() != "failed to list pods of Deployment apps/web: "+errAPIDown.Error() {
		t.Fatalf("ListWorkloadPods = %v, %q, %v; want the wrapped list error", pods, selector, err)
	}
}
