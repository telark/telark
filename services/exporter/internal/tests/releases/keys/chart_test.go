package keys_test

import (
	"errors"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases"
	"helm.sh/helm/v4/pkg/chart/common"
	"helm.sh/helm/v4/pkg/chart/common/util"
	"helm.sh/helm/v4/pkg/chart/v2/loader"
	"helm.sh/helm/v4/pkg/engine"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

const (
	repository = "../../../../../../"
	discovery  = "telark-discovery-service"
	exporter   = "telark-exporter-service"
	ownHash    = "my-fingerprint-key"
	ownKey     = "my-value-key"
	keyVolume  = "key"
	documents  = "\n---"
)

// A running pod gets a new key only through a volume mounted as a whole directory.
func TestTheChartMountsKeysAsDirectories(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ value, hash, ownValue, ownHash string }{
		"Telark's Secrets": {value: valueName, hash: hashName},
		"own Secrets":      {value: ownKey, hash: ownHash, ownValue: ownKey, ownHash: ownHash},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mounted := map[string][]string{}
			for name, pod := range pods(t, tc.ownValue, tc.ownHash) {
				dirs, wrong := keyUses(&pod, tc.value, tc.hash)
				if len(wrong) != none {
					t.Errorf("%s does not get a new key while it runs: %v", name, wrong)
				}
				if len(dirs) != none {
					mounted[name] = dirs
				}
			}
			both := []string{releases.HashKeyDir, releases.ValueKeyDir}
			if len(mounted) != two || !slices.Equal(mounted[discovery], both) || !slices.Equal(mounted[exporter], both[one:]) {
				t.Errorf("mounted keys = %v", mounted)
			}
		})
	}
}

func TestAKeyThatStaysOldIsFound(t *testing.T) {
	t.Parallel()
	reference := corev1.LocalObjectReference{Name: valueName}
	secret := corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: valueName}}
	projected := corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{
		Sources: []corev1.VolumeProjection{{Secret: &corev1.SecretProjection{LocalObjectReference: reference}}},
	}}
	for name, tc := range map[string]struct {
		volume    corev1.VolumeSource
		container corev1.Container
	}{
		"subPath":     {secret, corev1.Container{VolumeMounts: []corev1.VolumeMount{{Name: keyVolume, SubPath: "current"}}}},
		"subPathExpr": {projected, corev1.Container{VolumeMounts: []corev1.VolumeMount{{Name: keyVolume, SubPathExpr: "$(KEY)"}}}},
		"env": {container: corev1.Container{Env: []corev1.EnvVar{{ValueFrom: &corev1.EnvVarSource{
			SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: reference},
		}}}}},
		"envFrom": {container: corev1.Container{EnvFrom: []corev1.EnvFromSource{{
			SecretRef: &corev1.SecretEnvSource{LocalObjectReference: reference},
		}}}},
	} {
		pod := corev1.PodSpec{Volumes: []corev1.Volume{{Name: keyVolume, VolumeSource: tc.volume}}}
		inits := pod
		pod.Containers, inits.InitContainers = []corev1.Container{tc.container}, []corev1.Container{tc.container}
		for _, spec := range []corev1.PodSpec{pod, inits} {
			if dirs, wrong := keyUses(&spec, valueName); len(dirs) != none || len(wrong) != one {
				t.Errorf("%s: directories %v, wrong %v", name, dirs, wrong)
			}
		}
	}
}

// objects renders the chart without its subcharts, which a checkout does not have.
func objects(t *testing.T, given map[string]any) ([]string, error) {
	t.Helper()
	loaded, err := loader.Load(path.Join(repository, "charts/telark"))
	if err != nil {
		t.Fatal(err)
	}
	loaded.SetDependencies()
	values, err := util.ToRenderValues(loaded, given,
		common.ReleaseOptions{Name: namespace, Namespace: namespace, IsInstall: true}, common.DefaultCapabilities)
	if err != nil {
		t.Fatal(err)
	}
	files, err := engine.Render(loaded, values)
	var found []string
	for file, text := range files {
		if path.Ext(file) == ".yaml" {
			found = append(found, strings.Split(text, documents)...)
		}
	}
	return found, err
}

func pods(t *testing.T, value, hash string) map[string]corev1.PodSpec {
	t.Helper()
	own := func(name string) map[string]any { return map[string]any{"existingSecret": name} }
	rendered, err := objects(t, map[string]any{"features": map[string]any{"releases": map[string]any{
		"enabled": true, "keys": map[string]any{"value": own(value), "fingerprint": own(hash)},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]corev1.PodSpec{}
	for _, document := range rendered {
		if !strings.Contains(document, "containers:") {
			continue
		}
		// Every kind but a CronJob has its pod where a Deployment has it.
		var object appsv1.Deployment
		var cron batchv1.CronJob
		if err := errors.Join(yaml.Unmarshal([]byte(document), &object), yaml.Unmarshal([]byte(document), &cron)); err != nil {
			t.Fatal(err)
		}
		found[object.Name] = object.Spec.Template.Spec
		if len(object.Spec.Template.Spec.Containers) == none {
			found[object.Name] = cron.Spec.JobTemplate.Spec.Template.Spec
		}
	}
	return found
}

// keyUses gives the directories the Secrets are mounted at, and every use that keeps an old key.
func keyUses(pod *corev1.PodSpec, secretNames ...string) (dirs, wrong []string) {
	var volumes []string
	for _, volume := range pod.Volumes {
		if holds(&volume, secretNames) {
			volumes = append(volumes, volume.Name)
		}
	}
	for _, container := range slices.Concat(pod.InitContainers, pod.Containers) {
		for _, mount := range container.VolumeMounts {
			switch {
			case !slices.Contains(volumes, mount.Name):
			case mount.SubPath+mount.SubPathExpr != noText:
				wrong = append(wrong, "subPath of "+mount.Name)
			default:
				dirs = append(dirs, mount.MountPath)
			}
		}
		wrong = append(wrong, environment(&container, secretNames)...)
	}
	slices.Sort(dirs)
	return dirs, wrong
}

func holds(volume *corev1.Volume, secretNames []string) bool {
	if volume.Secret != nil {
		return slices.Contains(secretNames, volume.Secret.SecretName)
	}
	return volume.Projected != nil && slices.ContainsFunc(volume.Projected.Sources, func(source corev1.VolumeProjection) bool {
		return source.Secret != nil && slices.Contains(secretNames, source.Secret.Name)
	})
}

func environment(container *corev1.Container, secretNames []string) (wrong []string) {
	for _, env := range container.Env {
		if from := env.ValueFrom; from != nil && from.SecretKeyRef != nil && slices.Contains(secretNames, from.SecretKeyRef.Name) {
			wrong = append(wrong, "env "+env.Name)
		}
	}
	for _, from := range container.EnvFrom {
		if from.SecretRef != nil && slices.Contains(secretNames, from.SecretRef.Name) {
			wrong = append(wrong, "envFrom "+from.SecretRef.Name)
		}
	}
	return wrong
}
