package images

import (
	"github.com/telark/telark/internal/kcore/constants"
	corev1 "k8s.io/api/core/v1"
)

const reasonOOMKilled = "OOMKilled"

// ObservePod reads only the fields the inventory keeps; ephemeral containers are skipped.
func ObservePod(pod *corev1.Pod) []Observation {
	out := make([]Observation, constants.EmptySliceLength, len(pod.Spec.InitContainers)+len(pod.Spec.Containers))
	out = observe(out, pod.Spec.InitContainers, pod.Status.InitContainerStatuses, true)
	return observe(out, pod.Spec.Containers, pod.Status.ContainerStatuses, false)
}

func observe(out []Observation, containers []corev1.Container, statuses []corev1.ContainerStatus, init bool) []Observation {
	byName := make(map[string]*corev1.ContainerStatus, len(statuses))
	for i := range statuses {
		byName[statuses[i].Name] = &statuses[i]
	}
	for i := range containers {
		o := Observation{Container: containers[i].Name, Init: init, Image: containers[i].Image}
		if s, ok := byName[o.Container]; ok {
			o.ID, o.Resolved = ParseImageID(s.ImageID)
			o.Restarts = int(s.RestartCount)
			o.OOMKilled = oomKilled(s.State) || oomKilled(s.LastTerminationState)
		}
		out = append(out, o)
	}
	return out
}

func oomKilled(state corev1.ContainerState) bool {
	return state.Terminated != nil && state.Terminated.Reason == reasonOOMKilled
}
