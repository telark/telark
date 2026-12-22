package informers

import (
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
)

// Observer sees what an informer's client delivers, in order and before any cache or handler drops it.
// Calls for one resource and namespace never overlap; the objects are shared and must not be changed.
type Observer interface {
	Listed(at Stream, items []*unstructured.Unstructured, version string, when time.Time)
	Resumed(at Stream, version string, when time.Time)
	Event(at Stream, kind watch.EventType, obj *unstructured.Unstructured, when time.Time)
	Bookmark(at Stream, version string, when time.Time)
}

type Stream struct {
	Resource  schema.GroupVersionResource
	Namespace string
}

type recordingClient struct {
	dynamic.Interface

	observer Observer
	mu       sync.Mutex
	feeds    map[Stream]*feed
}

type recordingResource struct {
	dynamic.NamespaceableResourceInterface

	client *recordingClient
	gvr    schema.GroupVersionResource
}

type recordingNamespace struct {
	dynamic.ResourceInterface

	feed *feed
}

// feed keeps one stream's calls in order: a new list or watch waits until the last watch has reported its final event.
type feed struct {
	observer Observer
	at       Stream
	mu       sync.Mutex
	last     chan struct{}
	pages    []*unstructured.Unstructured
}

type recordedWatch struct {
	source watch.Interface
	out    chan watch.Event
	done   chan struct{}
	ended  chan struct{}
	once   sync.Once
	feed   *feed
	// initial collects a streamed list until its closing bookmark; nil once the watch follows live changes.
	initial map[string]*unstructured.Unstructured
}
