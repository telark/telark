package images

import (
	"context"
	"fmt"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/constants"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// readings lists what metrics-server reports, best effort: a pass without it still writes the inventory.
func (c *Collector) readings(ctx context.Context) map[types.NamespacedName]map[string]imagedata.Resources {
	if c.settings.Metrics == nil {
		return nil
	}
	list, err := c.settings.Metrics.MetricsV1beta1().PodMetricses(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		c.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnImagesUsageUnread), err))
		return nil
	}
	out := make(map[types.NamespacedName]map[string]imagedata.Resources, len(list.Items))
	for i := range list.Items {
		containers := make(map[string]imagedata.Resources, len(list.Items[i].Containers))
		for _, used := range list.Items[i].Containers {
			containers[used.Name] = resources(used.Usage)
		}
		out[types.NamespacedName{Namespace: list.Items[i].Namespace, Name: list.Items[i].Name}] = containers
	}
	return out
}

func resources(list corev1.ResourceList) imagedata.Resources {
	return imagedata.Resources{CPUMillis: list.Cpu().MilliValue(), MemoryBytes: list.Memory().Value()}
}

// measure adds one container's reading, and the requests and limits its spec sets, to the version it runs and its
// repository.
func (a *aggregate) measure(pod *corev1.Pod, container string, init bool, into ...*usageAgg) {
	used, read := a.readings[types.NamespacedName{Namespace: pod.Namespace, Name: pod.Name}][container]
	if !read {
		return
	}
	specs := pod.Spec.Containers
	if init {
		specs = pod.Spec.InitContainers
	}
	for _, u := range into {
		u.containers += constants.DefaultAddValue
		u.used.CPUMillis += used.CPUMillis
		u.used.MemoryBytes += used.MemoryBytes
		for i := range specs {
			if specs[i].Name == container {
				u.requests.add(resources(specs[i].Resources.Requests))
				u.limits.add(resources(specs[i].Resources.Limits))
			}
		}
	}
}

func (r *resourceAgg) add(set imagedata.Resources) {
	if set.CPUMillis > constants.DefaultInitValue {
		r.sum.CPUMillis += set.CPUMillis
		r.cpuSet += constants.DefaultAddValue
	}
	if set.MemoryBytes > constants.DefaultInitValue {
		r.sum.MemoryBytes += set.MemoryBytes
		r.memorySet += constants.DefaultAddValue
	}
}

func (r *resourceAgg) average() imagedata.Resources {
	return imagedata.Resources{CPUMillis: per(r.sum.CPUMillis, r.cpuSet), MemoryBytes: per(r.sum.MemoryBytes, r.memorySet)}
}

func per(sum int64, n int) int64 {
	if n == constants.DefaultInitValue {
		return constants.DefaultInitValue
	}
	return sum / int64(n)
}

func (u *usageAgg) version() *imagedata.VersionUsage {
	if u.containers == constants.DefaultInitValue {
		return nil
	}
	return &imagedata.VersionUsage{
		Containers: u.containers,
		Used: imagedata.Resources{
			CPUMillis: per(u.used.CPUMillis, u.containers), MemoryBytes: per(u.used.MemoryBytes, u.containers),
		},
		Requests: u.requests.average(), Limits: u.limits.average(),
	}
}
