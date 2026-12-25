package releases

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/telark/telark/internal/x-ware/authz"
)

var (
	ErrUnsigned  = errors.New("release record has no valid signature")
	ErrTooLarge  = errors.New("release record is over the size limit")
	ErrMalformed = errors.New("release record is not readable")
	ErrContract  = errors.New("release record has another version of the stream contract")
)

// Encode signs a record; one over the limit first loses its values, then its changes, and says so.
func Encode(key string, rec Record) (string, error) {
	rec.Contract = Contract
	raw, err := json.Marshal(rec)
	for _, cut := range []func(*Record){withoutValues, withoutChanges} {
		if err == nil && len(raw) > MaxRecordBytes && rec.Write != nil {
			cut(&rec)
			raw, err = json.Marshal(rec)
		}
	}
	if err != nil {
		return emptyString, fmt.Errorf("encode release record: %w", err)
	}
	if len(raw) > MaxRecordBytes {
		return emptyString, fmt.Errorf("%w: %d bytes, limit %d", ErrTooLarge, len(raw), MaxRecordBytes)
	}
	entry, ok := authz.SignRedisEntry(key, Stream, string(raw))
	if !ok {
		return emptyString, ErrUnsigned
	}
	return entry, nil
}

func withoutValues(rec *Record) {
	w := *rec.Write
	w.Changes = slices.Clone(w.Changes)
	for i := range w.Changes {
		for _, side := range sides {
			if ref, why := w.Changes[i].side(side); *ref != emptyString {
				*ref, *why = emptyString, WhyTooLarge
			}
		}
	}
	rec.Write, rec.Values = &w, nil
}

func withoutChanges(rec *Record) {
	w := *rec.Write
	w.Truncated, w.Changes = true, nil
	rec.Write = &w
}

// Decode returns ErrContract for a record of another version, with only what the gap has to tell: whose record it was,
// its number, time and stream.
func Decode(key, entry string) (Record, error) {
	raw, ok := authz.VerifyRedisEntry(key, Stream, entry)
	if !ok {
		return Record{}, ErrUnsigned
	}
	var head header
	if json.Unmarshal([]byte(raw), &head) != nil {
		return Record{}, ErrMalformed
	}
	if head.Contract != Contract {
		return Record{
			Contract: head.Contract, Producer: head.Producer, Seq: head.Seq, At: head.At,
			Group: head.Group, Resource: head.Resource, Namespace: head.Namespace,
		}, ErrContract
	}
	var rec Record
	if json.Unmarshal([]byte(raw), &rec) != nil {
		return Record{}, ErrMalformed
	}
	return rec, nil
}
