package pairing

import (
	"cmp"
	"maps"
	"slices"
)

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].at.Before(q[j].at) }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }

func (q *queue) Push(x any) {
	if d, ok := x.(due); ok {
		*q = append(*q, d)
	}
}

func (q *queue) Pop() any {
	old := *q
	last := len(old) - one
	x := old[last]
	old[last] = due{}
	*q = old[:last]
	return x
}

// Groups are visited in a fixed order, so the same input always gives the same entries.
func inOrder(groups map[*group]struct{}) []*group {
	return slices.SortedFunc(maps.Keys(groups), func(a, b *group) int { return a.key.compare(b.key) })
}

func (k objectKey) compare(other objectKey) int {
	return cmp.Or(
		cmp.Compare(k.stream.Namespace, other.stream.Namespace), cmp.Compare(k.stream.Group, other.stream.Group),
		cmp.Compare(k.stream.Resource, other.stream.Resource), cmp.Compare(k.name, other.name),
	)
}
