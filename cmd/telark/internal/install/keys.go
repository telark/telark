package install

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/telark/telark/cmd/telark/internal/check"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"helm.sh/helm/v4/pkg/action"
	releasev1 "helm.sh/helm/v4/pkg/release/v1"
	releaseutil "helm.sh/helm/v4/pkg/release/v1/util"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"
)

// A release before 0.3.0 runs Bitnami Redis as this StatefulSet. One that can't be read counts as absent, and the
// chart's own guard then decides.
func liveRedis(ctx context.Context, core kubernetes.Interface, namespace string) *appsv1.StatefulSet {
	redis, err := core.AppsV1().StatefulSets(namespace).Get(ctx, constants.RedisName, metav1.GetOptions{})
	if err != nil {
		return nil
	}
	return redis
}

// The chart refuses an upgrade from Redis until its keys are copied, which happens after the dry run: the dry run
// alone passes the opt-out, and only to a chart that reads it.
func probeValues(vals, defaults map[string]any, redis *appsv1.StatefulSet) map[string]any {
	probe := cloneValues(vals)
	if redis != nil && valueAt(defaults, constants.KeyApp, constants.KeyUpgrade, constants.KeyStartValkeyEmpty) != nil {
		setValue(probe, true, constants.KeyApp, constants.KeyUpgrade, constants.KeyStartValkeyEmpty)
	}
	return probe
}

// Valkey can't read Redis' files and starts on a new claim, so a Job copies the keys by commands into that claim
// before the upgrade. The services that use Redis stay stopped from the copy until the upgrade starts them on Valkey.
func planKeys(cfg *action.Configuration, core kubernetes.Interface, installed *releasev1.Release, manifest string,
	redis *appsv1.StatefulSet, vals map[string]any) (*keyCopy, []check.Result) {
	claim := document(manifest, constants.KindClaim, constants.ValkeyName)
	if redis == nil || claim == constants.EmptyString {
		return nil, nil
	}
	if empty, set := valueAt(vals, constants.KeyApp, constants.KeyUpgrade, constants.KeyStartValkeyEmpty).(bool); set && empty {
		return nil, []check.Result{check.Warn(constants.CheckKeys, constants.MsgKeysStartEmpty)}
	}
	server := document(manifest, constants.KindDeployment, constants.ValkeyName)
	var valkey appsv1.Deployment
	_ = yaml.Unmarshal([]byte(server), &valkey)
	exporter, rendered := exporterDeployment(manifest)
	clients, password := redisClients(installed.Manifest)
	if len(valkey.Spec.Template.Spec.Containers) == constants.DefaultInitValue || !rendered || password == nil {
		return nil, []check.Result{check.Fail(constants.CheckKeys, constants.MsgKeysUnmanaged)}
	}
	plan := &keyCopy{cfg: cfg, core: core, namespace: installed.Namespace, force: forced(installed), claim: claim, valkey: server,
		clients: clients, installed: installed.Manifest, source: redis.UID, job: keyJob(&valkey, exporter, *password)}
	return plan, []check.Result{check.Warn(constants.CheckKeys, constants.MsgKeysMove)}
}

// The services that use Redis carry the label its NetworkPolicy admits, and each reads the password from the Secret.
func redisClients(manifest string) (names []string, password *corev1.EnvVar) {
	for _, text := range releaseutil.SplitManifests(manifest) {
		var deployment appsv1.Deployment
		if yaml.Unmarshal([]byte(text), &deployment) != nil || deployment.Kind != constants.KindDeployment ||
			deployment.Spec.Template.Labels[constants.RedisClientLabel] != constants.LabelTrue {
			continue
		}
		names = append(names, deployment.Name)
		for _, variable := range deployment.Spec.Template.Spec.Containers[constants.DefaultInitValue].Env {
			if variable.Name == constants.EnvRedisPassword {
				password = &variable
			}
		}
	}
	return names, password
}

// The target's Valkey image serves the new claim to the pod alone, as a sidecar stopped once the copy ends, and the
// exporter's image fills it from Redis. The pull secrets are the exporter's: the Valkey chart mangles {name: ...}.
func keyJob(valkey, exporter *appsv1.Deployment, password corev1.EnvVar) *batchv1.Job {
	pod := valkey.Spec.Template.Spec
	server, copier := pod.Containers[constants.DefaultInitValue], exporter.Spec.Template.Spec.Containers[constants.DefaultInitValue]
	data := corev1.VolumeMount{Name: constants.KeyCopyVolume, MountPath: constants.KeyCopyDataPath}
	for _, volume := range pod.Volumes {
		if volume.PersistentVolumeClaim == nil || volume.PersistentVolumeClaim.ClaimName != constants.ValkeyName {
			continue
		}
		for _, mount := range server.VolumeMounts {
			if mount.Name == volume.Name {
				data = mount
			}
		}
	}
	probe := &corev1.Probe{PeriodSeconds: constants.KeyCopyProbeSeconds, FailureThreshold: constants.KeyCopyProbeFailures,
		ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{constants.ValkeyCLI, constants.ValkeyPing}}}}
	served := []string{constants.ValkeyDirFlag, data.MountPath, constants.ValkeyBindFlag, constants.ValkeyLoopback,
		constants.ValkeyAppendOnlyFlag, constants.ValkeyYes, constants.ValkeySaveFlag, constants.EmptyString}
	sidecar := corev1.Container{Name: constants.ValkeyComponent, Image: server.Image, ImagePullPolicy: server.ImagePullPolicy,
		Command: []string{constants.ValkeyServer}, Args: served,
		RestartPolicy: ptr.To(corev1.ContainerRestartPolicyAlways), StartupProbe: probe, Resources: server.Resources,
		SecurityContext: server.SecurityContext, VolumeMounts: []corev1.VolumeMount{data}}
	container := corev1.Container{Name: constants.KeyCopyName, Image: copier.Image, ImagePullPolicy: copier.ImagePullPolicy,
		Command: []string{constants.KeyCopyCommand}, Args: []string{constants.RedisAddress, constants.KeyCopyTarget},
		Env: []corev1.EnvVar{password}, Resources: copier.Resources, SecurityContext: copier.SecurityContext}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{GenerateName: constants.KeyCopyJobPrefix, Namespace: valkey.Namespace,
			Labels: map[string]string{constants.LabelName: constants.KeyCopyName}},
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr.To[int32](constants.StorageCopyBackoffLimit),
			TTLSecondsAfterFinished: ptr.To[int32](constants.StorageCopyJobTTLSeconds),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{
					constants.LabelName: constants.KeyCopyName, constants.RedisClientLabel: constants.LabelTrue}},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever, AutomountServiceAccountToken: ptr.To(false),
					SecurityContext: pod.SecurityContext, ImagePullSecrets: exporter.Spec.Template.Spec.ImagePullSecrets,
					NodeSelector: pod.NodeSelector, Tolerations: pod.Tolerations,
					InitContainers: []corev1.Container{sidecar}, Containers: []corev1.Container{container},
					Volumes: []corev1.Volume{claimVolume(data.Name, constants.ValkeyName, false)},
				}},
		},
	}
}

// A failed copy starts the services again on Redis, which still holds everything, and the next run empties the
// claim before it copies.
func (k *keyCopy) run(ctx context.Context, stdout io.Writer) error {
	if k == nil {
		return nil
	}
	_, _ = io.WriteString(stdout, constants.MsgKeysCopying)
	if err := applyDocuments(k.cfg, k.namespace, k.force, k.claim); err != nil {
		return fmt.Errorf(constants.ErrKeysClaim, err)
	}
	err := k.stop()
	if err == nil {
		err = k.stopValkey(ctx)
	}
	if err == nil {
		err = runCopyJob(ctx, k.core, k.namespace, constants.KeyCopyClients, k.job)
	}
	if err == nil {
		err = k.mark(ctx)
	}
	if err != nil {
		return errors.Join(fmt.Errorf(constants.ErrKeysCopy, err), k.restore(ctx))
	}
	_, _ = io.WriteString(stdout, constants.MsgKeysCopied)
	return nil
}

func (k *keyCopy) stop() error {
	var err error
	for _, name := range k.clients {
		err = errors.Join(err, applyDocuments(k.cfg, k.namespace, k.force, stopped(document(k.installed, constants.KindDeployment, name))))
	}
	return err
}

// Helm deletes nothing after a failed rollback to a release before Valkey, so a Valkey can still serve the claim, and
// two servers appending to one AOF corrupt it. The upgrade starts it again on the copy, and a failed copy leaves it stopped.
func (k *keyCopy) stopValkey(ctx context.Context) error {
	_, err := k.core.AppsV1().Deployments(k.namespace).Get(ctx, constants.ValkeyName, metav1.GetOptions{})
	if err == nil {
		err = applyDocuments(k.cfg, k.namespace, k.force, stopped(k.valkey))
	}
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

// The chart's guard lets the upgrade through once the claim names the Redis it was filled from: a rollback
// re-creates the StatefulSet under a new UID, so an upgrade after one copies again.
func (k *keyCopy) mark(ctx context.Context) error {
	return k.patchClaim(ctx, fmt.Sprintf(constants.KeyCopyMarkPatch, constants.CopiedFromAnnotation, k.source))
}

func (k *keyCopy) patchClaim(ctx context.Context, patch string) error {
	_, err := k.core.CoreV1().PersistentVolumeClaims(k.namespace).Patch(ctx, constants.ValkeyName, types.MergePatchType,
		[]byte(patch), metav1.PatchOptions{})
	return err
}

// The services write to Redis again, so the copy is stale: without its mark a plain helm upgrade can't start Valkey on it.
func (k *keyCopy) restore(ctx context.Context) error {
	if k == nil {
		return nil
	}
	var unmarked error
	if err := k.patchClaim(context.WithoutCancel(ctx), fmt.Sprintf(constants.KeyCopyUnmarkPatch, constants.CopiedFromAnnotation)); err != nil {
		unmarked = fmt.Errorf(constants.ErrKeysUnmark, k.namespace, err)
	}
	return errors.Join(unmarked, k.start(ctx, k.installed))
}

// Helm restores a replica count only where the chart renders one, and an autoscaled Deployment has none: each
// service still stopped is applied again from the manifest, the release's own after a failure and the upgrade's after it.
func (k *keyCopy) start(ctx context.Context, manifest string) error {
	if k == nil {
		return nil
	}
	var err error
	for _, name := range k.clients {
		live, readErr := k.core.AppsV1().Deployments(k.namespace).Get(context.WithoutCancel(ctx), name, metav1.GetOptions{})
		if apierrors.IsNotFound(readErr) {
			continue
		}
		if readErr != nil || ptr.Deref(live.Spec.Replicas, constants.DefaultIncrementValue) != constants.NoReplicas {
			err = errors.Join(err, readErr)
			continue
		}
		err = errors.Join(err, applyDocuments(k.cfg, k.namespace, k.force, document(manifest, constants.KindDeployment, name)))
	}
	return err
}
