package keys_test

import (
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	signingKey = "0123456789abcdef0123456789abcdef"
	namespace  = "telark"
	valueName  = "telark-release-value-key"
	hashName   = "telark-release-fingerprint-key"
	secrets    = "secrets"
	verbGet    = "get"
	verbUpdate = "update"
	idsFile    = "release-keys.json"
	garbage    = "not a key"
	ownValue   = "features.releases.keys.value.existingSecret"
	notSaved   = "cannot be saved"
	reload     = "Once the right key is in the Secret, restart discovery. No restart of the exporter is needed."
	restore    = "Restore this Secret from your backup. " + reload
	version    = "0.4.0"
	lostPage   = "docs/lost-release-key.md"
	noBackup   = "No backup? See https://github.com/telark/telark/blob/v" + version + "/" + lostPage + "."
	noText     = ""
	none       = 0
	one        = 1
	two        = 2
	tries      = 5
	fileMode   = 0o600
	dirMode    = 0o700
	readOnly   = 0o500
	wantErr    = "error = %v, want %v"
)

var errDown = errors.New("the API server is down")

// world is a cluster and an exporter volume. Its API server refuses an update with an old resourceVersion, like the real
// one and unlike the fake client.
type world struct {
	t       *testing.T
	client  *fake.Clientset
	cfg     keys.Config
	keeper  *keys.Keeper
	updates int
	// before runs ahead of each update, and down replaces every answer.
	before func()
	down   bool
	// denied is a Secret the exporter may not read.
	denied string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, client: fake.NewClientset(), before: func() {}}
	w.cfg = keys.Config{
		Dir: filepath.Join(t.TempDir(), "keys"), Secrets: w.client.CoreV1().Secrets(namespace),
		ValueSecret: valueName, HashSecret: hashName, ValueKeyDir: t.TempDir(), SigningKey: signingKey, Version: version,
	}
	w.put(valueName)
	w.put(hashName)
	w.client.PrependReactor(verbUpdate, secrets, w.update)
	w.client.PrependReactor("*", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if verb := action.GetVerb(); verb != verbGet && verb != verbUpdate {
			t.Errorf("the exporter may not %s a Secret", verb)
		}
		get, ok := action.(k8stesting.GetAction)
		return w.down || ok && get.GetName() == w.denied, nil, errDown
	})
	return w
}

func (w *world) update(action k8stesting.Action) (bool, runtime.Object, error) {
	w.updates++
	w.before()
	call, ok := action.(k8stesting.UpdateAction)
	if !ok {
		w.t.Fatalf("action = %T, want an update", action)
	}
	sent := w.asSecret(call.GetObject())
	stored := w.secret(sent.Name)
	if sent.ResourceVersion != stored.ResourceVersion {
		return true, nil, apierrors.NewConflict(corev1.Resource(secrets), sent.Name, errors.New("old version"))
	}
	sent = sent.DeepCopy()
	w.store(sent)
	return true, sent, nil
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) secret(name string) *corev1.Secret {
	w.t.Helper()
	found, err := w.client.Tracker().Get(corev1.SchemeGroupVersion.WithResource(secrets), namespace, name)
	w.must(err)
	return w.asSecret(found)
}

func (w *world) asSecret(object runtime.Object) *corev1.Secret {
	w.t.Helper()
	secret, ok := object.(*corev1.Secret)
	if !ok {
		w.t.Fatalf("object = %T, want a Secret", object)
	}
	return secret
}

// store writes past the client, as another writer does.
func (w *world) store(secret *corev1.Secret) {
	w.t.Helper()
	version, _ := strconv.Atoi(secret.ResourceVersion)
	secret.ResourceVersion = strconv.Itoa(version + one)
	w.must(w.client.Tracker().Update(corev1.SchemeGroupVersion.WithResource(secrets), secret, namespace))
}

func (w *world) put(name string) {
	w.t.Helper()
	w.must(w.client.Tracker().Add(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, ResourceVersion: "1"},
	}))
}

func (w *world) remove(name string) {
	w.t.Helper()
	w.must(w.client.Tracker().Delete(corev1.SchemeGroupVersion.WithResource(secrets), namespace, name))
}

func (w *world) set(name, current, previous string) {
	w.t.Helper()
	secret := w.secret(name).DeepCopy()
	secret.Data = map[string][]byte{releases.KeyFileCurrent: []byte(current), releases.KeyFilePrevious: []byte(previous)}
	w.store(secret)
}

func (w *world) current(name string) string {
	w.t.Helper()
	return string(w.secret(name).Data[releases.KeyFileCurrent])
}

func (w *world) mount(current, previous string) {
	w.t.Helper()
	for name, text := range map[string]string{releases.KeyFileCurrent: current, releases.KeyFilePrevious: previous} {
		w.must(os.WriteFile(filepath.Join(w.cfg.ValueKeyDir, name), []byte(text), fileMode))
	}
}

// restart gives what a new process says about the keys.
func (w *world) restart() error {
	w.t.Helper()
	w.keeper = keys.Open(w.t.Context(), w.cfg)
	return w.keeper.Check(w.t.Context())
}

func (w *world) started() {
	w.t.Helper()
	w.must(w.restart())
}

// allowed is what happens to the values of a discovery that started with this hashing key.
func (w *world) allowed(hashingKey string) error {
	w.t.Helper()
	return w.record(w.hashID(hashingKey), w.knownValue(), time.Now())
}

// record is a write of discovery with one value, or without any if discovery has no value key.
func (w *world) record(hashKeyID, valueKeyID string, at time.Time) error {
	w.t.Helper()
	change := releases.Change{Path: "data.mode", Op: releases.OpAdd}
	var vals []releases.Sealed
	if valueKeyID == noText {
		change.NoNew = releases.WhyNoKey
	} else {
		vals = []releases.Sealed{{Value: releases.Value{KeyID: valueKeyID}}}
	}
	rec := releases.Record{HashKeyID: hashKeyID, At: at.UTC(), Write: &releases.Write{Changes: []releases.Change{change}}}
	return w.keeper.Allow(w.t.Context(), &rec, vals)
}

// knownValue is the ID of the value key in use, or any if the volume does not tell.
func (w *world) knownValue() string {
	w.t.Helper()
	var got saved
	raw, err := os.ReadFile(filepath.Join(w.cfg.Dir, idsFile))
	if err != nil || json.Unmarshal(raw, &got) != nil {
		return "any"
	}
	return got.Value
}

func (w *world) hashID(text string) string {
	w.t.Helper()
	key, err := releases.LoadHashKey(text, signingKey)
	w.must(err)
	return releases.HashKeyID(key)
}

func (w *world) valueID(text string) string {
	w.t.Helper()
	loaded, err := releases.LoadKeys(text, noText, signingKey)
	w.must(err)
	return loaded.ID()
}

type saved struct{ Value, Hash string }

func (w *world) saved() saved {
	w.t.Helper()
	raw, err := os.ReadFile(filepath.Join(w.cfg.Dir, idsFile))
	w.must(err)
	var got saved
	w.must(json.Unmarshal(raw, &got))
	return got
}

// refused wants no values stored, the first problem in this state, and a text that says these things and holds no key.
func (w *world) refused(err error, state string, texts ...string) {
	w.t.Helper()
	problems := w.keeper.Status()
	if err == nil || len(problems) == none || problems[none].State != state || problems[none].Since.IsZero() {
		w.t.Fatalf("error = %v, status %+v, want %s", err, problems, state)
	}
	if strings.Contains(err.Error(), idsFile) != (state == keys.StateDamaged || state == keys.StateUnsaved) ||
		strings.Contains(err.Error(), "delete") {
		w.t.Errorf("error %q names the file with the IDs", err)
	}
	texts = append(texts, "Until then Telark keeps recording changes, without their values.")
	for _, text := range texts {
		if !strings.Contains(err.Error(), text) {
			w.t.Errorf("error %q does not say %q", err, text)
		}
	}
	w.noKey(err)
	// The same key again: another one would be another problem.
	if w.record(cmp.Or(problems[none].FoundID, "any"), w.knownValue(), time.Now()) == nil {
		w.t.Error("values are still stored")
	}
}

func (w *world) noKey(err error) {
	w.t.Helper()
	for _, name := range []string{valueName, hashName} {
		if found, getErr := w.client.Tracker().Get(corev1.SchemeGroupVersion.WithResource(secrets), namespace, name); getErr == nil {
			if key := string(w.asSecret(found).Data[releases.KeyFileCurrent]); key != noText && strings.Contains(err.Error(), key) {
				w.t.Error("the error tells the key")
			}
		}
	}
}

func (w *world) updated(want int) {
	w.t.Helper()
	if w.updates != want {
		w.t.Errorf("updates = %d, want %d", w.updates, want)
	}
}

func (w *world) says(want string) {
	w.t.Helper()
	if err := w.keeper.Check(w.t.Context()); err == nil || err.Error() != want {
		w.t.Errorf("error = %v\nwant    %s", err, want)
	}
}
