package imageusage

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/telark/telark/services/discovery/internal/constants"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

var (
	pulledPattern = regexp.MustCompile(constants.UsagePulledPattern)
	sizePattern   = regexp.MustCompile(constants.UsageImageSizePattern)
)

// timeStarts times each new pod once it is Ready, from its creation to each container's start and to Ready. The
// term's first index only marks the pods it finds, and a container that already restarted is not timed.
func (s *Sampler) timeStarts(fresh map[types.NamespacedName]*podInfo) {
	timed := make(map[types.UID]bool, len(fresh))
	for _, info := range fresh {
		done := s.timed[info.uid] || s.pods == nil
		if !done && !info.ready.IsZero() {
			done = true
			for _, c := range info.containers {
				if acc := s.accumulate(c); acc != nil && c.restarts == constants.DefaultInitValue && !c.running.IsZero() {
					acc.extra.starts = appendTiming(acc.extra.starts, c.running.Sub(info.created))
					acc.extra.ready = appendTiming(acc.extra.ready, info.ready.Sub(info.created))
				}
			}
		}
		if done {
			timed[info.uid] = true
		}
	}
	s.timed = timed
}

// readEvents adds the image pulls and failed probes reported since the last index, each once: the count already added is kept by event UID while
// the event is listed, and the term's first index only takes that count.
func (s *Sampler) readEvents(ctx context.Context, fresh map[types.NamespacedName]*podInfo) error {
	seen := map[types.UID]int32{}
	for _, reason := range []string{constants.UsageEventPulled, constants.UsageEventUnhealthy} {
		err := s.listEvents(ctx, reason, func(ev *corev1.Event) {
			c := eventContainer(fresh, ev)
			if c == nil {
				return
			}
			count := max(ev.Count, constants.DefaultAddValue)
			if ev.Series != nil {
				count = max(count, ev.Series.Count)
			}
			seen[ev.UID] = count
			added := count - s.events[ev.UID]
			if s.pods == nil || added <= constants.DefaultInitValue {
				return
			}
			if acc := s.accumulate(c); acc != nil {
				addEvent(acc, ev, uint64(added))
			}
		})
		if err != nil {
			// The counts of what was added stay, so the next index adds nothing twice.
			s.events = mergeSeen(s.events, seen)
			return err
		}
	}
	s.events = seen
	return nil
}

func mergeSeen(earlier, later map[types.UID]int32) map[types.UID]int32 {
	out := maps.Clone(earlier)
	if out == nil {
		out = map[types.UID]int32{}
	}
	maps.Copy(out, later)
	return out
}

func (s *Sampler) listEvents(ctx context.Context, reason string, fn func(*corev1.Event)) error {
	opts := metav1.ListOptions{FieldSelector: constants.UsageEventReason + reason, Limit: constants.UsageEventPageSize}
	for {
		page, err := s.settings.Kube.CoreV1().Events(metav1.NamespaceAll).List(ctx, opts)
		if err != nil {
			return fmt.Errorf(string(constants.ErrImagesUsageEvents), reason, err)
		}
		for i := range page.Items {
			if page.Items[i].Reason == reason {
				fn(&page.Items[i])
			}
		}
		if page.Continue == constants.EmptyString {
			return nil
		}
		opts.Continue = page.Continue
	}
}

// eventContainer is the indexed container an event names, by the pod's UID so a reused pod name never matches.
func eventContainer(fresh map[types.NamespacedName]*podInfo, ev *corev1.Event) *containerInfo {
	object := ev.InvolvedObject
	info := fresh[types.NamespacedName{Namespace: object.Namespace, Name: object.Name}]
	if object.Kind != constants.UsageEventKindPod || info == nil || info.uid != object.UID {
		return nil
	}
	inner, opened := strings.CutPrefix(object.FieldPath, constants.UsageEventContainerOpen)
	name, closed := strings.CutSuffix(inner, constants.UsageEventContainerClose)
	if !opened || !closed {
		return nil
	}
	return info.containers[name]
}

// addEvent reads the kubelet's message as untrusted text: a pull without a time in range ("already present on
// machine") adds nothing.
func addEvent(acc *accumulator, ev *corev1.Event, added uint64) {
	if ev.Reason == constants.UsageEventUnhealthy {
		acc.extra.probes += added
		return
	}
	took, ok := pullTime(ev.Message)
	if !ok {
		return
	}
	for range added {
		acc.extra.pulls = appendTiming(acc.extra.pulls, took)
	}
	if size, ok := imageSize(ev.Message); ok {
		acc.extra.image = size
	}
}

func pullTime(message string) (time.Duration, bool) {
	match := pulledPattern.FindStringSubmatch(message)
	if match == nil {
		return constants.DefaultInitValue, false
	}
	took, err := time.ParseDuration(match[constants.DefaultAddValue])
	return took, err == nil && took <= constants.UsageMaxPull
}

func imageSize(message string) (uint64, bool) {
	match := sizePattern.FindStringSubmatch(message)
	if match == nil {
		return constants.DefaultInitValue, false
	}
	size, err := strconv.ParseUint(match[constants.DefaultAddValue], constants.IntBase10, constants.IntBitSize64)
	return size, err == nil && size <= constants.UsageMaxImageBytes
}
