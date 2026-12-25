package releases

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
)

var (
	ErrNoKey      = errors.New("the key is not there")
	ErrKeyFormat  = errors.New("the key is not the base64 text of 32 bytes")
	ErrKeyShared  = errors.New("the key is also used for something else")
	ErrKeyUnknown = errors.New("the key this release value was sealed with is not loaded")
	ErrNotOpened  = errors.New("a release value does not open in this place")
)

// LoadKeys reads the key that seals and, separated by white space, the older ones that still open. others are the keys
// it must differ from: the hashing key always, where the service holds it.
func LoadKeys(current, previous string, others ...string) (*Keys, error) {
	keys := &Keys{byID: map[string][]byte{}}
	for _, text := range append(strings.Fields(previous), strings.TrimSpace(current)) {
		key, err := decodeKey(text, others)
		if err != nil {
			return nil, err
		}
		keys.current = hex.EncodeToString(mac(key, domainID, nil)[:keyIDBytes])
		keys.byID[keys.current] = key
	}
	return keys, nil
}

func decodeKey(text string, others []string) ([]byte, error) {
	if text == emptyString {
		return nil, ErrNoKey
	}
	key, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(key) != keyBytes {
		return nil, ErrKeyFormat
	}
	if slices.ContainsFunc(others, func(o string) bool { return strings.TrimSpace(o) == text || o == string(key) }) {
		return nil, ErrKeyShared
	}
	return key, nil
}

// NewKey makes the text of a key: what the exporter fills an empty Secret with.
func NewKey() string {
	key := make([]byte, keyBytes)
	_, _ = rand.Read(key) // never fails: crypto/rand ends the process instead
	return base64.StdEncoding.EncodeToString(key)
}

// LoadHashKey reads the key for Diff and Fingerprint.
func LoadHashKey(text string, others ...string) ([]byte, error) {
	return decodeKey(strings.TrimSpace(text), others)
}

// IDs are of every key that opens values.
func (k *Keys) IDs() []string { return slices.Collect(maps.Keys(k.byID)) }

// HashKeyID names a hashing key without telling it. Hashes and hidden paths compare only under the same one.
func HashKeyID(key []byte) string {
	return hex.EncodeToString(mac(key, domainHashID, nil)[:keyIDBytes])
}

// ID names the key that seals, without telling it.
func (k *Keys) ID() string { return k.current }

// Holds reports a key that still opens. A changed current key is a rotation only if the last one is held.
func (k *Keys) Holds(id string) bool { return k.byID[id] != nil }

// ReadKeyDir gives the texts of a mounted key Secret, empty for what is not filled yet.
func ReadKeyDir(dir string) (current, previous string, err error) {
	files := os.DirFS(dir)
	for name, text := range map[string]*string{KeyFileCurrent: &current, KeyFilePrevious: &previous} {
		raw, readErr := fs.ReadFile(files, name)
		if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
			return emptyString, emptyString, readErr
		}
		*text = string(raw)
	}
	return current, previous, nil
}

// Format keeps the keys out of every log line and error.
func (Keys) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// aead makes one key per place, so no count of values wears out the installed key.
func (k *Keys) aead(id string, bound []byte) (cipher.AEAD, error) {
	var key []byte
	if k != nil && k.byID[id] != nil {
		key = mac(k.byID[id], domainSeal, bound)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrKeyUnknown
	}
	return cipher.NewGCM(block)
}

// seal hashes the text under a key made for it alone and sealed with it: once erased, the hash cannot confirm a guess.
func (k *Keys) seal(at *Place, text string) (Value, error) {
	bound := at.bound()
	gcm, err := k.aead(k.current, bound)
	if err != nil {
		return Value{}, err
	}
	nonce, plain := make([]byte, gcm.NonceSize()), make([]byte, keyBytes, keyBytes+len(text))
	_, _ = rand.Read(nonce) // never fails: crypto/rand ends the process instead
	_, _ = rand.Read(plain)
	hash := hashValue(plain, text)
	box := gcm.Seal(nonce, nonce, append(plain, text...), bound)
	return Value{Hash: hash, KeyID: k.current, Data: base64.StdEncoding.EncodeToString(box)}, nil
}

// Open returns the text, unless anything about the value or its place differs from what was sealed.
func (k *Keys) Open(s *Sealed) (string, error) {
	if s.Contract != Contract {
		return emptyString, ErrContract
	}
	bound := s.bound()
	gcm, err := k.aead(s.KeyID, bound)
	if err != nil {
		return emptyString, err
	}
	box, err := base64.StdEncoding.DecodeString(s.Data)
	if err != nil || len(box) < gcm.NonceSize() {
		return emptyString, ErrNotOpened
	}
	plain, err := gcm.Open(nil, box[:gcm.NonceSize()], box[gcm.NonceSize():], bound)
	if err != nil || len(plain) < keyBytes || hashValue(plain[:keyBytes], string(plain[keyBytes:])) != s.Hash {
		return emptyString, ErrNotOpened
	}
	return string(plain[keyBytes:]), nil
}

func hashValue(key []byte, text string) string {
	return hex.EncodeToString(mac(key, domainValue, []byte(text)))
}

func mac(key []byte, domain string, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(domain))
	_, _ = h.Write(data)
	return h.Sum(nil)
}
