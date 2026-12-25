package informers

import (
	"context"
	"time"

	"github.com/telark/telark/internal/kcore/constants"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/util/watchlist"
)

const (
	noVersion     = ""
	bookmarkFinal = "true"
)

// Recording returns a client that behaves as the one given and reports every list and watch event to the observer.
func Recording(client dynamic.Interface, observer Observer) dynamic.Interface {
	return &recordingClient{Interface: client, observer: observer, feeds: map[Stream]*feed{}}
}

func (c *recordingClient) IsWatchListSemanticsUnSupported() bool {
	return watchlist.DoesClientNotSupportWatchListSemantics(c.Interface)
}

func (c *recordingClient) Resource(gvr schema.GroupVersionResource) dynamic.NamespaceableResourceInterface {
	return &recordingResource{NamespaceableResourceInterface: c.Interface.Resource(gvr), client: c, gvr: gvr}
}

func (r *recordingResource) Namespace(ns string) dynamic.ResourceInterface {
	return &recordingNamespace{
		ResourceInterface: r.NamespaceableResourceInterface.Namespace(ns),
		feed:              r.client.feedFor(Stream{Resource: r.gvr, Namespace: ns}),
	}
}

func (c *recordingClient) feedFor(at Stream) *feed {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, ok := c.feeds[at]
	if !ok {
		f = &feed{observer: c.observer, at: at}
		c.feeds[at] = f
	}
	return f
}

func (n *recordingNamespace) List(ctx context.Context, opts metav1.ListOptions) (*unstructured.UnstructuredList, error) {
	list, err := n.ResourceInterface.List(ctx, opts)
	if err != nil {
		return nil, err
	}
	n.feed.settle(ctx)
	n.feed.listed(opts, list, time.Now())
	return list, nil
}

func (n *recordingNamespace) Watch(ctx context.Context, opts metav1.ListOptions) (watch.Interface, error) {
	n.feed.settle(ctx)
	source, err := n.ResourceInterface.Watch(ctx, opts)
	if err != nil {
		return nil, err
	}
	w := &recordedWatch{
		source: source, feed: n.feed,
		out: make(chan watch.Event), done: make(chan struct{}), ended: make(chan struct{}),
	}
	if opts.SendInitialEvents != nil && *opts.SendInitialEvents {
		w.initial = map[string]*unstructured.Unstructured{}
	}
	n.feed.follow(w.ended, w.initial == nil, opts.ResourceVersion)
	go w.run()
	return w, nil
}

// A paged list counts once its last page is in; one that starts over drops the pages before it.
func (f *feed) listed(opts metav1.ListOptions, list *unstructured.UnstructuredList, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if opts.Continue == noVersion {
		f.pages = nil
	}
	for i := range list.Items {
		f.pages = append(f.pages, &list.Items[i])
	}
	if list.GetContinue() != noVersion {
		return
	}
	f.observer.Listed(f.at, f.pages, list.GetResourceVersion(), now)
	f.pages = nil
}

func (f *feed) settle(ctx context.Context) {
	f.mu.Lock()
	last := f.last
	f.mu.Unlock()
	if last == nil {
		return
	}
	select {
	case <-last:
	case <-ctx.Done():
	}
}

func (f *feed) follow(ended chan struct{}, resumed bool, version string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last = ended
	if resumed {
		f.observer.Resumed(f.at, version, time.Now())
	}
}

func (w *recordedWatch) Stop() {
	w.once.Do(func() {
		close(w.done)
		w.source.Stop()
	})
}

func (w *recordedWatch) ResultChan() <-chan watch.Event { return w.out }

func (w *recordedWatch) run() {
	defer close(w.ended)
	defer close(w.out)
	for w.next() {
		continue
	}
}

// Only what the informer took is reported: it resumes from there, so an event it never took comes again.
func (w *recordedWatch) next() bool {
	select {
	case <-w.done:
		return false
	case ev, open := <-w.source.ResultChan():
		if !open {
			return false
		}
		now := time.Now()
		select {
		case <-w.done:
			return false
		case w.out <- ev:
			w.report(ev, now)
			return true
		}
	}
}

func (w *recordedWatch) report(ev watch.Event, now time.Time) {
	switch ev.Type {
	case watch.Bookmark:
		w.bookmark(ev.Object, now)
	case watch.Added, watch.Modified, watch.Deleted:
		if obj, ok := ev.Object.(*unstructured.Unstructured); ok {
			w.object(ev.Type, obj, now)
		}
	default:
	}
}

func (w *recordedWatch) object(kind watch.EventType, obj *unstructured.Unstructured, now time.Time) {
	if w.initial == nil {
		w.feed.observer.Event(w.feed.at, kind, obj, now)
		return
	}
	if kind == watch.Deleted {
		delete(w.initial, obj.GetName())
		return
	}
	w.initial[obj.GetName()] = obj
}

func (w *recordedWatch) bookmark(obj runtime.Object, now time.Time) {
	m, err := meta.Accessor(obj)
	if err != nil {
		return
	}
	if w.initial == nil {
		w.feed.observer.Bookmark(w.feed.at, m.GetResourceVersion(), now)
		return
	}
	if m.GetAnnotations()[metav1.InitialEventsAnnotationKey] != bookmarkFinal {
		return
	}
	items := make([]*unstructured.Unstructured, constants.EmptySliceLength, len(w.initial))
	for _, item := range w.initial {
		items = append(items, item)
	}
	w.initial = nil
	w.feed.observer.Listed(w.feed.at, items, m.GetResourceVersion(), now)
}
