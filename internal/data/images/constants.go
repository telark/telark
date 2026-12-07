package images

import "time"

// Discovery owns and writes every key; the analyzer reads images:wc, images:meta and images:moved (its constants mirror these).
const (
	WorkloadKeyPrefix   = "images:wc:"
	RepositoryKeyPrefix = "images:repo:"
	HistoryKeyPrefix    = "images:hist:"
	SummaryKey          = "images:sum"
	MovedKey            = "images:moved"
	MetaKey             = "images:meta"
	MemberSeparator     = "/"
	ContainerPrefix     = "c/"
	InitContainerPrefix = "i/"
	MetaLastPassAt      = "lastPassAt"
	MetaComplete        = "complete"
	MetaExcluded        = "excluded"
)

// Hard bounds: Valkey never evicts, so past a cap the entries with the fewest pods are dropped and the pass is marked truncated.
const (
	MaxRepositories            = 1000
	MaxVersionsPerRepository   = 32
	MaxTagsPerVersion          = 8
	MaxWorkloadRefsPerVersion  = 20
	MaxNamespacesPerRepository = 20
	MaxWorkloadContainers      = 20000
	MaxContainersPerWorkload   = 32
	MaxDigestsPerContainer     = 4
	MaxHistoryEvents           = 50
	MaxMovedEntries            = 10000
	MaxValueBytes              = 8 << 10
	MaxPassBytes               = 16 << 20
	HistoryTTL                 = 30 * 24 * time.Hour
	MovedWindow                = 24 * time.Hour
)
