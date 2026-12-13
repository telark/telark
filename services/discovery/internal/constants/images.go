package constants

import (
	"time"

	"github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
)

// Image inventory: a leader-gated pass over Running pods; 0 turns it off, any other interval is clamped.
const (
	EnvImagesIntervalSec        = "DISCOVERY_IMAGES_INTERVAL_SEC"
	EnvImagesRetentionHours     = "DISCOVERY_IMAGES_RETENTION_HOURS"
	DefaultImagesIntervalSec    = 300
	DefaultImagesRetentionHours = 168
	ImagesIntervalOff           = 0
	ImagesIntervalMinSec        = 60
	ImagesIntervalMaxSec        = 3600
	ImagesRetentionMinHours     = 1
	ImagesRetentionMaxHours     = 720
	// About 54 KB per pod in passing: 250 is the fallback if a 500-pod page overshoots the memory budget.
	ImagesPodPageSize     = 500
	ImagesReadBatch       = 500
	ImagesPassTimeout     = 3 * time.Minute
	ImagesReadTimeout     = 5 * time.Second
	ImagesRetryAfterSec   = 5
	ImagesRepositoryMax   = 255
	ImagesScanCount       = 500
	ImagesNameParam       = "name"
	ImagesScoreMin        = "-inf"
	ImagesETagFormat      = `"%x"`
	SecondsPerHour        = 3600
	ImagesKindDeployment  = "deployment"
	ImagesKindStatefulSet = "statefulset"
	ImagesKindDaemonSet   = "daemonset"
)

const (
	InfoImagesListed           messages.Message = "images listed"
	InfoImagesRepositoryRead   messages.Message = "image repository read"
	InfoImagesUnavailable      messages.Message = "image inventory unavailable, retry later"
	InfoImagesBadRepository    messages.Message = "name must be a normalized image repository of at most 255 characters"
	InfoImagesNoRepository     messages.Message = "image repository not found"
	InfImagesOff               messages.Message = "[images] inventory off (DISCOVERY_IMAGES_INTERVAL_SEC=0)"
	InfImagesSettings          messages.Message = "[images] inventory every %s, retention %s"
	WarnImagesIntervalClamped  messages.Message = "[images] interval clamped to [%d, %d] seconds"
	WarnImagesRetentionClamped messages.Message = "[images] retention clamped to [%d, %d] hours"
	InfImagesPass              messages.Message = "[images] pass: %d pods, %d containers, %d unresolved, truncated=%t, %dms"
	WarnImagesPassSkipped      messages.Message = "[images] pass skipped, excluded namespaces unreadable: %v"
	WarnImagesPassIncomplete   messages.Message = "[images] pass incomplete, nothing written or pruned: %v"
	WarnImagesReadFailed       messages.Message = "[images] read for %q failed: %v"
	WarnImagesKubeClient       messages.Message = "[images] inventory not started, kube client init failed: %v"
)

const (
	ErrImagesStore       errors.Error = "images store: %w"
	ErrImagesRead        errors.Error = "read image inventory: %w"
	ErrImagesWriteFailed errors.Error = "[images] pass write failed: %v"
)
