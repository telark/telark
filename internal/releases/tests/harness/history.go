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
	"k8s.io/apimachinery/pkg/types"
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
	gapDowntime = "exporter-down"
	outAudit    = "audit-gap"
	outWatch    = "watch-gap"
	rowDeleted  = "@deleted"
	// The audit policy asks for no bodies of this kind, so nothing proves who wrote it, or that a write was missed.
	metadataOnly = "configmaps"
	uintBits     = 64
	one          = 1

	// The clocks of the test and of the containers, and the way of an event to the test's own watch.
	clockSkew = 2 * time.Second
	// The exporter knows that it still ran from its journal, which it saves this often when nothing comes in.
	journalSave = 30 * time.Second
)

var errWatchEnded = errors.New("the test's own watch ended, so nobody knows what was written")

// Watch follows the namespace until the test ends. It has to start before the first write.
func (e *Env) Watch(namespace string, kinds ...schema.GroupVersionResource) *Truth {
	e.t.Helper()
	truth := &Truth{hands: map[string]Hands{}}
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

// Wrote notes who made a version of an object.
func (r *Truth) Wrote(object *unstructured.Unstructured, hands Hands) {
	r.note(string(object.GetUID())+"@"+object.GetResourceVersion(), hands)
}

// Deleted notes who ended an object: only the watch knows the version of that.
func (r *Truth) Deleted(uid types.UID, hands Hands) { r.note(string(uid)+rowDeleted, hands) }

func (r *Truth) note(what string, hands Hands) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hands[what] = hands
}

// Changes fails if a write was made by someone the test does not know.
func (r *Truth) Changes(t testing.TB) []Change {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failed != nil {
		t.Fatal(r.failed)
	}
	out := slices.Clone(r.changes)
	for i := range out {
		hands, known := r.hands[out[i].rows()[none]]
		if !known {
			t.Fatalf("nobody noted who made %+v", out[i])
		}
		out[i].Hands = hands
	}
	return out
}

// rows are the names a verdict can have for the write. An audit event does not hold the version of a deletion.
func (c *Change) rows() []string {
	if c.Event == releases.EventDeleted {
		return []string{c.UID + rowDeleted, row(c.UID, c.Version)}
	}
	return []string{row(c.UID, c.Version)}
}

// History reads the volume as it is. A line still being written is left out, so only a stopped exporter shows all.
func (x *Exporter) History(t testing.TB, namespace string) *History {
	t.Helper()
	h := &History{Entries: x.Entries(t), Frames: readLines[Frame](t, x.journal())}
	h.Downs = slices.DeleteFunc(slices.Clone(x.downs), func(d Downtime) bool { return d.To.IsZero() })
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

// Unjudged are the writes in the ledger that have no verdict yet. A status alone gets none: it is only counted.
func (h *History) Unjudged() []string {
	verdicts := h.verdicts()
	var out []string
	for what := range h.written() {
		if len(verdicts[what]) == none {
			out = append(out, what)
		}
	}
	return out
}

func (h *History) verdicts() map[string][]*Verdict {
	out := map[string][]*Verdict{}
	for _, e := range h.Entries {
		if e.Verdict != nil {
			out[e.Verdict.Row] = append(out[e.Verdict.Row], e.Verdict)
		}
	}
	return out
}

func (h *History) written() map[string]bool {
	out := map[string]bool{}
	for _, e := range h.Entries {
		if e.Type == entryWrite {
			out[row(e.Record.Write.UID, version(e.Record.Write.Version, none))] = true
		}
	}
	return out
}

// Compare says where the exporter's volume and the API server differ: each write is there once, or inside a gap that is
// told, no gap is told where nothing was missed, and who is named made the write.
func (h *History) Compare(changes []Change) []string {
	told := h.recorded()
	stops, gaps, wrong := h.gaps()
	wrong = append(wrong, h.authors(changes, told)...)
	known := h.listed()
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

func (h *History) listed() map[string]bool {
	out := map[string]bool{}
	for _, e := range h.Entries {
		if e.Type != entryStream {
			continue
		}
		for _, o := range e.Record.Objects {
			out[o.UID] = true
		}
	}
	return out
}

func (h *History) authors(changes []Change, told map[string]int) []string {
	verdicts, written := h.verdicts(), h.written()
	var wrong []string
	for _, c := range changes {
		var all []*Verdict
		for _, name := range c.rows() {
			all = append(all, verdicts[name]...)
		}
		what, problem := row(c.UID, c.Version), ""
		switch {
		case len(all) > none:
			problem = h.named(&c, all)
		case written[what] || told[what] == none && c.Resource != metadataOnly:
			problem = "no verdict"
		default:
		}
		if problem != "" {
			wrong = append(wrong, fmt.Sprintf("%s %s %s at version %d (%s): %s", c.Event, c.Resource, c.Name, c.Version, c.UID, problem))
		}
	}
	return wrong
}

// named wants the true user in the last verdict, at least as a possible one if the audit log can't prove more, and no other
// author in any. Who removes the last finalizer is no author, and an audit event is lost only while the exporter is down.
func (h *History) named(c *Change, verdicts []*Verdict) string {
	if at := slices.IndexFunc(verdicts, c.contradicts); at >= none {
		return fmt.Sprintf("made by %+v, but the verdict is %+v", c.Hands, *verdicts[at])
	}
	last := verdicts[len(verdicts)-one]
	lost := last.Outcome == outAudit && slices.ContainsFunc(h.Downs, func(d Downtime) bool {
		return !c.At.Before(d.From.Add(-clockSkew)) && !c.At.After(d.To.Add(clockSkew))
	})
	possible := (!c.Sure || c.Resource == metadataOnly) && slices.Contains(last.Candidates, c.Author)
	if last.Author == "" && !lost && !possible {
		return fmt.Sprintf("made by %s, but nobody is named: %+v", c.Author, *last)
	}
	return ""
}

func (c *Change) contradicts(v *Verdict) bool {
	if v.Author != "" && c.Requester != "" && v.Outcome != outWatch {
		return true
	}
	return v.Author != "" && v.Author != c.Author || v.Requester != "" && v.Requester != c.Requester
}

func (h *History) gaps() (stops map[string][]*Gap, gaps map[string][]*objectGap, wrong []string) {
	stops, gaps = map[string][]*Gap{}, map[string][]*objectGap{}
	left := slices.Clone(h.Downs)
	for _, e := range h.Entries {
		switch {
		case e.Gap == nil:
		case e.Gap.Kind == gapDowntime:
			at := slices.IndexFunc(left, e.Gap.during)
			if at < none {
				wrong = append(wrong, fmt.Sprintf("the exporter ran in the gap %+v", *e.Gap))
				continue
			}
			left = slices.Delete(left, at, at+one)
		case e.Gap.Kind == gapRestart:
			stops[e.Gap.Resource] = append(stops[e.Gap.Resource], e.Gap)
		case e.Gap.Kind == gapObject:
			gaps[e.Gap.UID] = append(gaps[e.Gap.UID], &objectGap{Gap: e.Gap, from: version(e.Gap.From, none), to: version(e.Gap.To, math.MaxUint64)})
		default:
			wrong = append(wrong, fmt.Sprintf("entry %d is an unexpected gap: %+v", e.Seq, *e.Gap))
		}
	}
	for _, d := range left {
		wrong = append(wrong, fmt.Sprintf("no gap tells that the exporter was down from %s to %s", d.From, d.To))
	}
	return stops, gaps, wrong
}

func (g *Gap) during(d Downtime) bool {
	return !g.Start.Before(d.From.Add(-journalSave-clockSkew)) && !g.Start.After(d.From.Add(clockSkew)) &&
		!g.End.Before(d.From) && !g.End.After(d.To.Add(clockSkew))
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

// readLines reads "<hash> <json>" lines. A value that was erased or damaged leaves a blank one.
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
		if len(bytes.TrimSpace(line)) == none {
			continue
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
