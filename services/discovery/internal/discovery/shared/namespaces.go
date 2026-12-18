package shared

import (
	"cmp"
	"slices"

	"github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func BuildNamespaceItems(nsCounts map[string]int) []application.NamespaceEntry {
	items := make([]application.NamespaceEntry, constants.DefaultInitValue, len(nsCounts))
	for ns, count := range nsCounts {
		items = append(items, application.NamespaceEntry{Name: ns, ResourceCount: count})
	}
	slices.SortFunc(items, func(a, b application.NamespaceEntry) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return items
}
