package imageusage_test

import (
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	k8stesting "k8s.io/client-go/testing"
)

const (
	pulledReason    = "Pulled"
	unhealthyReason = "Unhealthy"
	appField        = "spec.containers{app}"
	pulledMessage   = `Successfully pulled image "nginx:1.27" in 2.5s (2.5s including waiting). Image size: 72099501 bytes.`
	presentMessage  = `Container image "nginx:1.27" already present on machine`
	slowMessage     = `Successfully pulled image "nginx:1.27" in 2h0m0s. Image size: 1 bytes.`
	hugeMessage     = `Successfully pulled image "nginx:1.27" in 2.5s. Image size: 99999999999999999999 bytes.`
	sizelessMessage = `Successfully pulled image "nginx:1.27" in 2.5s`
	pullMillis      = 2500
	imageBytes      = 72099501
	startMillis     = 4000
	readyMillis     = 9000
	events          = "events"
	deployments     = "deployments"
	nextPage        = "next"
	uidOne          = "uid-1"
	uidTwo          = "uid-2"
	uidThree        = "uid-3"
	notRead         = "usage events not read: list Unhealthy events: injected"
	notIndexed      = "usage pod index not refreshed: list deployments: injected"
	stalledFlag     = 2
	wantFailedList  = "warnings = %v, want the failed list"
)

func event(name, reason, podName string, uid types.UID, count int32, message string) *corev1.Event {
	return &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{Namespace: nsShop, Name: name, UID: types.UID(name)},
		InvolvedObject: corev1.ObjectReference{
			Kind: "Pod", Namespace: nsShop, Name: podName, UID: uid, FieldPath: appField,
		},
		Reason: reason, Message: message, Count: count,
	}
}

// readyPod is replica n created at the given minute of the base hour, its container running 4 s and Ready 9 s later.
func readyPod(n int, uid types.UID, minute int, ready bool) *corev1.Pod {
	pod := onNode(webPod(n, nginx127, one), nodeA, uid)
	created := at(base, minute)
	pod.CreationTimestamp = metav1.Time{Time: created}
	started := metav1.Time{Time: created.Add(startMillis * time.Millisecond)}
	pod.Status.ContainerStatuses[none].State.Running = &corev1.ContainerStateRunning{StartedAt: started}
	if ready {
		pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue,
			LastTransitionTime: metav1.Time{Time: created.Add(readyMillis * time.Millisecond)}}}
	}
	return pod
}

func (e *env) add(t *testing.T, objects ...runtime.Object) {
	t.Helper()
	for _, o := range objects {
		if err := e.kube.Tracker().Add(o); err != nil {
			t.Fatal(err)
		}
	}
}

func (e *env) update(t *testing.T, o runtime.Object, resource string) {
	t.Helper()
	if err := e.kube.Tracker().Update(corev1.SchemeGroupVersion.WithResource(resource), o, nsShop); err != nil {
		t.Fatal(err)
	}
}

func TestEventsAddPullsAndProbeFailuresOnce(t *testing.T) {
	pod := readyPod(one, uidOne, none, true)
	probes := event("probe", unhealthyReason, pod.Name, uidOne, three, "Readiness probe failed")
	e := newEnv(t, pod, probes, event("old-pull", pulledReason, pod.Name, uidOne, one, pulledMessage))
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	probes.Count = five
	e.update(t, probes, events)
	series := event("series", unhealthyReason, pod.Name, uidOne, one, "Liveness probe failed")
	series.Series = &corev1.EventSeries{Count: two}
	e.add(t,
		event("pull", pulledReason, pod.Name, uidOne, one, pulledMessage),
		event("present", pulledReason, pod.Name, uidOne, one, presentMessage),
		event("slow", pulledReason, pod.Name, uidOne, one, slowMessage),
		event("huge", pulledReason, pod.Name, uidOne, one, hugeMessage),
		event("sizeless", pulledReason, pod.Name, uidOne, none, sizelessMessage),
		event("other-pod", pulledReason, "web-h9-9", uidOne, one, pulledMessage),
		event("reused-name", pulledReason, pod.Name, uidTwo, one, pulledMessage),
		series,
	)
	other := event("init", pulledReason, pod.Name, uidOne, one, pulledMessage)
	other.InvolvedObject.FieldPath = "spec.initContainers{setup}"
	open := event("open", pulledReason, pod.Name, uidOne, one, pulledMessage)
	open.InvolvedObject.FieldPath = "spec.containers{app"
	node := event("node", pulledReason, pod.Name, uidOne, one, pulledMessage)
	node.InvolvedObject.Kind = "Node"
	e.add(t, other, open, node)
	s.Sample(t.Context(), at(base, sixMin))
	got, _ := e.extraHour(t, webSeries(one))
	if got.Pulls != three || got.PullP50 != pullMillis || got.ImageBytes != imageBytes || got.ProbeFailures != four {
		t.Errorf("extra = %+v, want three 2.5 s pulls, an image of 72099501 bytes and 4 probe failures", got)
	}
	s.Sample(t.Context(), at(base, twelve))
	if again, _ := e.extraHour(t, webSeries(one)); again.Pulls != three || again.ProbeFailures != four {
		t.Errorf("extra = %+v, want nothing counted twice", again)
	}
}

func TestEventsArePagedAndAFailedListKeepsWhatWasCounted(t *testing.T) {
	pod := readyPod(one, uidOne, none, true)
	e := newEnv(t, pod)
	failUnhealthy := false
	e.kube.PrependReactor(list, events, func(action k8stesting.Action) (bool, runtime.Object, error) {
		restrictions := action.(k8stesting.ListAction).GetListRestrictions()
		if strings.Contains(restrictions.Fields.String(), unhealthyReason) {
			if failUnhealthy {
				return true, nil, errInjected
			}
			return true, &corev1.EventList{}, nil
		}
		page := &corev1.EventList{ListMeta: metav1.ListMeta{Continue: nextPage}}
		if action.(k8stesting.ListActionImpl).ListOptions.Continue == nextPage {
			page = &corev1.EventList{Items: []corev1.Event{*event("pull", pulledReason, pod.Name, uidOne, one, pulledMessage)}}
		}
		return true, page, nil
	})
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	failUnhealthy = true
	s.Sample(t.Context(), at(base, sixMin))
	if e.log.warned(notRead) != one {
		t.Errorf(wantFailedList, e.log.warns)
	}
	failUnhealthy = false
	s.Sample(t.Context(), at(base, twelve))
	if got, _ := e.extraHour(t, webSeries(one)); got.Pulls != none {
		t.Errorf("extra = %+v, want the pull the first index saw counted never", got)
	}
}

func TestAFailedEventListIsWarned(t *testing.T) {
	pod := readyPod(one, uidOne, none, true)
	e := newEnv(t, pod, event("pull", pulledReason, pod.Name, uidOne, one, pulledMessage))
	e.failList(events)
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	if e.log.warned("usage events not read: list Pulled events: injected") != one {
		t.Errorf(wantFailedList, e.log.warns)
	}
}

func TestNewPodsAreTimedOnceReady(t *testing.T) {
	e := newEnv(t, readyPod(one, uidOne, none, true))
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	restarted := readyPod(three, uidThree, one, true)
	restarted.Status.ContainerStatuses[none].RestartCount = one
	// A clock skewed between the API server and the node gives a start before the creation: it is not a timing.
	skewed := readyPod(four, "uid-4", one, true)
	skewed.CreationTimestamp = metav1.Time{Time: at(base, two)}
	e.add(t, readyPod(two, uidTwo, one, false), restarted, skewed)
	s.Sample(t.Context(), at(base, sixMin))
	if got, _ := e.extraHour(t, webSeries(one)); got.Starts != none {
		t.Errorf("extra = %+v, want no start before the pod is Ready", got)
	}
	e.update(t, readyPod(two, uidTwo, one, true), pods)
	s.Sample(t.Context(), at(base, twelve))
	got, _ := e.extraHour(t, webSeries(one))
	if got.Starts != one || got.StartP50 != startMillis || got.StartP95 != startMillis || got.ReadyP50 != readyMillis ||
		got.ReadyP95 != readyMillis {
		t.Errorf("extra = %+v, want one start of 4 s, Ready after 9 s", got)
	}
}

func TestStalledRolloutsAreFlagged(t *testing.T) {
	stalled := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: nsShop, Name: web},
		Status: appsv1.DeploymentStatus{Conditions: []appsv1.DeploymentCondition{
			{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue},
			{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: "ProgressDeadlineExceeded"},
		}},
	}
	e := newEnv(t, readyPod(one, uidOne, none, true), stalled, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: nsShop, Name: api}})
	e.sampler().Sample(t.Context(), at(base, none))
	if b := e.baseHour(t, webSeries(one)); b.Flags&stalledFlag == none {
		t.Errorf("flags = %d, want the stalled mark", b.Flags)
	}
}

func TestAFailedDeploymentListKeepsTheIndex(t *testing.T) {
	e := newEnv(t, readyPod(one, uidOne, none, true))
	e.failList(deployments)
	e.sampler().Sample(t.Context(), at(base, none))
	if e.log.warned(notIndexed) != one {
		t.Errorf(wantFailedList, e.log.warns)
	}
	if _, ok := e.extraHour(t, webSeries(one)); ok {
		t.Error("an hour was written without an index")
	}
}
