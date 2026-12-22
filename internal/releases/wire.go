package releases

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/telark/telark/internal/x-ware/authz"
)

var (
	ErrUnsigned = errors.New("release record has no valid signature")
	ErrTooLarge = errors.New("release record is over the size limit")
)

// Encode signs a record; one over the limit first loses its values, then its changes, and says so.
func Encode(key string, rec Record) (string, error) {
	raw, err := json.Marshal(rec)
	if err == nil && len(raw) > MaxRecordBytes && rec.Write != nil {
		w := *rec.Write
		w.Truncated, w.Changes, rec.Values, rec.Write = true, nil, nil, &w
		raw, err = json.Marshal(rec)
	}
	if err != nil {
		return emptyString, fmt.Errorf("encode release record: %w", err)
	}
	if len(raw) > MaxRecordBytes {
		return emptyString, ErrTooLarge
	}
	entry, ok := authz.SignRedisEntry(key, Stream, string(raw))
	if !ok {
		return emptyString, ErrUnsigned
	}
	return entry, nil
}

func Decode(key, entry string) (Record, error) {
	var rec Record
	raw, ok := authz.VerifyRedisEntry(key, Stream, entry)
	if !ok {
		return rec, ErrUnsigned
	}
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return rec, fmt.Errorf("decode release record: %w", err)
	}
	return rec, nil
}
