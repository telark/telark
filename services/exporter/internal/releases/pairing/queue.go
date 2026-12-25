package pairing

import (
	"cmp"
	"container/heap"
	"maps"
	"slices"
	"time"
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

func (q *queue) drain(until time.Time, visit map[*group]struct{}) {
	for q.Len() > none && !(*q)[none].at.After(until) {
		if next, ok := heap.Pop(q).(due); ok {
			visit[next.group] = struct{}{}
		}
	}
}

// Groups are visited oldest write first, as short ticks would: they share the events without an object name.
func inOrder(groups map[*group]struct{}) []*group {
	return slices.SortedFunc(maps.Keys(groups), func(a, b *group) int {
		return cmp.Or(a.since().Compare(b.since()), a.key.compare(b.key))
	})
}

func (g *group) since() time.Time {
	for _, w := range g.writes {
		if !w.frozen {
			return w.at
		}
	}
	return time.Time{}
}

func (k objectKey) compare(other objectKey) int {
	return cmp.Or(
		cmp.Compare(k.stream.Namespace, other.stream.Namespace), cmp.Compare(k.stream.Group, other.stream.Group),
		cmp.Compare(k.stream.Resource, other.stream.Resource), cmp.Compare(k.name, other.name),
	)
}
