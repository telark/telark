package harness_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/harness"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	ownValue = "own-value-key"
	ownHash  = "own-fingerprint-key"

	// Both services look every 30 seconds, and the exporter takes a record at most 2 seconds later.
	noticed = time.Minute
	// How far the clocks of the test and the containers may be apart.
	skew = 2 * time.Second

	entryWrite  = "write"
	entryPeriod = "no-values"
	keysAgain   = "the release keys are usable again: values are stored"
	missingKey  = "The %s key is missing: %s no longer has the key with the ID %s."
	otherKey    = "The %s key is not the one in use until now: %s has the key with the ID %s instead of %s."
	absentKey   = "The last record of a discovery replica was made without a %s key: %s must have the key with the ID %s."
	keepsOn     = "Until then Telark keeps recording changes, without their values."
	telarkPlace = "the %s Secret"
	ownPlace    = "the features.releases.keys.%s.existingSecret Secret"
	valueKey    = "value"
	hashKey     = "fingerprint"
)

type write struct {
	version string
	at      time.Time
}

// outage is a time without values because of one key, from the first write in it on.
type outage struct {
	key      string
	began    time.Time
	first    time.Time
	restored time.Time
	readable time.Time
}

// install is one release of the chart, with an object only its test writes.
type install struct {
	*suite

	object *corev1.ConfigMap
	keys   *releases.Keys
	places map[string]string
	read   int
	// bare are the writes recorded without a value.
	bare []write
	// kept are the versions whose value was stored and could be opened.
	kept    []string
	outages []*outage
}

func TestKeysComeBackWithoutARestart(t *testing.T) {
	t.Parallel()
	env := harness.Start(t)
	env.CreateNamespace(shop)
	own := env.Install(ownValue, ownHash)
	if own.ValueSecret != ownValue || own.HashSecret != ownHash {
		t.Fatalf("the chart mounts %s and %s, not the user's Secrets", own.ValueSecret, own.HashSecret)
	}
	telark, users := prepare(t, env, telarkPlace, env.ValueSecret, env.HashSecret), prepare(t, own, ownPlace, valueKey, hashKey)
	t.Run("telark", func(t *testing.T) {
		t.Parallel()
		telark.begin(t)
		telark.telarksKeys()
		telark.check()
	})
	t.Run("own", func(t *testing.T) {
		t.Parallel()
		users.begin(t)
		users.usersKeys()
		users.check()
	})
}

func prepare(t *testing.T, env *harness.Env, place, value, hash string) *install {
	t.Helper()
	return &install{
		suite:  &suite{T: t, env: env, valkey: env.Valkey(), exporter: env.Exporter(true), discovery: env.Discovery()},
		places: map[string]string{valueKey: fmt.Sprintf(place, value), hashKey: fmt.Sprintf(place, hash)},
	}
}

func (k *install) begin(t *testing.T) {
	t.Helper()
	k.T = t
	var err error
	if k.keys, err = releases.LoadKeys(k.env.Keys.Value, "", k.env.Keys.Hash, k.env.Keys.Signing); err != nil {
		t.Fatal(err)
	}
	k.valkey.Start(t)
	k.exporter.Start(t)
	k.startDiscovery()
	object := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: k.env.ValueSecret}}
	if k.object, err = k.env.Kube.CoreV1().ConfigMaps(shop).Create(t.Context(), object, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	k.awaitValues(true)
}

// startDiscovery waits for the list of the namespace: what is written before it is part of it, and no write of its own.
func (k *install) startDiscovery() {
	k.Helper()
	before := k.lists()
	k.discovery.Start(k.T)
	harness.Wait(k.T, "the first list", func() bool { return k.lists() > before })
}

func (k *install) lists() int {
	k.Helper()
	count := none
	for _, e := range k.exporter.Entries(k.T) {
		if rec := e.Record; rec != nil && rec.Kind == releases.KindOpen && rec.Last && rec.Namespace == shop && rec.Resource == configMaps {
			count++
		}
	}
	return count
}

func (k *install) telarksKeys() {
	k.Helper()
	other := map[string]string{valueKey: releases.NewKey(), hashKey: releases.NewKey()}
	replaced := k.lack(valueKey, content(other[valueKey]))
	k.says(fmt.Sprintf(otherKey, valueKey, k.places[valueKey], k.id(valueKey, other[valueKey]), k.id(valueKey, k.env.Keys.Value)))
	k.set(hashKey, content(other[hashKey]))
	k.says(fmt.Sprintf(otherKey, hashKey, k.places[hashKey], k.id(hashKey, other[hashKey]), k.id(hashKey, k.env.Keys.Hash)))
	replaced.restored = time.Now()
	k.set(hashKey, content(k.env.Keys.Hash))
	k.restore(valueKey)
	replaced.readable = time.Now()
	k.says(keysAgain)

	k.lose(valueKey, nil)
	k.restore(valueKey)
	k.says(keysAgain)
	k.lose(hashKey, map[string]string{})
	k.restore(hashKey)
	k.says(keysAgain)
}

func (k *install) usersKeys() {
	k.Helper()
	// Discovery goes on with the fingerprint key it has, so only the value key is missed.
	k.set(hashKey, map[string]string{})
	k.lose(valueKey, nil)
	k.restore(valueKey)
	k.says(keysAgain)

	// A new discovery has no key to go on with.
	absent := k.lack(hashKey, map[string]string{})
	k.says(fmt.Sprintf(absentKey, hashKey, k.places[hashKey], k.id(hashKey, k.env.Keys.Hash)))
	absent.restored = time.Now()
	k.restore(hashKey)
	absent.readable = time.Now()
	k.says(keysAgain)

	other := releases.NewKey()
	k.set(hashKey, content(other))
	k.awaitValues(false)
	k.says(fmt.Sprintf(otherKey, hashKey, k.places[hashKey], k.id(hashKey, other), k.id(hashKey, k.env.Keys.Hash)))
	// The exporter says so only at its next check, and by then the value key is wrong.
	k.restore(hashKey)

	k.set(valueKey, content(other))
	k.awaitValues(false)
	k.says(fmt.Sprintf(otherKey, valueKey, k.places[valueKey], k.id(valueKey, other), k.id(valueKey, k.env.Keys.Value)))
	k.restore(valueKey)
	k.says(keysAgain)
}

// restartDiscovery makes discovery use what changed at once, before the next check of the exporter.
func (k *install) restartDiscovery(change func()) time.Time {
	k.Helper()
	k.discovery.Stop(k.T, term)
	at := time.Now()
	change()
	k.startDiscovery()
	return at
}

// lack starts discovery without the right key.
func (k *install) lack(key string, left map[string]string) *outage {
	k.Helper()
	o := &outage{key: key, began: k.restartDiscovery(func() { k.set(key, left) })}
	k.outages = append(k.outages, o)
	o.first = time.Now()
	k.awaitValues(false)
	return o
}

func content(key string) map[string]string { return map[string]string{releases.KeyFileCurrent: key} }

func (k *install) set(key string, data map[string]string) {
	k.Helper()
	name := k.env.ValueSecret
	if key == hashKey {
		name = k.env.HashSecret
	}
	k.env.SetSecret(k.T, name, data)
}

func (k *install) lose(key string, left map[string]string) {
	k.Helper()
	text := k.env.Keys.Value
	if key == hashKey {
		text = k.env.Keys.Hash
	}
	k.set(key, left)
	k.awaitValues(false)
	k.says(fmt.Sprintf(missingKey, key, k.places[key], k.id(key, text)))
}

func (k *install) restore(key string) {
	k.Helper()
	text := k.env.Keys.Value
	if key == hashKey {
		text = k.env.Keys.Hash
	}
	k.set(key, content(text))
	k.Logf("the %s key in %s: values are stored %s after its restore", key, k.places[key], k.awaitValues(true).Round(time.Second))
}

func (k *install) id(key, text string) string {
	k.Helper()
	if key == hashKey {
		hash, err := releases.LoadHashKey(text, k.env.Keys.Signing)
		if err != nil {
			k.Fatal(err)
		}
		return releases.HashKeyID(hash)
	}
	keys, err := releases.LoadKeys(text, "", k.env.Keys.Signing)
	if err != nil {
		k.Fatal(err)
	}
	return keys.ID()
}

// awaitValues writes until a value is stored, or none is. Each write has to be recorded, whatever the keys do.
func (k *install) awaitValues(want bool) time.Duration {
	k.Helper()
	began := time.Now()
	for turn := none; ; turn++ {
		k.object.Data = map[string]string{"turn": fmt.Sprintf("%s %d", time.Now(), turn)}
		saved, err := k.env.Kube.CoreV1().ConfigMaps(shop).Update(k.Context(), k.object, metav1.UpdateOptions{})
		if err != nil {
			k.Fatal(err)
		}
		k.object = saved
		made := write{version: saved.ResourceVersion, at: time.Now()}
		harness.Wait(k.T, "the record of the write", func() bool {
			return slices.ContainsFunc(k.exporter.Entries(k.T), func(e harness.Entry) bool {
				return e.Type == entryWrite && k.mine(e.Record.Write.UID, e.Record.Write.Version, made.version)
			})
		})
		stored, opens := k.stored(made.version)
		if !stored {
			k.bare = append(k.bare, made)
		}
		if opens {
			k.kept = append(k.kept, made.version)
		}
		if want && opens || !want && !stored {
			return time.Since(began)
		}
		if time.Since(began) > noticed {
			k.Fatalf("after %s: value stored = %v and readable = %v, want %v", noticed, stored, opens, want)
		}
	}
}

// stored also says whether the key from the start opens each value of the write.
func (k *install) stored(version string) (found, opens bool) {
	k.Helper()
	opens = true
	for _, v := range k.exporter.Values(k.T) {
		if k.mine(v.UID, v.Version, version) {
			_, err := k.keys.Open(&v)
			found, opens = true, opens && err == nil
		}
	}
	return found, found && opens
}

func (k *install) mine(uid, version, want string) bool {
	return uid == string(k.object.UID) && version == want
}

// says waits for a line the exporter logged since the last one asked for.
func (k *install) says(want string) {
	k.Helper()
	harness.Wait(k.T, "the message "+want, func() bool {
		log := string(k.exporter.Logs(k.T))
		at := strings.Index(log[k.read:], want)
		if at < none {
			return false
		}
		line, _, _ := strings.Cut(log[k.read+at:], "\n")
		if want != keysAgain && !strings.Contains(line, keepsOn) {
			k.Errorf("the message does not say that recording goes on: %s", line)
		}
		if want == keysAgain {
			k.read += at + len(want)
		}
		return true
	})
}

func (k *install) check() {
	k.Helper()
	// Discovery can be the last to have its key back, and the exporter ends that period at its next check.
	harness.Wait(k.T, "the end of each period", func() bool {
		ended := map[string]bool{}
		for _, e := range k.exporter.Entries(k.T) {
			if e.Type == entryPeriod {
				ended[e.Period.ID] = !e.Period.End.IsZero()
			}
		}
		return !slices.Contains(slices.Collect(maps.Values(ended)), false)
	})
	k.exporter.Stop(k.T, term)
	k.checkPeriods()
	for _, v := range k.exporter.Values(k.T) {
		if _, err := k.keys.Open(&v); err != nil {
			k.Errorf("the value of version %s is stored, but not with the key of its Secret: %v", v.Version, err)
		}
	}
	for _, version := range k.kept {
		if _, opens := k.stored(version); !opens {
			k.Errorf("the value of version %s was stored, and is gone or cannot be opened after another key was there", version)
		}
	}
	secret := []string{k.env.Keys.Signing, k.env.Keys.Value, k.env.Keys.Hash}
	leaks := append(harness.Find("exporter log", k.exporter.Logs(k.T), secret...), harness.Find("discovery log", k.discovery.Logs(k.T), secret...)...)
	for _, leak := range append(leaks, harness.FindInDir(k.T, k.exporter.Ledger, secret...)...) {
		k.Errorf("a key is in %s as %s", leak.Where, leak.Form)
	}
}

// told are the entries of each period, by its ID.
func (k *install) told() map[string][]*harness.Period {
	k.Helper()
	told := map[string][]*harness.Period{}
	for _, e := range k.exporter.Entries(k.T) {
		switch {
		case e.Type == entryPeriod:
			told[e.Period.ID] = append(told[e.Period.ID], e.Period)
		case e.Gap != nil && e.Gap.Kind != "restart":
			k.Errorf("nothing was away, but the ledger tells of the gap %+v", *e.Gap)
		default:
		}
	}
	return told
}

// checkPeriods wants each period ended, told at most twice, and one around every write recorded without its value.
func (k *install) checkPeriods() {
	k.Helper()
	told := k.told()
	periods := make([]*harness.Period, none, len(told))
	for id, all := range told {
		last := all[len(all)-one]
		if len(all) > one+one || last.End.IsZero() || len(all) > one && !all[none].End.IsZero() {
			k.Errorf("period %s is told %d times, the last one ends at %s", id, len(all), last.End)
		}
		periods = append(periods, last)
		k.Logf("no values: %s key %s, %s to %s, told %d times", last.Key, last.State,
			last.Start.Format(time.TimeOnly), last.End.Format(time.TimeOnly), len(all))
	}
	for _, w := range k.bare {
		if !slices.ContainsFunc(periods, func(p *harness.Period) bool {
			return !w.at.Before(p.Start.Add(-skew)) && !w.at.After(p.End.Add(skew))
		}) {
			k.Errorf("no period without values covers the write at %s", w.at.UTC().Format(time.TimeOnly))
		}
	}
	for _, o := range k.outages {
		k.checkOutage(o, periods)
	}
}

// checkOutage wants one period from the first write without a value until the key was back.
func (k *install) checkOutage(o *outage, periods []*harness.Period) {
	k.Helper()
	found := slices.DeleteFunc(slices.Clone(periods), func(p *harness.Period) bool {
		return p.Key != o.key || p.End.Before(o.began) || p.Start.After(o.readable)
	})
	if len(found) != one {
		k.Errorf("the outage of the %s key has %d periods, want one", o.key, len(found))
		return
	}
	p := found[none]
	if p.Start.Before(o.began.Add(-skew)) || p.Start.After(o.first.Add(skew)) {
		k.Errorf("the %s key: the period starts at %s, want %s to %s", o.key, p.Start, o.began, o.first)
	}
	if p.End.Before(o.restored.Add(-skew)) || p.End.After(o.readable.Add(skew)) {
		k.Errorf("the %s key: the period ends at %s, want %s to %s", o.key, p.End, o.restored, o.readable)
	}
}
