package recorder

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/telark/telark/internal/api/logger"
	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

func New(opts Options) *Recorder {
	return &Recorder{
		opts: opts, streams: map[kinformers.Stream]*stream{}, ready: make(chan struct{}, readySlot),
		lost: loss{streams: map[kinformers.Stream]opening{}}, closed: map[string]time.Time{}, policies: map[string]releases.Policy{},
		keys: installed{hash: []byte(releases.NewKey())},
	}
}

// SetKeys installs the keys for the records to come: one under way keeps the set it began with. Without the hashing key
// no value is stored: an erase of a hidden field could not find it again.
func (r *Recorder) SetKeys(hash []byte, values *releases.Keys) {
	if hash == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys = installed{id: releases.HashKeyID(hash), hash: hash, values: values}
}

func (r *Recorder) installed() installed {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.keys
}

// SetEpoch takes what the exporter published. A lower one comes from an old Valkey file and changes nothing.
func (r *Recorder) SetEpoch(epoch uint64, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if epoch > r.epoch {
		r.epoch, r.epochSeen = epoch, when
	}
}

func (r *Recorder) Namespace(name string) *Watch { return &Watch{Recorder: r, namespace: name} }

func (w *Watch) Listed(at kinformers.Stream, items []*unstructured.Unstructured, version string, when time.Time) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if !w.stopped {
		w.Recorder.Listed(at, items, version, when)
	}
}

func (w *Watch) Stop(when time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopped = true
	w.StopNamespace(w.namespace, when)
}

func (r *Recorder) Listed(at kinformers.Stream, items []*unstructured.Unstructured, version string, when time.Time) {
	s := &stream{
		objects: make(map[string]*object, len(items)), version: version, through: when, created: r.opts.Created(at.Namespace),
	}
	keys := r.installed()
	for _, item := range items {
		s.objects[item.GetName()] = &object{last: item, print: releases.Fingerprint(keys.hash, item), keyID: keys.id}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.excludes(at.Namespace) {
		return
	}
	old := r.streams[at]
	r.streams[at] = s
	if old != nil {
		s.epoch = old.epoch
		r.open(at, releases.OpenRelist, old.through, when)
		return
	}
	r.begin(at, when)
}

// A namespace watched before was not new when it came back, unless it was created again since.
func (r *Recorder) begin(at kinformers.Stream, when time.Time) {
	created := r.streams[at].created
	if created.After(r.opts.Started) && created.After(r.closed[at.Namespace]) {
		r.open(at, releases.OpenNamespace, created, when)
		return
	}
	r.open(at, releases.OpenStart, time.Time{}, when)
}

func (r *Recorder) excludes(namespace string) bool {
	return r.scope != nil && slices.Contains(r.scope.Excluded, namespace)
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
		if when.Sub(r.epochSeen) >= releases.EpochGrace {
			s.epoch = r.epoch
		}
	}
}

func (r *Recorder) Event(at kinformers.Stream, kind watch.EventType, obj *unstructured.Unstructured, when time.Time) {
	s, known, keys := r.last(at, obj.GetName())
	if s == nil {
		return
	}
	rec, texts := r.written(kind, known, obj, keys)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.streams[at] != s {
		return
	}
	s.version, s.through = obj.GetResourceVersion(), when
	if rec == nil {
		return
	}
	if kind == watch.Deleted {
		delete(s.objects, obj.GetName())
	} else {
		s.objects[obj.GetName()] = &object{last: obj, apps: rec.Write.Apps, print: rec.Write.Fingerprint, keyID: rec.HashKeyID}
	}
	rec.At = when
	r.seal(at, *rec, keys.values, texts)
}

func (r *Recorder) last(at kinformers.Stream, name string) (*stream, *object, installed) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.streams[at]
	if s == nil {
		return nil, nil, installed{}
	}
	return s, s.objects[name], r.keys
}

// written runs without the lock, so a large object holds back its own stream alone. It is nil for a version already known.
func (r *Recorder) written(
	kind watch.EventType, known *object, obj *unstructured.Unstructured, keys installed,
) (*releases.Record, []releases.Text) {
	var prev *unstructured.Unstructured
	if known != nil && known.last.GetUID() == obj.GetUID() {
		prev = known.last
	}
	if kind != watch.Deleted && prev != nil && prev.GetResourceVersion() == obj.GetResourceVersion() {
		return nil, nil
	}
	w, texts := describe(kind, prev, obj, keys.hash, r.opts.Hiding)
	w.Apps = r.opts.Apps(obj)
	if len(w.Apps) == none && known != nil {
		w.Apps = known.apps
	}
	return &releases.Record{Kind: releases.KindWrite, HashKeyID: keys.id, Write: w}, texts
}

// Scope tells the exporter what is watched. Until the first one nothing is recorded: which namespaces are excluded is not known.
func (r *Recorder) Scope(scope releases.Scope, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	first := r.scope == nil
	if !first && reflect.DeepEqual(*r.scope, scope) {
		return
	}
	r.scope = &scope
	r.announce(when)
	for _, at := range r.sorted() {
		switch {
		case r.excludes(at.Namespace) && first:
			delete(r.streams, at)
		case r.excludes(at.Namespace):
			r.end(at, when)
		case first:
			r.begin(at, when)
		default:
		}
	}
}

func (r *Recorder) announce(when time.Time) {
	r.put(kinformers.Stream{}, releases.Record{Kind: releases.KindScope, At: when, Scope: r.scope})
	for _, name := range slices.Sorted(maps.Keys(r.policies)) {
		state := r.policies[name]
		r.put(kinformers.Stream{}, releases.Record{Kind: releases.KindPolicy, At: when, Policy: &state})
	}
}

func (r *Recorder) Policy(state releases.Policy, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.policies[state.Name] = state
	r.put(kinformers.Stream{}, releases.Record{Kind: releases.KindPolicy, At: when, Policy: &state})
}

func (r *Recorder) StopNamespace(namespace string, when time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, at := range r.sorted() {
		if at.Namespace == namespace {
			r.end(at, when)
		}
	}
}

func (r *Recorder) end(at kinformers.Stream, when time.Time) {
	r.put(at, releases.Record{Kind: releases.KindClose, At: when, Since: r.streams[at].through})
	r.closed[at.Namespace] = when
	delete(r.streams, at)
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
		o := s.objects[name]
		if o.keyID != r.keys.id {
			o.print, o.keyID = releases.Fingerprint(r.keys.hash, o.last), r.keys.id
		}
		objects = append(objects, releases.Object{
			Name: name, UID: string(o.last.GetUID()), Version: o.last.GetResourceVersion(),
			Terminating: o.last.GetDeletionTimestamp() != nil, Fingerprint: o.print,
		})
	}
	rec := releases.Record{Kind: releases.KindOpen, HashKeyID: r.keys.id, At: when, Since: since, Reason: reason}
	for len(objects) > releases.BaselineChunk {
		part := rec
		part.Objects = objects[:releases.BaselineChunk]
		objects = objects[releases.BaselineChunk:]
		r.put(at, part)
	}
	rec.Objects, rec.Last = objects, true
	r.put(at, rec)
}

func (r *Recorder) put(at kinformers.Stream, rec releases.Record) { r.seal(at, rec, nil, nil) }

// seal numbers every record, also one there is no room for: the hole in the numbers is what shows the loss.
func (r *Recorder) seal(at kinformers.Stream, rec releases.Record, keys *releases.Keys, texts []releases.Text) {
	if r.scope == nil {
		return
	}
	r.seq++
	rec.Producer, rec.Seq = r.opts.Producer, r.seq
	rec.Group, rec.Resource, rec.Namespace = at.Resource.Group, at.Resource.Resource, at.Namespace
	if s := r.streams[at]; s != nil {
		rec.Epoch = s.epoch
	}
	releases.Sealing{Keys: keys, Off: r.opts.ValuesOff}.Seal(&rec, texts)
	entry, err := releases.Encode(r.opts.SigningKey, rec)
	if errors.Is(err, releases.ErrTooLarge) {
		logger.NewCustomLogger(logPrefix).Error(fmt.Sprintf(logRefused, rec.Kind, rec.Resource, rec.Namespace, err))
		// A lost write comes back as a new start of its stream. Any other record would come back as it is, without end.
		if rec.Kind != releases.KindWrite {
			return
		}
	}
	if err != nil || r.bytes+len(entry) > releases.MaxQueueBytes {
		r.drop(at, &rec)
		return
	}
	r.queue = append(r.queue, entry)
	r.bytes += len(entry)
	select {
	case r.ready <- struct{}{}:
	default:
	}
}

// drop keeps the first thing each stream lost: an open record that got lost still has its own reason and start to tell.
func (r *Recorder) drop(at kinformers.Stream, rec *releases.Record) {
	if r.lost.count == none {
		r.lost.since = rec.At
	}
	r.lost.count++
	if _, hit := r.lost.streams[at]; hit || at.Resource.Resource == noResource {
		return
	}
	o := opening{reason: releases.OpenLost, since: rec.At}
	if rec.Kind == releases.KindOpen {
		o = opening{reason: rec.Reason, since: rec.Since}
	}
	r.lost.streams[at] = o
}

// Run delivers the queue until ctx ends; a failed send is tried again, so only a full queue loses records.
func (r *Recorder) Run(ctx context.Context, to Sender) {
	progress := time.NewTicker(releases.ProgressInterval)
	defer progress.Stop()
	retry := time.NewTicker(retryDelay)
	defer retry.Stop()
	r.readEpoch(ctx, to)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-progress.C:
			r.readEpoch(ctx, to)
			r.Progress(now)
		case <-retry.C:
		case <-r.ready:
		}
		r.Flush(ctx, to)
	}
}

// Without a readable epoch the last one stays: a low one makes an erase take too much, never too little.
func (r *Recorder) readEpoch(ctx context.Context, from Sender) {
	entry, err := from.Epoch(ctx)
	if err != nil {
		return
	}
	if epoch, err := releases.DecodeEpoch(r.opts.SigningKey, entry); err == nil {
		r.SetEpoch(epoch, time.Now())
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

// head is limited in bytes too: a batch too large for the client's timeout would be repeated forever.
func (r *Recorder) head() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	count, size := none, none
	for _, entry := range r.queue[:min(len(r.queue), sendBatch)] {
		size += len(entry)
		if count > none && size > sendBytes {
			break
		}
		count++
	}
	return slices.Clone(r.queue[:count])
}

// Once there is room again, the loss is told and each stream it hit starts over from what is known now, one after the
// other as room allows: all at once they could fill the queue and be lost again.
func (r *Recorder) sent(batch []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, entry := range batch {
		r.bytes -= len(entry)
	}
	r.queue = slices.Delete(r.queue, none, len(batch))
	if !r.roomy() {
		return
	}
	now := time.Now()
	if lost := r.lost.count; lost > none {
		r.lost.count = none
		r.put(kinformers.Stream{}, releases.Record{Kind: releases.KindLoss, At: now, Since: r.lost.since, Lost: lost})
		r.announce(now)
	}
	for _, at := range slices.SortedFunc(maps.Keys(r.lost.streams), compare) {
		if !r.roomy() {
			return
		}
		o := r.lost.streams[at]
		delete(r.lost.streams, at)
		if r.streams[at] == nil {
			r.put(at, releases.Record{Kind: releases.KindClose, At: r.closed[at.Namespace], Since: o.since})
			continue
		}
		r.open(at, o.reason, o.since, now)
	}
}

func (r *Recorder) roomy() bool { return r.bytes <= releases.MaxQueueBytes/recoverShare }
