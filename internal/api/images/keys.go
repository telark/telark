package images

import "strings"

func WorkloadMember(namespace, kind, name string) string {
	return namespace + MemberSeparator + kind + MemberSeparator + name
}

func WorkloadKey(namespace, kind, name string) string {
	return WorkloadKeyPrefix + WorkloadMember(namespace, kind, name)
}

func RepositoryKey(repository string) string {
	return RepositoryKeyPrefix + repository
}

func HistoryKey(repository string) string {
	return HistoryKeyPrefix + repository
}

func ContainerField(container string, init bool) string {
	if init {
		return InitContainerPrefix + container
	}
	return ContainerPrefix + container
}

func RegistryField(repository, digest string) string {
	return repository + RegistryFieldSeparator + digest
}

// A series is one container of one workload on one digest; none of its parts can hold the separator.
func SeriesID(repository, digest, namespace, kind, name, container string) string {
	return repository + SeriesSeparator + digest + SeriesSeparator + namespace + SeriesSeparator + kind + SeriesSeparator +
		name + SeriesSeparator + container
}

func UsageHourlyKey(series string) string {
	return UsageHourlyKeyPrefix + series
}

func UsageDailyKey(series string) string {
	return UsageDailyKeyPrefix + series
}

func UsageExtraKey(series string) string {
	return UsageExtraKeyPrefix + series
}

func UsageRepositoryKey(repository string) string {
	return UsageRepositoryKeyPrefix + repository
}

func ComparisonKey(namespace, kind, name string) string {
	return ComparisonKeyPrefix + WorkloadMember(namespace, kind, name)
}

// ValidDigest holds for a sha256 digest in the registry's form: the only kind the reader verifies content against.
func ValidDigest(digest string) bool {
	hex, ok := strings.CutPrefix(digest, DigestPrefix)
	return ok && len(hex) == DigestHexLength && !strings.ContainsFunc(hex, func(r rune) bool {
		return !strings.ContainsRune(hexDigits, r)
	})
}
