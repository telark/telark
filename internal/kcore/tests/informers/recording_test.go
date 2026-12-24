package informers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	kinformers "github.com/telark/telark/internal/kcore/informers"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	clienttesting "k8s.io/client-go/testing"
	"k8s.io/client-go/util/watchlist"
)

const namespace = "shop"

var deployments = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}

// notes writes down every call, and notices two that overlap.
type notes struct {
	mu    sync.Mutex
	lines []string
}

func (n *notes) addf(format string, args ...any) {
	if !n.mu.TryLock() {
		panic("two calls for one stream overlap")
	}
	defer n.mu.Unlock()
	n.lines = append(n.lines, fmt.Sprintf(format, args...))
}

func (n *notes) take() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := n.lines
	n.lines = nil
	return out
}

func (n *notes) Listed(_ kinformers.Stream, items []*unstructured.Unstructured, version string, _ time.Time) {
	names := make([]string, none, len(items))
	for _, item := range items {
		names = append(names, item.GetName()+"@"+item.GetResourceVersion())
	}
	slices.Sort(names)
	n.addf("list %v at %s", names, version)
}

func (n *notes) Resumed(_ kinformers.Stream, version string, _ time.Time) {
	n.addf("resume %s", version)
}

func (n *notes) Event(at kinformers.Stream, kind watch.EventType, obj *unstructured.Unstructured, _ time.Time) {
	n.addf("%s %s/%s %s@%s", kind, at.Namespace, at.Resource.Resource, obj.GetName(), obj.GetResourceVersion())
}

func (n *notes) Bookmark(_ kinformers.Stream, version string, _ time.Time) {
	n.addf("bookmark %s", version)
}

func deployment(name, version string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": name, "namespace": namespace, "resourceVersion": version},
	}}
}

func listOf(version, next string, items ...*unstructured.Unstructured) *unstructured.UnstructuredList {
	list := &unstructured.UnstructuredList{Object: map[string]any{"apiVersion": "apps/v1", "kind": "DeploymentList"}}
	list.SetResourceVersion(version)
	list.SetContinue(next)
	for _, item := range items {
		list.Items = append(list.Items, *item)
	}
	return list
}

// server answers lists and watches from what a test queued; an empty queue of lists is a refusal.
type server struct {
	*dynamicfake.FakeDynamicClient

	mu      sync.Mutex
	lists   []*unstructured.UnstructuredList
	watches chan *watch.FakeWatcher
}

func newServer(lists ...*unstructured.UnstructuredList) *server {
	s := &server{
		FakeDynamicClient: dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
			map[schema.GroupVersionResource]string{deployments: "DeploymentList"}),
		lists: lists, watches: make(chan *watch.FakeWatcher, ten),
	}
	s.PrependReactor("list", anything, func(clienttesting.Action) (bool, runtime.Object, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.lists) == 0 {
			return true, nil, errors.New("no list")
		}
		next := s.lists[0]
		s.lists = s.lists[1:]
		return true, next, nil
	})
	s.PrependWatchReactor(anything, func(clienttesting.Action) (bool, watch.Interface, error) {
		w := watch.NewFake()
		s.watches <- w
		return true, w, nil
	})
	return s
}

func (s *server) offer(list *unstructured.UnstructuredList) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lists = append(s.lists, list)
}

func recorded(client dynamic.Interface) (dynamic.ResourceInterface, *notes) {
	n := &notes{}
	return kinformers.Recording(client, n).Resource(deployments).Namespace(namespace), n
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func bookmark(version string, final bool) *unstructured.Unstructured {
	b := deployment("", version)
	if final {
		b.SetAnnotations(map[string]string{metav1.InitialEventsAnnotationKey: "true"})
	}
	return b
}

// One informer through list, live events, a closed watch, an expired version and its end: it misses nothing the
// server sent, and the observer hears the same in the same order. The bubble fails on a goroutine left behind.
func TestInformerIsHeardThroughResumeAndRelist(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newServer(listOf("5", "", deployment("a", "3")))
		n := &notes{}
		factory := kinformers.NewNamespacedInformerFactory(kinformers.Recording(s, n), 0, namespace)
		store := factory.ForResource(deployments).Informer().GetStore()
		ctx, cancel := context.WithCancel(t.Context())
		factory.Start(ctx.Done())
		first := <-s.watches
		first.Add(deployment("b", "6"))
		first.Action(watch.Bookmark, bookmark("8", false))
		synctest.Wait()
		same(t, "first watch", n.take(), "list [a@3] at 5", "resume 5", "ADDED shop/deployments b@6", "bookmark 8")

		first.Stop()
		second := <-s.watches
		second.Modify(deployment("a", "9"))
		second.Delete(deployment("b", "10"))
		synctest.Wait()
		same(t, "resumed watch", n.take(), "resume 8", "MODIFIED shop/deployments a@9", "DELETED shop/deployments b@10")

		s.offer(listOf("20", "", deployment("c", "15")))
		second.Error(&k8serrors.NewResourceExpired("too old").ErrStatus)
		<-s.watches
		synctest.Wait()
		same(t, "after 410", n.take(), "list [c@15] at 20", "resume 20")
		if keys := store.ListKeys(); !slices.Equal(keys, []string{"shop/c"}) {
			t.Errorf("informer holds %v", keys)
		}
		cancel()
		factory.Shutdown()
		same(t, "after the end", n.take())
	})
}

func TestPagesCountAsOneList(t *testing.T) {
	client, n := recorded(newServer(
		listOf("5", more, deployment("stale", "1")),
		listOf("7", more, deployment("a", "1")),
		listOf("7", "", deployment("b", "2")),
	))
	for i, next := range []string{"", "", more} {
		if _, err := client.List(t.Context(), metav1.ListOptions{Continue: next}); err != nil {
			t.Fatal(err)
		}
		if i < two {
			same(t, "unfinished list", n.take())
		}
	}
	same(t, "list", n.take(), "list [a@1 b@2] at 7")
	if _, err := client.List(t.Context(), metav1.ListOptions{}); err == nil {
		t.Error("the server's refusal was swallowed")
	}
	same(t, "refused list", n.take())
}

// A streamed list is one list, up to its closing bookmark; one that breaks off before it is none.
func TestStreamedList(t *testing.T) {
	yes := true
	for _, tc := range []struct {
		name   string
		final  bool
		events int
		want   []string
	}{
		{"complete", true, seven, []string{"list [a@4] at 6", "MODIFIED shop/deployments a@7"}},
		{"broken off", false, five, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newServer()
			client, n := recorded(s)
			w, err := client.Watch(t.Context(), metav1.ListOptions{SendInitialEvents: &yes})
			if err != nil {
				t.Fatal(err)
			}
			source := <-s.watches
			go func() {
				source.Add(deployment("a", "1"))
				source.Add(deployment("b", "2"))
				source.Modify(deployment("a", "4"))
				source.Delete(deployment("b", "5"))
				source.Action(watch.Bookmark, bookmark("5", false))
				if tc.final {
					source.Action(watch.Bookmark, bookmark("6", true))
					source.Modify(deployment("a", "7"))
				}
				source.Stop()
			}()
			count := 0
			for range w.ResultChan() {
				count++
			}
			if count != tc.events {
				t.Errorf("the informer got %d events, want %d", count, tc.events)
			}
			w.Stop()
			same(t, "heard", n.take(), tc.want...)
		})
	}
}

func TestOnlyWhatTheInformerTookIsHeard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newServer()
		client, n := recorded(s)
		w, err := client.Watch(t.Context(), metav1.ListOptions{ResourceVersion: "5"})
		if err != nil {
			t.Fatal(err)
		}
		source := <-s.watches
		source.Add(deployment("a", "6"))
		synctest.Wait()
		w.Stop()
		w.Stop()
		if _, open := <-w.ResultChan(); open {
			t.Error("a stopped watch still delivers")
		}
		same(t, "heard", n.take(), "resume 5")
	})
}

// Neither a new list nor a new watch overtakes the last watch, but a caller that gives up is not held.
func TestListWaitsForTheLastWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newServer(listOf("9", ""))
		client, n := recorded(s)
		w, err := client.Watch(t.Context(), metav1.ListOptions{ResourceVersion: "5"})
		if err != nil {
			t.Fatal(err)
		}
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := client.Watch(gone, metav1.ListOptions{ResourceVersion: "5"}); err != nil {
			t.Fatal(err)
		}
		_ = n.take()
		done := make(chan error)
		go func() {
			_, err := client.List(t.Context(), metav1.ListOptions{})
			done <- err
		}()
		synctest.Wait()
		same(t, "while the watch runs", n.take())
		w.Stop()
		(<-s.watches).Stop()
		(<-s.watches).Stop()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		same(t, "after it", n.take(), "list [] at 9")
	})
}

func TestUnusualAnswersAreForwarded(t *testing.T) {
	s := newServer()
	client, n := recorded(s)
	w, err := client.Watch(t.Context(), metav1.ListOptions{ResourceVersion: "5"})
	if err != nil {
		t.Fatal(err)
	}
	source := <-s.watches
	go func() {
		source.Add(&metav1.Status{})
		source.Action(watch.Bookmark, &metav1.Status{})
		source.Error(&metav1.Status{})
		source.Stop()
	}()
	count := none
	for range w.ResultChan() {
		count++
	}
	if count != three {
		t.Errorf("the informer got %d events, want 3", count)
	}
	same(t, "heard", n.take(), "resume 5")

	broken := newServer()
	broken.PrependWatchReactor(anything, func(clienttesting.Action) (bool, watch.Interface, error) {
		return true, nil, errors.New("refused")
	})
	client, n = recorded(broken)
	if _, err := client.Watch(t.Context(), metav1.ListOptions{}); err == nil {
		t.Error("the server's refusal was swallowed")
	}
	same(t, "refused watch", n.take())
}

func TestStreamedListsStayTheClientsChoice(t *testing.T) {
	fake := newServer()
	if !watchlist.DoesClientNotSupportWatchListSemantics(kinformers.Recording(fake, &notes{})) {
		t.Error("a client without streamed lists is said to have them")
	}
	live, err := dynamic.NewForConfig(&rest.Config{Host: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	if watchlist.DoesClientNotSupportWatchListSemantics(kinformers.Recording(live, &notes{})) {
		t.Error("a client with streamed lists is said to lack them")
	}
}
