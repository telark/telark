package releases

import (
	"slices"
	"strconv"
	"time"

	"github.com/telark/telark/internal/x-ware/authz"
)

// NextEpoch is higher than every epoch given and than all made earlier, also those a restored volume no longer knows.
func NextEpoch(now time.Time, used ...uint64) uint64 {
	return max(uint64(max(now.UnixMilli(), none)), slices.Max(append(used, none))+1)
}

// EncodeEpoch signs what the exporter publishes under EpochKey.
func EncodeEpoch(key string, epoch uint64) (string, error) {
	entry, ok := authz.SignRedisEntry(key, EpochKey, strconv.FormatUint(epoch, decimal))
	if !ok {
		return emptyString, ErrUnsigned
	}
	return entry, nil
}

func DecodeEpoch(key, entry string) (uint64, error) {
	raw, ok := authz.VerifyRedisEntry(key, EpochKey, entry)
	if !ok {
		return none, ErrUnsigned
	}
	epoch, err := strconv.ParseUint(raw, decimal, epochBits)
	if err != nil {
		return none, ErrMalformed
	}
	return epoch, nil
}
