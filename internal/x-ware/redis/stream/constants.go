package stream

import (
	"time"

	"github.com/telark/telark/internal/data/errors"
)

const (
	StreamConsumerGroupDeliveryID              = ">"
	StreamStaleClaimMinIdle                    = 5 * time.Minute
	StreamStaleClaimMaxCount                   = 10
	LockDefaultTTL                             = 120 * time.Second
	LockReleaseMaxRetries                      = 3
	LockReleaseRetryDelay                      = 10 * time.Millisecond
	OperationStateTTL                          = 300 * time.Second
	DedupTTL                                   = 60 * time.Second
	ReplicaHeartbeatTTL                        = 30 * time.Second
	ReplicaHeartbeatInterval                   = 10 * time.Second
	LockReleaseFailedMessage      errors.Error = "lock release failed after %d attempts: %s"
	scaleGraceKeyPrefix                        = "grace:scale:"
	dedupKeyPrefix                             = "dedup:"
	operationStateKeyPrefix                    = "operation:"
	dedupValue                                 = "1"
	keySeparator                               = ":"
	streamStartID                              = "0"
	streamNewEntriesID                         = "$"
	autoClaimStartID                           = "0-0"
	busyGroupErr                               = "busygroup"
)
