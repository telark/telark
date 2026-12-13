package images_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/telark/telark/internal/kcore/images"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	migrate   = "migrate"
	appName   = "app"
	sidecar   = "sidecar"
	pending   = "pending"
	oomKilled = "OOMKilled"
	restarts  = 3
	pageSize  = 2
	onePod    = 1
	first     = 0
	second    = 1
)

func terminated(reason string) corev1.ContainerState {
	return corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: reason}}
}

func TestObservePod(t *testing.T) {
	pod := &corev1.Pod{
		Spec: corev1.PodSpec{
			InitContainers: []corev1.Container{{Name: migrate, Image: "migrate:1"}},
			Containers: []corev1.Container{
				{Name: appName, Image: "app:1"}, {Name: sidecar, Image: "proxy:2"}, {Name: pending, Image: "late:1"},
			},
			EphemeralContainers: []corev1.EphemeralContainer{
				{EphemeralContainerCommon: corev1.EphemeralContainerCommon{Name: "debug", Image: "busybox"}},
			},
		},
		Status: corev1.PodStatus{
			InitContainerStatuses: []corev1.ContainerStatus{{Name: migrate, ImageID: "docker://" + digestA}},
			ContainerStatuses: []corev1.ContainerStatus{
				{Name: sidecar, ImageID: "proxy@" + digestB, RestartCount: restarts, LastTerminationState: terminated(oomKilled)},
				{Name: appName, ImageID: "docker-pullable://app@" + digestA, State: terminated(oomKilled)},
				{Name: pending, State: terminated("Error")},
			},
			EphemeralContainerStatuses: []corev1.ContainerStatus{{Name: "debug", ImageID: "busybox@" + digestA}},
		},
	}
	want := []images.Observation{
		{Container: migrate, Init: true, Image: "migrate:1", ID: images.ImageID{Digest: digestA, Local: true}, Resolved: true},
		{Container: appName, Image: "app:1", ID: images.ImageID{Digest: digestA}, Resolved: true, OOMKilled: true},
		{Container: sidecar, Image: "proxy:2", ID: images.ImageID{Digest: digestB}, Resolved: true, Restarts: restarts, OOMKilled: true},
		{Container: pending, Image: "late:1"},
	}
	if got := images.ObservePod(pod); !reflect.DeepEqual(got, want) {
		t.Errorf("ObservePod = %+v\nwant %+v", got, want)
	}
	unstarted := &corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "new", Image: "new:1"}}}}
	if got := images.ObservePod(unstarted); !reflect.DeepEqual(got, []images.Observation{{Container: "new", Image: "new:1"}}) {
		t.Errorf("a container without a status = %+v, want it unresolved", got)
	}
}

// The fake clientset ignores Limit and Continue, so the reactor pages by hand and records what each call asked for.
func pagedClient(pages [][]string, fail error, failAt int) (*fake.Clientset, *[]metav1.ListOptions) {
	client := fake.NewClientset()
	var seen []metav1.ListOptions
	client.PrependReactor("list", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		list, ok := action.(k8stesting.ListActionImpl)
		if !ok {
			return false, nil, nil
		}
		opts := list.ListOptions
		opts.FieldSelector = list.ListRestrictions.Fields.String()
		call := len(seen)
		seen = append(seen, opts)
		if fail != nil && call == failAt {
			return true, nil, fail
		}
		out := &corev1.PodList{}
		for _, name := range pages[call] {
			out.Items = append(out.Items, corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name}})
		}
		if call < len(pages)-onePod {
			out.Continue = "token-" + pages[call+onePod][first]
		}
		return true, out, nil
	})
	return client, &seen
}

func TestListRunningPodsFollowsContinueTokens(t *testing.T) {
	client, seen := pagedClient([][]string{{"a", "b"}, {"c", "d"}, {"e"}}, nil, first)
	var names []string
	err := images.ListRunningPods(t.Context(), client, pageSize, func(page []corev1.Pod) error {
		for i := range page {
			names = append(names, page[i].Name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"a", "b", "c", "d", "e"}) {
		t.Errorf("pods = %v, want all five in order", names)
	}
	wantTokens := []string{"", "token-c", "token-e"}
	if len(*seen) != len(wantTokens) {
		t.Fatalf("list calls = %d, want %d", len(*seen), len(wantTokens))
	}
	for i, opts := range *seen {
		if opts.Continue != wantTokens[i] || opts.Limit != pageSize || opts.FieldSelector != "status.phase=Running" {
			t.Errorf("call %d options = %+v, want continue %q, limit 2 and the Running selector", i, opts, wantTokens[i])
		}
	}
}

func TestListRunningPodsAbortsOnExpiredToken(t *testing.T) {
	gone := apierrors.NewResourceExpired("continue token expired")
	client, seen := pagedClient([][]string{{"a"}, {"b"}}, gone, second)
	pages := first
	err := images.ListRunningPods(t.Context(), client, onePod, func([]corev1.Pod) error {
		pages++
		return nil
	})
	if !apierrors.IsResourceExpired(err) || err.Error() != "list running pods: continue token expired" {
		t.Errorf("error = %v, want the wrapped 410", err)
	}
	if pages != onePod || len(*seen) != pageSize {
		t.Errorf("pages = %d, list calls = %d, want 1 page and no unpaged retry after the 410", pages, len(*seen))
	}
}

func TestListRunningPodsStopsWhenThePageIsRefused(t *testing.T) {
	client, seen := pagedClient([][]string{{"a"}, {"b"}}, nil, first)
	refused := errors.New("refused")
	err := images.ListRunningPods(t.Context(), client, onePod, func([]corev1.Pod) error { return refused })
	if !errors.Is(err, refused) || len(*seen) != onePod {
		t.Errorf("error = %v after %d calls, want the page's own error after one", err, len(*seen))
	}
}
