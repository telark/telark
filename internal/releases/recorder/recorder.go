package recorder

import (
	"context"
	"maps"
	"slices"
	"time"

	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

func New(opts Options) *Recorder {
	return &Recorder{
		opts: opts, streams: map[kinformers.Stream]*stream{}, ready: make(chan struct{}, readySlot),
		lost: loss{streams: map[kinformers.Stream]struct{}{}},
	}
}

func (r *Recorder) Listed(at kinformers.Stream, items []*unstructured.Unstructured, version string, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.streams[at]
	s := &stream{objects: make(map[string]*object, len(items)), version: version, through: when}
	for _, item := range items {
		s.objects[item.GetName()] = &object{last: item, apps: r.opts.Apps(at.Namespace, item)}
	}
	r.streams[at] = s
	if old != nil {
		r.open(at, releases.OpenRelist, old.through, when)
		return
	}
	if created := r.opts.Created(at.Namespace); created.After(r.opts.Started) {
		r.open(at, releases.OpenNamespace, created, when)
		return
	}
	r.open(at, releases.OpenStart, time.Time{}, when)
}

func (r *Recorder) Resumed(at kinformers.Stream, version string, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.streams[at]; s != nil && s.version != version {
		since := s.through
		s.version = version
		r.open(at, releases.OpenJump, since, when)
	}
}

func (r *Recorder) Bookmark(at kinformers.Stream, version string, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.streams[at]; s != nil {
		s.version, s.through = version, when
	}
}

func (r *Recorder) Event(at kinformers.Stream, kind watch.EventType, obj *unstructured.Unstructured, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.streams[at]
	if s == nil {
		return
	}
	s.version, s.through = obj.GetResourceVersion(), when
	known := s.objects[obj.GetName()]
	if known != nil && known.last.GetUID() == obj.GetUID() && known.last.GetResourceVersion() == obj.GetResourceVersion() {
		return
	}
	apps := r.opts.Apps(at.Namespace, obj)
	if len(apps) == none && known != nil {
		apps = known.apps
	}
	var prev *unstructured.Unstructured
	if known != nil && known.last.GetUID() == obj.GetUID() {
		prev = known.last
	}
	if kind == watch.Deleted {
		delete(s.objects, obj.GetName())
	} else {
		s.objects[obj.GetName()] = &object{last: obj, apps: apps}
	}
	w, values := describe(kind, prev, obj, r.opts.FingerprintKey)
	w.Apps = apps
	r.put(at, releases.Record{Kind: releases.KindWrite, At: when, Write: w, Values: values})
}

// Scope tells the exporter what is watched, so it does not look for writes nobody could have seen.
func (r *Recorder) Scope(scope releases.Scope, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.put(kinformers.Stream{}, releases.Record{Kind: releases.KindScope, At: when, Scope: &scope})
}

func (r *Recorder) Policy(state releases.Policy, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.put(kinformers.Stream{}, releases.Record{Kind: releases.KindPolicy, At: when, Policy: &state})
}

func (r *Recorder) StopNamespace(namespace string, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, at := range r.sorted() {
		if at.Namespace == namespace {
			r.put(at, releases.Record{Kind: releases.KindClose, At: when, Since: r.streams[at].through})
			delete(r.streams, at)
		}
	}
}

// Progress says how far each stream that moved has got, so a quiet namespace can still settle what is pending.
func (r *Recorder) Progress(when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var moved []releases.StreamPos
	for _, at := range r.sorted() {
		s := r.streams[at]
		if !s.through.After(s.told) {
			continue
		}
		s.told = s.through
		moved = append(moved, releases.StreamPos{
			Group: at.Resource.Group, Resource: at.Resource.Resource, Namespace: at.Namespace, Through: s.through,
		})
	}
	for part := range slices.Chunk(moved, releases.ProgressChunk) {
		r.put(kinformers.Stream{}, releases.Record{Kind: releases.KindProgress, At: when, Through: part})
	}
}

func (r *Recorder) sorted() []kinformers.Stream {
	return slices.SortedFunc(maps.Keys(r.streams), compare)
}

func (r *Recorder) open(at kinformers.Stream, reason string, since, when time.Time) {
	s := r.streams[at]
	objects := make([]releases.Object, none, len(s.objects))
	for _, name := range slices.Sorted(maps.Keys(s.objects)) {
		o := s.objects[name].last
		objects = append(objects, releases.Object{
			Name: name, UID: string(o.GetUID()), Version: o.GetResourceVersion(), Terminating: o.GetDeletionTimestamp() != nil,
			Fingerprint: releases.Fingerprint(r.opts.FingerprintKey, o),
		})
	}
	rec := releases.Record{Kind: releases.KindOpen, At: when, Since: since, Reason: reason}
	for len(objects) > releases.BaselineChunk {
		part := rec
		part.Objects = objects[:releases.BaselineChunk]
		objects = objects[releases.BaselineChunk:]
		r.put(at, part)
	}
	rec.Objects, rec.Last = objects, true
	r.put(at, rec)
}

// put numbers every record, also one there is no room for: the hole in the numbers is what shows the loss.
func (r *Recorder) put(at kinformers.Stream, rec releases.Record) {
	r.seq++
	rec.Producer, rec.Seq = r.opts.Producer, r.seq
	rec.Group, rec.Resource, rec.Namespace = at.Resource.Group, at.Resource.Resource, at.Namespace
	entry, err := releases.Encode(r.opts.SigningKey, rec)
	if err != nil || r.bytes+len(entry) > releases.MaxQueueBytes {
		r.drop(at, rec.At)
		return
	}
	r.queue = append(r.queue, entry)
	r.bytes += len(entry)
	select {
	case r.ready <- struct{}{}:
	default:
	}
}

func (r *Recorder) drop(at kinformers.Stream, when time.Time) {
	if r.lost.count == none {
		r.lost.since = when
	}
	r.lost.count++
	if at.Resource.Resource != noResource {
		r.lost.streams[at] = struct{}{}
	}
}

// Run delivers the queue until ctx ends; a failed send is tried again, so only a full queue loses records.
func (r *Recorder) Run(ctx context.Context, to Sender) {
	progress := time.NewTicker(releases.ProgressInterval)
	defer progress.Stop()
	retry := time.NewTicker(retryDelay)
	defer retry.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-progress.C:
			r.Progress(now)
		case <-retry.C:
		case <-r.ready:
		}
		r.Flush(ctx, to)
	}
}

func (r *Recorder) Flush(ctx context.Context, to Sender) {
	for ctx.Err() == nil {
		batch := r.head()
		if len(batch) == none || to.Send(ctx, batch) != nil {
			return
		}
		r.sent(batch)
	}
}

func (r *Recorder) head() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.queue[:min(len(r.queue), sendBatch)])
}

// Once there is room again, the loss is told and each stream it hit starts over from what is known now.
func (r *Recorder) sent(batch []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, entry := range batch {
		r.bytes -= len(entry)
	}
	r.queue = slices.Delete(r.queue, none, len(batch))
	if r.lost.count == none || r.bytes > releases.MaxQueueBytes/recoverShare {
		return
	}
	gone := r.lost
	r.lost = loss{streams: map[kinformers.Stream]struct{}{}}
	now := time.Now()
	r.put(kinformers.Stream{}, releases.Record{Kind: releases.KindLoss, At: now, Since: gone.since, Lost: gone.count})
	for _, at := range r.sorted() {
		if _, hit := gone.streams[at]; hit {
			r.open(at, releases.OpenLost, gone.since, now)
		}
	}
}
