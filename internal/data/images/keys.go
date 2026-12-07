package images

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
