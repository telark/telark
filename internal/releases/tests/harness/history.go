package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
)

const (
	ledgerFiles = "segments"
	valueFiles  = "values"
	ledgerLines = ".jsonl"
	journalFile = "pairing/journal"
	entryStream = "stream"
	entryWrite  = "write"
	gapRestart  = "restart"
	gapObject   = "changed-while-not-watched"
	uintBits    = 64
	one         = 1

	// The clocks of the test and of the containers, and the way of an event to the test's own watch.
	clockSkew = 2 * time.Second
)

var errWatchEnded = errors.New("the test's own watch ended, so nobody knows what was written")

// Watch follows the namespace until the test ends. It has to start before the first write.
func (e *Env) Watch(namespace string, kinds ...schema.GroupVersionResource) *Truth {
	e.t.Helper()
	truth := &Truth{}
	for _, kind := range kinds {
		client := e.Dynamic.Resource(kind).Namespace(namespace)
		from := must(client.List(e.t.Context(), metav1.ListOptions{}))(e.t).GetResourceVersion()
		events := must(client.Watch(e.t.Context(), metav1.ListOptions{ResourceVersion: from}))(e.t)
		go truth.follow(events, kind.Resource, e.t.Context().Done())
	}
	return truth
}

func (r *Truth) follow(events watch.Interface, resource string, done <-chan struct{}) {
	for event := range events.ResultChan() {
		object, ok := event.Object.(*unstructured.Unstructured)
		if !ok {
			break
		}
		version, err := strconv.ParseUint(object.GetResourceVersion(), decimal, uintBits)
		r.mu.Lock()
		r.failed = errors.Join(r.failed, err)
		r.changes = append(r.changes, Change{
			Resource: resource, Name: object.GetName(), UID: string(object.GetUID()), Version: version, Event: string(event.Type), At: time.Now(),
		})
		r.mu.Unlock()
	}
	select {
	case <-done:
	default:
		r.mu.Lock()
		r.failed = errors.Join(r.failed, errWatchEnded)
		r.mu.Unlock()
	}
}

func (r *Truth) Changes(t testing.TB) []Change {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failed != nil {
		t.Fatal(r.failed)
	}
	return slices.Clone(r.changes)
}

// History reads the volume as it is. A line still being written is left out, so only a stopped exporter shows all.
func (x *Exporter) History(t testing.TB, namespace string) *History {
	t.Helper()
	h := &History{Entries: x.Entries(t), Frames: readLines[Frame](t, x.journal())}
	h.Entries = slices.DeleteFunc(h.Entries, func(e Entry) bool {
		return e.Record != nil && e.Record.Namespace != namespace || e.Gap != nil && e.Gap.Resource != "" && e.Gap.Namespace != namespace
	})
	return h
}

// Shows reports whether a write or a list told of the object.
func (h *History) Shows(uid string) bool {
	return slices.ContainsFunc(h.Entries, func(e Entry) bool {
		if e.Record == nil {
			return false
		}
		return e.Record.Write != nil && e.Record.Write.UID == uid ||
			slices.ContainsFunc(e.Record.Objects, func(o releases.Object) bool { return o.UID == uid })
	})
}

// Resume is where the exporter would go on after a restart.
func (x *Exporter) Resume(t testing.TB) Resume {
	t.Helper()
	frames := readLines[Frame](t, x.journal())
	if len(frames) == none {
		return Resume{}
	}
	return frames[len(frames)-one].Resume
}

func (x *Exporter) journal() string { return filepath.Join(x.Ledger, filepath.FromSlash(journalFile)) }

// Pending are the lists of the namespace not compared yet.
func (r Resume) Pending(namespace string) []Open {
	return slices.DeleteFunc(slices.Clone(r.Opens), func(o Open) bool { return o.Namespace != namespace })
}

// Watched are the producers that finished a list of the resource, in their order.
func (h *History) Watched(resource string) []string {
	var out []string
	for _, e := range h.Entries {
		if e.Type == entryStream && e.Record.Kind == releases.KindOpen && e.Record.Last && e.Record.Resource == resource {
			out = append(out, e.Record.Producer)
		}
	}
	return out
}

// Compare says where the exporter's volume and the API server differ: each write is there once, or inside a gap that is
// told, and no gap is told where nothing was missed.
func (h *History) Compare(changes []Change) []string {
	told := h.recorded()
	stops, gaps, wrong := h.gaps()
	known := map[string]bool{}
	for uid := range gaps {
		known[uid] = true
	}
	lives := map[string]bool{}
	for _, c := range changes {
		known[c.UID] = known[c.UID] || told[row(c.UID, c.Version)] > none
		lives[c.UID] = c.Event != releases.EventDeleted
	}
	for _, c := range changes {
		if problem := c.judge(told, stops[c.Resource], gaps[c.UID], known[c.UID] || lives[c.UID]); problem != "" {
			wrong = append(wrong, fmt.Sprintf("%s %s %s at version %d (%s): %s", c.Event, c.Resource, c.Name, c.Version, c.UID, problem))
		}
		delete(told, row(c.UID, c.Version))
	}
	for what := range told {
		wrong = append(wrong, "the ledger has a write the API server never made: "+what)
	}
	for _, g := range slices.Concat(slices.Collect(maps.Values(gaps))...) {
		if g.missed == none {
			wrong = append(wrong, fmt.Sprintf("nothing was missed in the gap %+v", *g.Gap))
		}
	}
	return append(wrong, h.stops(stops)...)
}

func (h *History) gaps() (stops map[string][]*Gap, gaps map[string][]*objectGap, wrong []string) {
	stops, gaps = map[string][]*Gap{}, map[string][]*objectGap{}
	for _, e := range h.Entries {
		switch {
		case e.Gap == nil:
		case e.Gap.Kind == gapRestart:
			stops[e.Gap.Resource] = append(stops[e.Gap.Resource], e.Gap)
		case e.Gap.Kind == gapObject:
			gaps[e.Gap.UID] = append(gaps[e.Gap.UID], &objectGap{Gap: e.Gap, from: version(e.Gap.From, none), to: version(e.Gap.To, math.MaxUint64)})
		default:
			wrong = append(wrong, fmt.Sprintf("entry %d is an unexpected gap: %+v", e.Seq, *e.Gap))
		}
	}
	return stops, gaps, wrong
}

func (c *Change) judge(told map[string]int, stops []*Gap, gaps []*objectGap, known bool) string {
	inside := slices.ContainsFunc(stops, func(g *Gap) bool {
		return !c.At.Before(g.Start.Add(-clockSkew)) && !c.At.After(g.End.Add(clockSkew))
	})
	times, missed := told[row(c.UID, c.Version)], false
	for _, g := range gaps {
		if c.Version > g.from && c.Version <= g.to {
			g.missed++
			missed = true
		}
	}
	switch {
	case times > one:
		return fmt.Sprintf("recorded %d times", times)
	case times == one && missed:
		return "recorded, and told as missed"
	case times == one:
		return ""
	case !inside:
		return "not recorded, and discovery was not away"
	case known && !missed:
		return "not recorded, and no gap tells of this object"
	default:
		// An object made and deleted while nobody watched leaves nothing but the time of the gap.
		return ""
	}
}

func (h *History) recorded() map[string]int {
	out := map[string]int{}
	add := func(rec *releases.Record) {
		out[row(rec.Write.UID, version(rec.Write.Version, none))]++
	}
	for _, e := range h.Entries {
		if e.Type == entryWrite {
			add(e.Record)
		}
	}
	for _, f := range h.Frames {
		for _, rec := range f.Writes {
			add(rec)
		}
	}
	return out
}

// stops compares the restarts told with the lists made: each one but the first ends a gap.
func (h *History) stops(told map[string][]*Gap) []string {
	var wrong []string
	resources := map[string]bool{}
	for _, e := range h.Entries {
		if e.Type == entryStream {
			resources[e.Record.Resource] = true
		}
	}
	for resource := range resources {
		var got []string
		for _, g := range told[resource] {
			got = append(got, g.Producer)
		}
		want := h.Watched(resource)
		if len(want) > none {
			want = want[one:]
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			wrong = append(wrong, fmt.Sprintf("restarts told for %s: %q, want %q", resource, got, want))
		}
	}
	return wrong
}

func row(uid string, version uint64) string { return uid + "@" + strconv.FormatUint(version, decimal) }

func version(text string, empty uint64) uint64 {
	if v, err := strconv.ParseUint(text, decimal, uintBits); err == nil {
		return v
	}
	return empty
}

// Entries reads the ledger as it is. A line still being written is left out, so only a stopped exporter shows all.
func (x *Exporter) Entries(t testing.TB) []Entry {
	t.Helper()
	return readTree[Entry](t, filepath.Join(x.Ledger, ledgerFiles))
}

// Values are the stored values, still sealed.
func (x *Exporter) Values(t testing.TB) []releases.Sealed {
	t.Helper()
	return readTree[releases.Sealed](t, filepath.Join(x.Ledger, valueFiles))
}

func readTree[T any](t testing.TB, dir string) []T {
	t.Helper()
	var out []T
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && filepath.Ext(path) == ledgerLines {
			out = append(out, readLines[T](t, path)...)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return out
}

// readLines reads "<hash> <json>" lines.
func readLines[T any](t testing.TB, path string) []T {
	t.Helper()
	raw, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var out []T
	for line := range bytes.Lines(raw) {
		if !bytes.HasSuffix(line, []byte("\n")) {
			break
		}
		var next T
		_, text, _ := bytes.Cut(line, []byte(" "))
		if err := json.Unmarshal(text, &next); err != nil {
			t.Fatalf(fileError, path, err)
		}
		out = append(out, next)
	}
	return out
}
