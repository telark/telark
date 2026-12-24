package harness_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/harness"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	shop       = "shop"
	configMaps = "configmaps"
	workloads  = "deployments"
	settings   = "settings"
	web        = "web"
	term       = "TERM"
	kill       = "KILL"
	none       = 0
	one        = 1

	valueMarker  = "orchid lantern value"
	keyMarker    = "walnut.harbor.key"
	envMarker    = "basalt river env"
	noteMarker   = "copper meadow note"
	noteKey      = "slate.orchard/note"
	asleepMarker = "amber glacier while stopped"
	lastMarker   = "violet canyon last"
)

type suite struct {
	*testing.T

	env       *harness.Env
	valkey    *harness.Valkey
	exporter  *harness.Exporter
	discovery *harness.Container
	// since is just before the last start of discovery.
	since time.Time
}

func start(t *testing.T) *suite {
	t.Helper()
	s := &suite{T: t, env: harness.Start(t)}
	s.valkey, s.exporter, s.discovery = s.env.Valkey(), s.env.Exporter(false), s.env.Discovery()
	s.valkey.Start(t)
	epoch, err := releases.EncodeEpoch(s.env.Keys.Signing, releases.NextEpoch(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.valkey.Client.Set(t.Context(), releases.EpochKey, epoch, none).Err(); err != nil {
		t.Fatal(err)
	}
	s.env.CreateNamespace(shop)
	s.exporter.Start(t)
	return s
}

func (s *suite) records() []releases.Record {
	s.Helper()
	entries := s.valkey.Entries(s.T)
	out := make([]releases.Record, none, len(entries))
	for _, entry := range entries {
		rec, err := releases.Decode(s.env.Keys.Signing, fmt.Sprint(entry.Values[releases.FieldRec]))
		if err != nil || len(entry.Values) != one {
			s.Fatalf("entry %s with %d fields: %v", entry.ID, len(entry.Values), err)
		}
		out = append(out, rec)
	}
	return out
}

func (s *suite) await(what string, hit func(*releases.Record) bool) {
	s.Helper()
	harness.Wait(s.T, what, func() bool {
		return slices.ContainsFunc(s.records(), func(rec releases.Record) bool { return hit(&rec) })
	})
}

func (s *suite) awaitWrite(object metav1.Object) {
	s.Helper()
	s.await("the write of "+object.GetName(), func(rec *releases.Record) bool {
		return rec.Write != nil && rec.Write.UID == string(object.GetUID()) && rec.Write.Version == object.GetResourceVersion()
	})
}

// run starts discovery and waits until its new producer knows what is in the namespace.
func (s *suite) run(known ...metav1.Object) string {
	s.Helper()
	before := producers(s.records())
	s.discovery.Start(s.T)
	var producer string
	for _, resource := range []string{configMaps, workloads} {
		s.await("the first list of "+resource, func(rec *releases.Record) bool {
			producer = rec.Producer
			return !slices.Contains(before, rec.Producer) && rec.Kind == releases.KindOpen && rec.Last &&
				rec.Namespace == shop && rec.Resource == resource
		})
	}
	for _, object := range known {
		if !slices.ContainsFunc(s.records(), func(rec releases.Record) bool {
			return rec.Producer == producer && slices.ContainsFunc(rec.Objects, func(o releases.Object) bool {
				return o.UID == string(object.GetUID()) && o.Version == object.GetResourceVersion()
			})
		}) {
			s.Errorf("%s does not list %s at version %s", producer, object.GetName(), object.GetResourceVersion())
		}
	}
	return producer
}

func (s *suite) save(config *corev1.ConfigMap, value string) {
	s.Helper()
	config.Data = map[string]string{keyMarker: value}
	client := s.env.Kube.CoreV1().ConfigMaps(shop)
	saved, err := client.Update(s.Context(), config, metav1.UpdateOptions{})
	if err != nil {
		s.Fatal(err)
	}
	*config = *saved
}

func (s *suite) create() (*corev1.ConfigMap, *appsv1.Deployment) {
	s.Helper()
	config, err := s.env.Kube.CoreV1().ConfigMaps(shop).Create(s.Context(),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: settings}}, metav1.CreateOptions{})
	if err != nil {
		s.Fatal(err)
	}
	labels := map[string]string{"app": web}
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: web, Labels: labels},
		Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: labels}, Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: labels},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: web, Image: web, Env: []corev1.EnvVar{{Name: "MODE"}}}}},
		}},
	}
	client := s.env.Kube.AppsV1().Deployments(shop)
	if deployment, err = client.Create(s.Context(), deployment, metav1.CreateOptions{}); err != nil {
		s.Fatal(err)
	}
	s.awaitWrite(config)
	s.awaitWrite(deployment)
	deployment.Annotations = map[string]string{noteKey: noteMarker}
	deployment.Spec.Template.Spec.Containers[none].Env[none].Value = envMarker
	if deployment, err = client.Update(s.Context(), deployment, metav1.UpdateOptions{}); err != nil {
		s.Fatal(err)
	}
	s.awaitWrite(deployment)
	return config, deployment
}

func TestDiscoveryRestartsWithRecordsInTheStream(t *testing.T) {
	t.Parallel()
	s := start(t)
	first := s.run()
	config, deployment := s.create()
	s.save(config, valueMarker)
	s.awaitWrite(config)

	s.discovery.Stop(t, term)
	kept := s.valkey.Entries(t)
	s.save(config, asleepMarker)
	second := s.run(config, deployment)
	s.save(config, lastMarker)
	s.awaitWrite(config)

	s.discovery.Stop(t, kill)
	s.save(config, valueMarker)
	third := s.run(config, deployment)
	s.save(config, "")
	s.awaitWrite(config)
	s.discovery.Stop(t, term)

	entries, records := s.valkey.Entries(t), s.records()
	if len(entries) < len(kept) || !same(entries[:len(kept)], kept) {
		t.Errorf("the %d records from before the restart changed", len(kept))
	}
	if got, want := producers(records), []string{first, second, third}; !slices.Equal(got, want) {
		t.Errorf("producers = %q, want %q", got, want)
	}
	checkOrder(t, records)
	s.checkHashKey(records)
	s.checkValues(records)
	s.exporter.Stop(t, term)
	s.checkLeaks()
	s.checkDisk(entries)
}

func TestExporterRestartsWithReleasesOn(t *testing.T) {
	t.Parallel()
	env := harness.Start(t)
	valkey, exporter := env.Valkey(), env.Exporter(true)
	valkey.Start(t)
	exporter.Start(t)
	for _, signal := range []string{term, kill} {
		exporter.Stop(t, signal)
		exporter.Start(t)
	}
	secret := []string{env.Keys.Signing, env.Keys.Value, env.Keys.Hash}
	leaks := harness.Find("exporter log", exporter.Logs(t), secret...)
	for _, dir := range []string{exporter.Ledger, exporter.Snapshots, exporter.Reports, valkey.Disk} {
		leaks = append(leaks, harness.FindInDir(t, dir, secret...)...)
	}
	for _, leak := range leaks {
		t.Errorf("a key is in %s as %s", leak.Where, leak.Form)
	}
}

func same(got, want []redis.XMessage) bool {
	return slices.EqualFunc(got, want, func(a, b redis.XMessage) bool {
		return a.ID == b.ID && a.Values[releases.FieldRec] == b.Values[releases.FieldRec]
	})
}

func producers(records []releases.Record) []string {
	var out []string
	for i := range records {
		if !slices.Contains(out, records[i].Producer) {
			out = append(out, records[i].Producer)
		}
	}
	return out
}

func checkOrder(t *testing.T, records []releases.Record) {
	t.Helper()
	type place struct{ producer, group, resource, namespace string }
	last, open := map[string]uint64{}, map[place]bool{}
	for i := range records {
		rec := &records[i]
		if last[rec.Producer]++; rec.Seq != last[rec.Producer] {
			t.Errorf("%s: record %d has number %d", rec.Producer, last[rec.Producer], rec.Seq)
		}
		checkStart(t, rec)
		at := place{rec.Producer, rec.Group, rec.Resource, rec.Namespace}
		switch rec.Kind {
		case releases.KindOpen:
			open[at] = open[at] || rec.Last
		case releases.KindWrite:
			if !open[at] {
				t.Errorf("%s: write %d comes before the list of its stream", rec.Producer, rec.Seq)
			}
		case releases.KindLoss:
			t.Errorf("%s lost %d records", rec.Producer, rec.Lost)
		default:
		}
	}
}

func checkStart(t *testing.T, rec *releases.Record) {
	t.Helper()
	if rec.Seq == one && rec.Kind != releases.KindScope {
		t.Errorf("%s starts with %q, not its scope", rec.Producer, rec.Kind)
	}
	since := startOf(t, rec.Producer)
	if rec.Epoch != none && rec.At.Before(since.Add(releases.EpochGrace)) {
		t.Errorf("%s: record %d has epoch %d before the grace is over", rec.Producer, rec.Seq, rec.Epoch)
	}
}

func startOf(t *testing.T, producer string) time.Time {
	t.Helper()
	_, started, _ := strings.Cut(producer, "/")
	since, err := time.Parse(time.RFC3339Nano, started)
	if err != nil {
		t.Fatalf("producer %q: %v", producer, err)
	}
	return since
}

func (s *suite) checkHashKey(records []releases.Record) {
	s.Helper()
	hash, err := releases.LoadHashKey(s.env.Keys.Hash, s.env.Keys.Signing)
	if err != nil {
		s.Fatal(err)
	}
	want := releases.HashKeyID(hash)
	for i := range records {
		rec := &records[i]
		if (rec.Kind == releases.KindOpen || rec.Kind == releases.KindWrite) && rec.HashKeyID != want {
			s.Errorf("%s: %s %d is hashed with key %q, want %q", rec.Producer, rec.Kind, rec.Seq, rec.HashKeyID, want)
		}
	}
}

// Without this, a recorder that sees no value at all would pass the leak search.
func (s *suite) checkValues(records []releases.Record) {
	s.Helper()
	keys, err := releases.LoadKeys(s.env.Keys.Value, "", s.env.Keys.Hash, s.env.Keys.Signing)
	if err != nil {
		s.Fatal(err)
	}
	var texts []string
	for i := range records {
		for _, sealed := range records[i].Sealed() {
			text, err := keys.Open(&sealed)
			if err != nil {
				s.Errorf("%s: value of record %d: %v", sealed.Producer, sealed.Seq, err)
			}
			texts = append(texts, text)
		}
	}
	all := strings.Join(texts, "\n")
	for _, marker := range markers() {
		if !strings.Contains(all, marker) {
			s.Errorf("no sealed value holds %q", marker)
		}
	}
}

func markers() []string {
	return []string{valueMarker, keyMarker, envMarker, noteMarker, noteKey, asleepMarker, lastMarker}
}

func (s *suite) checkLeaks() {
	s.Helper()
	secret := append(markers(), s.env.Keys.Signing, s.env.Keys.Value, s.env.Keys.Hash)
	leaks := harness.FindInStream(s.T, s.valkey.Client, releases.Stream, secret...)
	leaks = append(leaks, harness.FindInDir(s.T, s.valkey.Disk, secret...)...)
	leaks = append(leaks, harness.Find("discovery log", s.discovery.Logs(s.T), secret...)...)
	leaks = append(leaks, harness.Find("exporter log", s.exporter.Logs(s.T), secret...)...)
	leaks = append(leaks, harness.Find("valkey log", s.valkey.Logs(s.T), secret...)...)
	if len(harness.FindInDir(s.T, s.valkey.Disk, releases.Stream)) == none {
		s.Error("the disk file does not hold the stream, so the search of it proves nothing")
	}
	for _, leak := range leaks {
		s.Errorf("marker %d is in %s as %s", slices.Index(secret, leak.Marker), leak.Where, leak.Form)
	}
}

func (s *suite) checkDisk(entries []redis.XMessage) {
	s.Helper()
	s.valkey.Stop(s.T, term)
	old := s.valkey.SaveDisk(s.T)
	s.valkey.Start(s.T)
	if !same(s.valkey.Entries(s.T), entries) {
		s.Error("the stream changed over a restart of Valkey")
	}
	if err := s.valkey.Client.Del(s.Context(), releases.Stream).Err(); err != nil {
		s.Fatal(err)
	}
	s.valkey.Stop(s.T, kill)
	s.valkey.RestoreDisk(s.T, old)
	s.valkey.Start(s.T)
	if !same(s.valkey.Entries(s.T), entries) {
		s.Error("the old disk file did not bring the stream back")
	}
}
