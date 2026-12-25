package harness_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/harness"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

const (
	secrets     = "secrets"
	control     = "control"
	newline     = "\n"
	lastApplied = "kubectl.kubernetes.io/last-applied-configuration"
	// damagedMarker is in no object: it stands for what a line nobody can read any more may hold.
	damagedMarker = "cinder.willow.damaged"

	configPatch = `{"metadata":{"annotations":{%[1]q:%[2]q}},"data":{%[1]q:%[3]q}}`
	configClear = `{"metadata":{"annotations":null},"data":null}`
	deployPatch = `{"metadata":{"annotations":{%[1]q:%[2]q}},"spec":{"template":{"spec":{"containers":[
		{"name":"web","image":"web","env":[{"name":"MODE","value":%[3]q}]}]}}}}`
	deployClear = `{"metadata":{"annotations":null},"spec":{"template":{"spec":{"containers":[{"name":"web","image":"web"}]}}}}`
	secretPatch = `{"stringData":{"text":%q}}`
)

// marks are the texts one situation plants, each in a place of its own.
type marks struct {
	when, value, key, env, note, data, text, command string
}

type leakTest struct {
	*suite

	keys *releases.Keys
	// secret is all that may be readable nowhere, and unsealed what may not even be kept sealed.
	secret, unsealed []string

	answers []byte
	// last are the objects of the last write, which began then.
	last  []metav1.Object
	began time.Time
}

func marksOf(when string) *marks {
	return &marks{
		when: when, value: when + ".orchid.lantern", key: when + ".walnut.harbor", env: when + ".basalt.river", note: when + ".copper.meadow",
		data: when + ".granite.heron", text: when + ".juniper.anchor", command: when + ".saffron.kettle",
	}
}

// sealed are kept, but only the value key opens them.
func (m *marks) sealed() []string { return []string{m.value, m.key, m.env, m.note} }

// never are not kept at all, not even sealed.
func (m *marks) never() []string { return []string{m.data, m.text, m.command} }

func TestNoMarkerLeaks(t *testing.T) {
	t.Parallel()
	env := harness.StartAuditedInTurn(t)
	env.CreateNamespace(audited)
	env.CreatePod(audited, box)
	keys, err := releases.LoadKeys(env.Keys.Value, "", env.Keys.Hash, env.Keys.Signing)
	if err != nil {
		t.Fatal(err)
	}
	l := &leakTest{suite: &suite{T: t, env: env, valkey: env.Valkey(), exporter: env.Exporter(true), discovery: env.Discovery()},
		keys: keys, secret: []string{env.Keys.Signing, env.Keys.Value, env.Keys.Hash}}
	l.valkey.Start(t)
	l.exporter.Start(t)
	l.discovery.Start(t)
	l.lists(audited)

	normal := l.plant("normal")
	l.shown()
	l.stored(normal)
	l.crash()
	l.missKeys()
	l.refuse()
	l.search()
	l.damage()
	l.search()
	l.checkLogs()
	l.discovery.Stop(t, term)
	l.exporter.Stop(t, term)
	l.search()
	l.checkFolders()
	l.checkValkey()
}

func (l *leakTest) plant(when string) *marks {
	l.Helper()
	m := marksOf(when)
	l.secret, l.unsealed = slices.Concat(l.secret, m.sealed(), m.never()), append(l.unsealed, m.never()...)
	core := l.env.Writer.CoreV1()
	config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: when}}
	if _, err := core.ConfigMaps(audited).Create(l.Context(), config, metav1.CreateOptions{}); err != nil {
		l.Fatal(err)
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: when, Annotations: map[string]string{lastApplied: fmt.Sprintf(secretPatch, m.data)}},
		Data:       map[string][]byte{"data": []byte(m.data)}, StringData: map[string]string{"text": m.text},
	}
	if _, err := core.Secrets(audited).Create(l.Context(), secret, metav1.CreateOptions{}); err != nil {
		l.Fatal(err)
	}
	l.deploy(when)
	l.write(m)
	return m
}

// write sets each marker and takes it away again, so it is once the new and once the old value.
func (l *leakTest) write(m *marks) {
	l.Helper()
	l.began = time.Now()
	core, options := l.env.Writer.CoreV1(), metav1.PatchOptions{}
	secret := fmt.Appendf(nil, secretPatch, m.text+m.data)
	if _, err := core.Secrets(audited).Patch(l.Context(), m.when, types.MergePatchType, secret, options); err != nil {
		l.Fatal(err)
	}
	for _, bodies := range [][]string{
		{fmt.Sprintf(configPatch, m.key, m.note, m.value), fmt.Sprintf(deployPatch, m.key, m.note, m.env)}, {configClear, deployClear},
	} {
		config, err := core.ConfigMaps(audited).Patch(l.Context(), m.when, types.MergePatchType, []byte(bodies[none]), options)
		if err != nil {
			l.Fatal(err)
		}
		deployment, err := l.env.Writer.AppsV1().Deployments(audited).Patch(l.Context(), m.when, types.MergePatchType, []byte(bodies[one]), options)
		if err != nil {
			l.Fatal(err)
		}
		l.last = []metav1.Object{config, deployment}
	}
	l.env.Exec(l.T, audited, box, m.command)
}

// shown waits until the exporter has all of the last write. Without it, a marker that never came near would pass.
func (l *leakTest) shown() {
	l.Helper()
	harness.Wait(l.T, "the last write in the ledger", func() bool {
		entries := l.exporter.Entries(l.T)
		has := func(hit func(e *harness.Entry) bool) bool {
			return slices.ContainsFunc(entries, func(e harness.Entry) bool { return hit(&e) })
		}
		for _, object := range l.last {
			if !has(func(e *harness.Entry) bool {
				return e.Type == entryWrite && e.Record.Write.UID == string(object.GetUID()) && e.Record.Write.Version == object.GetResourceVersion()
			}) {
				return false
			}
		}
		return has(func(e *harness.Entry) bool { return e.Access != nil && e.Access.Start.After(l.began) }) &&
			has(func(e *harness.Entry) bool {
				return e.Event != nil && e.Event.Resource == secrets && e.Event.Name == l.last[none].GetName()
			})
	})
}

func (l *leakTest) opened() string {
	l.Helper()
	values := l.exporter.Values(l.T)
	texts := make([]string, none, len(values))
	for _, sealed := range values {
		text, err := l.keys.Open(&sealed)
		if err != nil {
			l.Fatal(err)
		}
		texts = append(texts, text)
	}
	return strings.Join(texts, newline)
}

func (l *leakTest) stored(m *marks) {
	l.Helper()
	harness.Wait(l.T, "the sealed values of "+m.when, func() bool {
		all := l.opened()
		return !slices.ContainsFunc(m.sealed(), func(text string) bool { return !strings.Contains(all, text) })
	})
}

// crash kills both while the records of a write are on their way.
func (l *leakTest) crash() {
	l.Helper()
	m := l.plant("crash")
	l.exporter.Stop(l.T, kill)
	l.discovery.Stop(l.T, kill)
	l.Logf("killed with %d records in the stream", len(l.valkey.Entries(l.T)))
	l.search()
	l.restart(nil)
	l.write(m)
	l.shown()
	l.stored(m)
}

func (l *leakTest) restart(change func()) {
	l.Helper()
	if change != nil {
		l.exporter.Stop(l.T, term)
		l.discovery.Stop(l.T, term)
		change()
	}
	l.since = time.Now().Add(-time.Second)
	l.exporter.Start(l.T)
	l.discovery.Start(l.T)
	l.lists(audited)
}

func (l *leakTest) missKeys() {
	l.Helper()
	l.restart(func() {
		l.env.SetSecret(l.T, l.env.ValueSecret, nil)
		l.env.SetSecret(l.T, l.env.HashSecret, nil)
	})
	m := l.plant("keyless")
	l.shown()
	for _, sealed := range l.exporter.Values(l.T) {
		if sealed.Name == m.when {
			l.Errorf("a value of %s is stored without a key", sealed.Path)
		}
	}
	l.search()
	l.restart(func() {
		l.env.SetSecret(l.T, l.env.ValueSecret, content(l.env.Keys.Value))
		l.env.SetSecret(l.T, l.env.HashSecret, content(l.env.Keys.Hash))
	})
}

// refuse sends batches the exporter can't decode, or only in part.
func (l *leakTest) refuse() {
	l.Helper()
	m := marksOf("refused")
	all := slices.Concat(m.sealed(), m.never())
	l.secret, l.unsealed = append(l.secret, all...), append(l.unsealed, all...)
	text := strings.Join(all, " ")
	list := `{"kind":"EventList","apiVersion":"audit.k8s.io/v1","items":[`
	for body, want := range map[string]int{
		text:                                  http.StatusBadRequest,
		fmt.Sprintf(`{"kind":%q}`, text):      http.StatusBadRequest,
		fmt.Sprintf(`{%q:1,"kind":{}}`, text): http.StatusBadRequest,
		list + text:                           http.StatusBadRequest,
		list + fmt.Sprintf(`{"auditID":%q`, text):                                         http.StatusBadRequest,
		list + fmt.Sprintf(`{"auditID":{%q:%q}}]}`, text, text):                           http.StatusOK,
		list + fmt.Sprintf(`{"auditID":"1","requestReceivedTimestamp":%q}]}`, text):       http.StatusOK,
		list + fmt.Sprintf(`{"auditID":"1","responseObject":%q,"verb":%q}]}`, text, text): http.StatusOK,
	} {
		status, answer := l.env.PostAudit(l.T, body)
		if status != want {
			l.Errorf("the listener answers %d to %q, want %d", status, body, want)
		}
		l.answers = append(l.answers, answer...)
	}
}

// damage puts a line nobody can read into the ledger, the journal and the value store.
func (l *leakTest) damage() {
	l.Helper()
	l.exporter.Stop(l.T, kill)
	ledger, err := os.OpenRoot(l.exporter.Ledger)
	if err != nil {
		l.Fatal(err)
	}
	defer func() { _ = ledger.Close() }()
	for _, pattern := range []string{"segments/*/*/*.jsonl", "pairing/journal", "values/*.jsonl"} {
		files, err := fs.Glob(ledger.FS(), pattern)
		if err != nil || len(files) == none {
			l.Fatalf("no file to damage at %s: %v", pattern, err)
		}
		raw, err := ledger.ReadFile(files[none])
		if err != nil {
			l.Fatal(err)
		}
		first, rest, _ := bytes.Cut(raw, []byte(newline))
		if err := ledger.WriteFile(files[none], slices.Concat(first, []byte(newline+damagedMarker+newline), rest), private); err != nil {
			l.Fatal(err)
		}
	}
	l.exporter.Start(l.T)
	l.stored(l.plant("damaged"))
	found := harness.FindInDir(l.T, l.exporter.Ledger, damagedMarker)
	kept := make([]string, none, len(found))
	for _, leak := range found {
		folder, _, _ := strings.Cut(leak.Where, "/")
		kept = append(kept, folder)
	}
	if !slices.Equal(kept, []string{"pairing", "segments"}) {
		l.Errorf("the damaged line is kept in %q, want it in the two files set aside, and wiped from the value store", kept)
	}
}

func (l *leakTest) logs() map[string]*harness.Container {
	return map[string]*harness.Container{"discovery log": l.discovery, "exporter log": l.exporter.Container, "valkey log": l.valkey.Container}
}

func (l *leakTest) folders() []string {
	return []string{l.exporter.Ledger, l.exporter.Snapshots, l.exporter.Reports, l.valkey.Disk}
}

func (l *leakTest) search() {
	l.Helper()
	leaks := harness.FindInStream(l.T, l.valkey.Client, releases.Stream, l.secret...)
	for _, dir := range l.folders() {
		leaks = append(leaks, harness.FindInDir(l.T, dir, l.secret...)...)
	}
	for name, c := range l.logs() {
		leaks = append(leaks, harness.Find(name, c.Logs(l.T), append(l.secret, damagedMarker)...)...)
	}
	leaks = append(leaks, harness.Find("the listener's answers", l.answers, l.secret...)...)
	for _, leak := range leaks {
		l.Errorf("%q is in %s as %s", leak.Marker, leak.Where, leak.Form)
	}
	all := l.opened()
	for _, text := range l.unsealed {
		if strings.Contains(all, text) {
			l.Errorf("%q is stored, sealed", text)
		}
	}
}

// hits proves a search: the marker is planted there in every form, and has to be found in each.
func (l *leakTest) hits(where string, search func() []harness.Leak) {
	l.Helper()
	var missed []string
	harness.Wait(l.T, "the planted hits in "+where, func() bool {
		found := search()
		missed = slices.DeleteFunc([]string{harness.FormPlain, harness.FormBase64, harness.FormHex, harness.FormJSON}, func(form string) bool {
			return slices.ContainsFunc(found, func(leak harness.Leak) bool { return leak.Form == form })
		})
		return len(missed) == none
	})
}

func forms(t *testing.T) string {
	t.Helper()
	all := plants(t)
	texts := make([]string, none, len(all))
	for _, plant := range all {
		texts = append(texts, plant.text)
	}
	return strings.Join(texts, newline)
}

func (l *leakTest) checkLogs() {
	l.Helper()
	for name, c := range l.logs() {
		c.Say(l.T, forms(l.T))
		l.hits(name, func() []harness.Leak { return harness.Find(name, c.Logs(l.T), marker) })
	}
	l.answers = append(l.answers, forms(l.T)...)
	l.hits("the answers", func() []harness.Leak { return harness.Find("answers", l.answers, marker) })
}

func (l *leakTest) checkFolders() {
	l.Helper()
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	if _, err := writer.Write([]byte(forms(l.T))); err != nil {
		l.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		l.Fatal(err)
	}
	ledger := l.exporter.Ledger
	for _, dir := range []string{filepath.Join(ledger, "segments"), filepath.Join(ledger, "pairing"), filepath.Join(ledger, "values"),
		l.exporter.Snapshots, l.exporter.Reports} {
		for name, data := range map[string][]byte{control: []byte(forms(l.T)), control + ".gz": packed.Bytes()} {
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, data, private); err != nil {
				l.Fatal(err)
			}
			l.hits(path, func() []harness.Leak { return harness.FindInDir(l.T, dir, marker) })
			if err := os.Remove(path); err != nil {
				l.Fatal(err)
			}
		}
	}
}

func (l *leakTest) checkValkey() {
	l.Helper()
	add := &redis.XAddArgs{Stream: releases.Stream, Values: []string{releases.FieldRec, forms(l.T)}}
	if err := l.valkey.Client.XAdd(l.Context(), add).Err(); err != nil {
		l.Fatal(err)
	}
	l.hits("the stream", func() []harness.Leak { return harness.FindInStream(l.T, l.valkey.Client, releases.Stream, marker) })
	l.hits("the disk of Valkey", func() []harness.Leak { return harness.FindInDir(l.T, l.valkey.Disk, marker) })
}
