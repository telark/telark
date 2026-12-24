package keys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/releases"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var lg = logger.NewCustomLogger(logPrefix)

// Open checks the keys once. A key that cannot be used stops the values only, so it is logged and not returned.
func Open(ctx context.Context, cfg Config) *Keeper {
	k := &Keeper{cfg: cfg, value: Problem{State: StateUnread}, hash: Problem{State: StateUnread}}
	_ = k.Check(ctx)
	return k
}

// Run checks the keys again and again until ctx ends.
func (k *Keeper) Run(ctx context.Context) {
	tick := time.NewTicker(checkInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			_ = k.Check(ctx)
		}
	}
}

// Check fills a Secret that never had a key, and returns why no values are stored, if so.
func (k *Keeper) Check(ctx context.Context) error {
	k.checking.Lock()
	defer k.checking.Unlock()
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	// Until the file with the IDs is read, the hashing key stays unchecked.
	hash := Problem{State: StateUnread}
	value := k.load()
	if value.State == noText {
		value, hash = k.checkValue(ctx), k.checkHash(ctx)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.value, k.hash = settle(&k.value, value), settle(&k.hash, hash)
	now := time.Now().UTC()
	hashEnd := now
	if k.record.State != noText && !k.matched.IsZero() {
		k.record, hashEnd = Problem{}, k.matched
	}
	k.follow(now, k.judge(now), hashEnd)
	k.savePeriods()
	return k.report()
}

// settle keeps what is known of a key while its Secret cannot be read.
func settle(before *Problem, now Problem) Problem {
	if now.State == StateUnread && before.State != StateUnread {
		return *before
	}
	return now
}

// Status says which keys are wrong. It is empty if values are stored.
func (k *Keeper) Status() []Problem {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.problems()
}

func (k *Keeper) problems() []Problem {
	all := []Problem{k.value, k.seal, k.hash, k.record}
	for i := range all {
		if at := k.open(all[i].Key); at >= none {
			all[i].Since, all[i].Exact = k.periods[at].Start, k.periods[at].Exact
		}
	}
	return slices.DeleteFunc(all, func(p Problem) bool { return p.text == noText })
}

// wrong tells the problems in one text, and where to go on without a backup.
func (k *Keeper) wrong() error {
	var lost string
	found := k.problems()
	texts := make([]string, none, len(found))
	for _, p := range found {
		since := textAtLeast
		if p.Exact {
			since = textSince
		}
		texts = append(texts, p.text+fmt.Sprintf(since, p.Since.Format(timeFormat)))
		if p.KnownID != noText && slices.Contains([]string{StateMissing, StateDifferent, StateUnusable}, p.State) {
			lost = fmt.Sprintf(textLost, k.lostPage())
		}
	}
	if len(texts) == none {
		return nil
	}
	return errors.New(strings.Join(texts, space) + lost + textUntil)
}

func (k *Keeper) lostPage() string {
	if !released.MatchString(k.cfg.Version) {
		return lostPage
	}
	return fmt.Sprintf(tagURL, k.cfg.Version) + lostPage
}

// report logs what changed since the last time.
func (k *Keeper) report() error {
	before, err := k.told, k.wrong()
	k.told = noText
	if err != nil {
		k.told = err.Error()
	}
	switch k.told {
	case before:
	case noText:
		lg.Info(logAgain)
	default:
		lg.Error(k.told)
	}
	return err
}

// Allow returns why the values of a record may not be stored. A record made without a key has none, and still tells of it.
func (k *Keeper) Allow(ctx context.Context, rec *releases.Record, vals []releases.Sealed) error {
	id := noText
	if len(vals) > none {
		// Discovery seals all values of a record with one key.
		id = vals[none].KeyID
	} else if !withoutKey(rec) {
		return nil
	}
	if k.unknown(id) {
		_ = k.Check(ctx)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.value.State != noText || k.hash.State != noText {
		key := k.value.Key
		if k.value.State == noText {
			key = k.hash.Key
		}
		if k.cover(key, rec.At) {
			k.savePeriods()
		}
		return k.wrong()
	}
	if err := k.allowHash(rec); err != nil {
		return err
	}
	return k.allowSeal(id, rec.At)
}

// withoutKey looks at the values alone: with their storage off, only the name of a hidden field lacks the key.
func withoutKey(rec *releases.Record) bool {
	return rec.Write != nil && slices.ContainsFunc(rec.Write.Changes, func(c releases.Change) bool {
		return c.NoOld == releases.WhyNoKey || c.NoNew == releases.WhyNoKey
	})
}

func (k *Keeper) allowHash(rec *releases.Record) error {
	var err error
	if k.known.Hash == noText && rec.HashKeyID != noText {
		err = k.save(ids{Value: k.known.Value, Hash: rec.HashKeyID})
	}
	if rec.HashKeyID != noText && rec.HashKeyID == k.known.Hash {
		k.recordSeen, k.matched = true, first(k.matched, rec.At)
		return nil
	}
	k.matched = time.Time{}
	if err != nil {
		return k.blame(&k.record, k.fingerprint().failed(err), rec.At)
	}
	return k.blame(&k.record, k.fingerprint().fromRecord(rec.HashKeyID), rec.At)
}

// blame notes a problem that a record written at this time tells of.
func (k *Keeper) blame(problem *Problem, found Problem, at time.Time) error {
	changed := *problem != found
	if changed {
		*problem = found
		now := time.Now().UTC()
		k.follow(now, now, now)
	}
	if k.cover(found.Key, at) || changed {
		k.savePeriods()
	}
	return k.report()
}

func (k *Keeper) fingerprint() Problem {
	return Problem{Key: KeyFingerprint, Secret: k.cfg.HashSecret, KnownID: k.known.Hash}
}

func (k *Keeper) sealing() Problem {
	return Problem{Key: KeyValue, Secret: k.cfg.ValueSecret, KnownID: k.known.Value}
}

// fromRecord is about the key discovery has, or its lack of one. The user's own hashing key is only known by it, any other
// key was read and is right.
func (p Problem) fromRecord(found string) Problem {
	switch {
	case p.Key == KeyFingerprint && p.Secret == noText && found == noText:
		p.State, p.text = StateMissing, fmt.Sprintf(textAbsent, p.Key, p.place())+fixValid
		if p.KnownID != noText {
			p.text = fmt.Sprintf(textAbsentKnown, p.Key, p.place(), p.KnownID) + fixRestore
		}
		return p
	case p.Key == KeyFingerprint && p.Secret == noText:
		return p.different(found)
	}
	p.State, p.FoundID = StateStale, found
	p.text = fmt.Sprintf(textStale, p.Key, found, p.place(), p.KnownID)
	if found == noText {
		p.text = fmt.Sprintf(textBehind, p.Key, p.place(), p.KnownID)
	}
	return p
}

func (p Problem) place() string {
	if p.Secret == noText {
		return fmt.Sprintf(ownSecret, p.Key)
	}
	return fmt.Sprintf(telarkSecret, p.Secret)
}

func (p Problem) different(found string) Problem {
	p.State, p.FoundID = StateDifferent, found
	p.text = fmt.Sprintf(textDifferent, p.Key, p.place(), found, p.KnownID)
	if p.Key == KeyValue {
		p.text += fixRotate
	}
	return p
}

func (p Problem) unusable(err error) Problem {
	switch {
	case !errors.Is(err, releases.ErrNoKey):
		fix := fixRestore
		if p.KnownID == noText {
			fix = fixValid
		}
		p.State, p.text = StateUnusable, fmt.Sprintf(textUnusable, p.Key, p.place(), err)+fix
	case p.KnownID == noText:
		p.State, p.text = StateMissing, fmt.Sprintf(textNone, p.Key, p.place())
	default:
		p.State, p.text = StateMissing, fmt.Sprintf(textMissing, p.Key, p.place(), p.KnownID)
	}
	return p
}

func (p Problem) failed(err error) Problem {
	text := textUnread
	p.State = StateUnread
	if errors.Is(err, errNotSaved) {
		p.State, text = StateUnsaved, textUnsaved
	}
	p.text = fmt.Sprintf(text, p.Key, p.place(), err)
	return p
}

func (k *Keeper) checkValue(ctx context.Context) Problem {
	p := Problem{Key: KeyValue, Secret: k.cfg.ValueSecret, KnownID: k.ids().Value}
	current, previous, err := k.read(ctx, p.Secret, p.KnownID == noText)
	if err != nil {
		return p.failed(err)
	}
	keys, err := releases.LoadKeys(current, previous, k.cfg.SigningKey)
	if err != nil {
		return p.unusable(err)
	}
	if p.KnownID != noText && !keys.Holds(p.KnownID) {
		return p.different(keys.ID())
	}
	if err := k.remember(func(i *ids) { i.Value = keys.ID() }); err != nil {
		return p.failed(err)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.held = keys.IDs()
	return Problem{}
}

func (k *Keeper) checkHash(ctx context.Context) Problem {
	if k.cfg.HashSecret == noText {
		return Problem{}
	}
	p := Problem{Key: KeyFingerprint, Secret: k.cfg.HashSecret, KnownID: k.ids().Hash}
	current, _, err := k.read(ctx, p.Secret, p.KnownID == noText)
	if err != nil {
		return p.failed(err)
	}
	key, err := releases.LoadHashKey(current, k.cfg.SigningKey)
	if err != nil {
		return p.unusable(err)
	}
	id := releases.HashKeyID(key)
	if p.KnownID != noText && id != p.KnownID {
		return p.different(id)
	}
	if err := k.remember(func(i *ids) { i.Hash = id }); err != nil {
		return p.failed(err)
	}
	return Problem{}
}

// read gives empty texts for a Secret that does not exist: the exporter may not create one.
func (k *Keeper) read(ctx context.Context, name string, fill bool) (current, previous string, err error) {
	if name == noText {
		return releases.ReadKeyDir(k.cfg.ValueKeyDir)
	}
	secret, err := k.secret(ctx, name, fill)
	switch {
	case apierrors.IsNotFound(err):
		return noText, noText, nil
	case err != nil:
		return noText, noText, err
	}
	return string(secret.Data[releases.KeyFileCurrent]), string(secret.Data[releases.KeyFilePrevious]), nil
}

// secret fills an empty Secret before the ID is saved: after a crash in between, the next start takes the key it finds.
func (k *Keeper) secret(ctx context.Context, name string, fill bool) (*corev1.Secret, error) {
	for try := one; ; try++ {
		secret, err := k.cfg.Secrets.Get(ctx, name, metav1.GetOptions{})
		if err != nil || !fill || !empty(secret) {
			return secret, err
		}
		// A key is made only if its ID can be saved, which this write proves.
		if err := k.prove(); err != nil {
			return nil, err
		}
		if secret.Data == nil {
			secret.Data = map[string][]byte{}
		}
		secret.Data[releases.KeyFileCurrent] = []byte(releases.NewKey())
		// The resourceVersion just read goes along, so a key written meanwhile is never replaced.
		secret, err = k.cfg.Secrets.Update(ctx, secret, metav1.UpdateOptions{})
		if !apierrors.IsConflict(err) || try == fillTries {
			return secret, err
		}
	}
}

func empty(secret *corev1.Secret) bool {
	texts := string(secret.Data[releases.KeyFileCurrent]) + string(secret.Data[releases.KeyFilePrevious])
	return strings.TrimSpace(texts) == noText
}

func (k *Keeper) ids() ids {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.known
}

func (k *Keeper) load() Problem {
	if k.loaded {
		return Problem{}
	}
	if !k.resumed {
		k.loadPeriods()
		k.resumed = true
	}
	var known ids
	path := filepath.Join(k.cfg.Dir, idsFile)
	raw, err := os.ReadFile(filepath.Clean(path))
	if err == nil {
		err = json.Unmarshal(raw, &known)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Problem{State: StateDamaged, text: fmt.Sprintf(textDamaged, path, err)}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.known, k.loaded = known, true
	k.resume()
	return Problem{}
}

func (k *Keeper) remember(change func(*ids)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	next := k.known
	change(&next)
	if next == k.known {
		return nil
	}
	return k.save(next)
}

func (k *Keeper) prove() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.save(k.known)
}

func (k *Keeper) save(next ids) error {
	if err := k.write(idsFile, next); err != nil {
		return fmt.Errorf(errSave, errNotSaved, err)
	}
	k.known = next
	return nil
}
