package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	batchclient "k8s.io/client-go/kubernetes/typed/batch/v1"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"
)

var errCopyJobFailed = errors.New(constants.ErrStorageJobFailed)

// The chart names new claims when the storage class or access mode changes and only mounts them, so the data is
// copied here first: the claims the target's exporter mounts are compared with the ones the running exporter mounts.
func planStorage(ctx context.Context, cfg *action.Configuration, core kubernetes.Interface, installed *releasev1.Release,
	manifest string) (*storageCopy, []check.Result) {
	target, rendered := exporterDeployment(manifest)
	if !rendered {
		return nil, nil
	}
	live, err := core.AppsV1().Deployments(installed.Namespace).Get(ctx, target.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, []check.Result{check.ReadFailed(constants.CheckStorage, constants.ReadExporter, err)}
	}
	moves := storageMoves(target, live)
	if len(moves) == constants.DefaultInitValue {
		return nil, nil
	}
	for _, move := range moves {
		if move.to.claim == constants.EmptyString {
			return nil, []check.Result{check.Fail(constants.CheckStorage, fmt.Sprintf(constants.MsgStorageDropped, move.path, move.from.claim))}
		}
	}
	exporter := runningExporter(cfg, installed, target.Name, moves)
	if exporter == constants.EmptyString {
		return nil, []check.Result{check.Fail(constants.CheckStorage, fmt.Sprintf(constants.MsgStorageUnmanaged, target.Name))}
	}
	plan := &storageCopy{cfg: cfg, core: core, namespace: installed.Namespace, force: forced(installed), name: target.Name,
		exporter: exporter, selector: labels.Set(live.Spec.Selector.MatchLabels).String(), job: copyJob(target, moves)}
	var summary, targets []string
	for _, move := range moves {
		targets = appendNew(targets, move.to.claim)
		summary = appendNew(summary, fmt.Sprintf(constants.MsgStorageMove, move.from.claim, move.to.claim))
	}
	for _, claim := range targets {
		plan.claims = append(plan.claims, document(manifest, constants.KindClaim, claim))
	}
	plan.summary = strings.Join(summary, constants.ListSeparator)
	return plan, []check.Result{check.Warn(constants.CheckStorage, fmt.Sprintf(constants.MsgStorageMoves, plan.summary))}
}

func appendNew(list []string, item string) []string {
	if slices.Contains(list, item) {
		return list
	}
	return append(list, item)
}

// Another kind can type a field differently than a Deployment does, so a document that doesn't decode is skipped.
func exporterDeployment(manifest string) (*appsv1.Deployment, bool) {
	for _, text := range releaseutil.SplitManifests(manifest) {
		var deployment appsv1.Deployment
		if yaml.Unmarshal([]byte(text), &deployment) == nil && deployment.Kind == constants.KindDeployment &&
			deployment.Labels[constants.LabelComponent] == constants.ExporterComponent {
			return &deployment, true
		}
	}
	return nil, false
}

func document(manifest, kind, name string) string {
	for _, text := range releaseutil.SplitManifests(manifest) {
		var head manifestHead
		if yaml.Unmarshal([]byte(text), &head) == nil && head.Kind == kind && head.Metadata.Name == name {
			return text
		}
	}
	return constants.EmptyString
}

// A failed upgrade leaves a last revision the exporter may not run, and applying that one would start the exporter
// on claims the copy hasn't filled: the document comes from a revision that mounts the claims the data leaves.
func runningExporter(cfg *action.Configuration, installed *releasev1.Release, name string, moves []storageMove) string {
	manifests := []string{installed.Manifest}
	if deployed, err := accessor(cfg.Releases.Deployed(constants.ReleaseName)); err == nil {
		manifests = append(manifests, deployed.Manifest())
	}
	for _, manifest := range manifests {
		text := document(manifest, constants.KindDeployment, name)
		var deployment appsv1.Deployment
		if yaml.Unmarshal([]byte(text), &deployment) == nil && text != constants.EmptyString &&
			!slices.ContainsFunc(moves, func(move storageMove) bool { return claimAt(&deployment, move.path).claim != move.from.claim }) {
			return text
		}
	}
	return constants.EmptyString
}

// Matched by path: a volume's name changes with the chart's layout, and one claim can serve several paths.
func storageMoves(target, live *appsv1.Deployment) []storageMove {
	var moves []storageMove
	for _, mount := range mountsOf(target) {
		from, to := claimAt(live, mount.MountPath), claimAt(target, mount.MountPath)
		if from.claim != constants.EmptyString && from.claim != to.claim {
			moves = append(moves, storageMove{path: mount.MountPath, from: from, to: to})
		}
	}
	return moves
}

func mountsOf(deployment *appsv1.Deployment) []corev1.VolumeMount {
	var mounted []corev1.VolumeMount
	for _, container := range deployment.Spec.Template.Spec.Containers {
		mounted = append(mounted, container.VolumeMounts...)
	}
	return mounted
}

func claimAt(deployment *appsv1.Deployment, path string) claimMount {
	for _, mount := range mountsOf(deployment) {
		for _, volume := range deployment.Spec.Template.Spec.Volumes {
			if mount.MountPath == path && volume.Name == mount.Name && volume.PersistentVolumeClaim != nil {
				return claimMount{volume: volume.Name, claim: volume.PersistentVolumeClaim.ClaimName, subPath: mount.SubPath}
			}
		}
	}
	return claimMount{}
}

// The Job runs the target's exporter image, which ships the copy binary, as the exporter's pod would run.
func copyJob(target *appsv1.Deployment, moves []storageMove) *batchv1.Job {
	pod := target.Spec.Template.Spec
	exporter := pod.Containers[constants.DefaultInitValue]
	container := corev1.Container{Name: constants.StorageCopyName, Image: exporter.Image, ImagePullPolicy: exporter.ImagePullPolicy,
		Command: []string{constants.StorageCopyCommand}, Resources: exporter.Resources, SecurityContext: exporter.SecurityContext}
	volumes := make([]corev1.Volume, constants.DefaultInitValue, len(moves)*constants.StorageVolumesPerMove)
	for _, move := range moves {
		previous, source := constants.StoragePreviousPath+move.path, constants.StoragePreviousVolume+move.from.volume
		container.Args = append(container.Args, previous, move.path)
		container.VolumeMounts = append(container.VolumeMounts,
			corev1.VolumeMount{Name: source, MountPath: previous, SubPath: move.from.subPath, ReadOnly: true},
			corev1.VolumeMount{Name: move.to.volume, MountPath: move.path, SubPath: move.to.subPath})
		volumes = withClaim(withClaim(volumes, source, move.from.claim, true), move.to.volume, move.to.claim, false)
	}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{GenerateName: constants.StorageCopyJobPrefix, Namespace: target.Namespace,
			Labels: map[string]string{constants.LabelName: constants.StorageCopyName}},
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr.To[int32](constants.StorageCopyBackoffLimit),
			TTLSecondsAfterFinished: ptr.To[int32](constants.StorageCopyJobTTLSeconds),
			Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever, AutomountServiceAccountToken: ptr.To(false),
				SecurityContext: pod.SecurityContext, ImagePullSecrets: pod.ImagePullSecrets, NodeSelector: pod.NodeSelector,
				Tolerations: pod.Tolerations, Containers: []corev1.Container{container}, Volumes: volumes,
			}},
		},
	}
}

func withClaim(volumes []corev1.Volume, name, claim string, readOnly bool) []corev1.Volume {
	if slices.ContainsFunc(volumes, func(volume corev1.Volume) bool { return volume.Name == name }) {
		return volumes
	}
	return append(volumes, claimVolume(name, claim, readOnly))
}

func claimVolume(name, claim string, readOnly bool) corev1.Volume {
	return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{
		PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: claim, ReadOnly: readOnly}}}
}

// The exporter stays stopped from before the copy until the upgrade starts it on the new claims, so nothing writes
// to either side meanwhile. A failed copy starts it again on the old claims, which still hold everything.
func (s *storageCopy) run(ctx context.Context, stdout io.Writer) error {
	if s == nil {
		return nil
	}
	_, _ = fmt.Fprintf(stdout, constants.MsgStorageCopying, s.summary)
	if err := s.apply(strings.Join(s.claims, constants.DocumentSeparator)); err != nil {
		return fmt.Errorf(constants.ErrStorageClaims, err)
	}
	if err := s.apply(stopped(s.exporter)); err != nil {
		return fmt.Errorf(constants.ErrStorageStop, err)
	}
	if err := s.copy(ctx); err != nil {
		return errors.Join(fmt.Errorf(constants.ErrStorageCopy, err), s.apply(s.exporter))
	}
	_, _ = io.WriteString(stdout, constants.MsgStorageCopied)
	return nil
}

// Applied as Helm applies the release, under its field manager, so the upgrade meets no field another manager owns.
func (s *storageCopy) apply(documents string) error {
	return applyDocuments(s.cfg, s.namespace, s.force, documents)
}

func applyDocuments(cfg *action.Configuration, namespace string, force bool, documents string) error {
	targets, err := cfg.KubeClient.Build(strings.NewReader(documents), false)
	for _, target := range targets {
		err = errors.Join(err, applyObject(target, namespace, force, false))
	}
	return err
}

// The document is one Helm rendered, so it reads back as it was written.
func stopped(exporter string) string {
	object := map[string]any{}
	_ = yaml.Unmarshal([]byte(exporter), &object)
	_ = unstructured.SetNestedField(object, int64(constants.NoReplicas), constants.KeySpec, constants.KeyReplicas)
	scaled, _ := yaml.Marshal(object)
	return string(scaled)
}

func (s *storageCopy) copy(ctx context.Context) error {
	return runCopyJob(ctx, s.core, s.namespace, s.selector, s.job)
}

// The Job starts once the pods the selector names are gone and no running pod mounts a claim it mounts, an earlier
// copy's still ending included, so nothing writes while it copies.
func runCopyJob(ctx context.Context, core kubernetes.Interface, namespace, selector string, copyJob *batchv1.Job) error {
	pods := core.CoreV1().Pods(namespace)
	err := wait.PollUntilContextTimeout(ctx, constants.StoragePollInterval, constants.StorageStopTimeout, true,
		func(ctx context.Context) (bool, error) {
			running, err := pods.List(ctx, metav1.ListOptions{LabelSelector: selector})
			return err == nil && len(running.Items) == constants.DefaultInitValue, err
		})
	claims := claimsOf(copyJob.Spec.Template.Spec.Volumes)
	if err == nil {
		err = unmounted(ctx, pods, claims)
	}
	if err != nil {
		return held(ctx, pods, claims, err)
	}
	jobs := core.BatchV1().Jobs(namespace)
	job, err := jobs.Create(ctx, copyJob, metav1.CreateOptions{})
	if err != nil {
		return err
	}
	err = wait.PollUntilContextTimeout(ctx, constants.StoragePollInterval, constants.StorageCopyTimeout, true,
		func(ctx context.Context) (bool, error) { return copied(ctx, jobs, pods, namespace, job.Name) })
	if err != nil && !errors.Is(err, errCopyJobFailed) {
		// A copy that may still run must end before the exporter starts again. A failed one stays for its logs.
		_ = jobs.Delete(context.WithoutCancel(ctx), job.Name, metav1.DeleteOptions{PropagationPolicy: ptr.To(metav1.DeletePropagationBackground)})
	}
	return err
}

// The Job's volumes are all claims.
func claimsOf(volumes []corev1.Volume) []string {
	claims := make([]string, constants.DefaultInitValue, len(volumes))
	for _, volume := range volumes {
		claims = append(claims, volume.PersistentVolumeClaim.ClaimName)
	}
	return claims
}

func unmounted(ctx context.Context, pods corev1client.PodInterface, claims []string) error {
	return wait.PollUntilContextTimeout(ctx, constants.StoragePollInterval, constants.StorageStopTimeout, true,
		func(ctx context.Context) (bool, error) {
			listed, err := pods.List(ctx, metav1.ListOptions{})
			return err == nil && !slices.ContainsFunc(listed.Items, func(pod corev1.Pod) bool { return mounts(pod, claims) }), err
		})
}

// A wait that ends on its timeout alone names nothing to act on. A list that fails comes back empty.
func held(ctx context.Context, pods corev1client.PodInterface, claims []string, cause error) error {
	listed, _ := pods.List(context.WithoutCancel(ctx), metav1.ListOptions{})
	var names []string
	for _, pod := range listed.Items {
		if mounts(pod, claims) {
			names = append(names, pod.Name)
		}
	}
	if len(names) == constants.DefaultInitValue {
		return cause
	}
	return fmt.Errorf(constants.ErrCopyClaimsHeld, strings.Join(names, constants.ListSeparator), cause)
}

func mounts(pod corev1.Pod, claims []string) bool {
	return pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed &&
		slices.ContainsFunc(pod.Spec.Volumes, func(volume corev1.Volume) bool {
			return volume.PersistentVolumeClaim != nil && slices.Contains(claims, volume.PersistentVolumeClaim.ClaimName)
		})
}

func copied(ctx context.Context, jobs batchclient.JobInterface, pods corev1client.PodInterface, namespace, name string) (bool, error) {
	job, err := jobs.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(job.Status.Conditions, func(condition batchv1.JobCondition) bool {
		return condition.Type == batchv1.JobFailed && condition.Status == corev1.ConditionTrue
	}) {
		return false, fmt.Errorf(constants.ErrStorageJobLogs, errCopyJobFailed, namespace, name)
	}
	if job.Status.Succeeded > constants.DefaultInitValue {
		return true, nil
	}
	return false, pullFailure(ctx, pods, name)
}

// The kubelet retries a pull without end, so a pod that can't pull its image would wait out the whole copy timeout.
func pullFailure(ctx context.Context, pods corev1client.PodInterface, job string) error {
	listed, err := pods.List(ctx, metav1.ListOptions{LabelSelector: labels.Set{batchv1.JobNameLabel: job}.String()})
	if err != nil {
		return err
	}
	for _, pod := range listed.Items {
		for _, status := range pod.Status.ContainerStatuses {
			if waiting := status.State.Waiting; waiting != nil &&
				slices.Contains([]string{constants.ReasonImagePullBackOff, constants.ReasonErrImagePull}, waiting.Reason) {
				return fmt.Errorf(constants.ErrCopyJobPull, pod.Name, status.Name, waiting.Reason, waiting.Message)
			}
		}
	}
	return nil
}

// Helm can fail before it reaches the exporter, which would then stay stopped: it starts again on its old claims.
func (s *storageCopy) recover(ctx context.Context) error {
	if s == nil {
		return nil
	}
	live, err := s.core.AppsV1().Deployments(s.namespace).Get(context.WithoutCancel(ctx), s.name, metav1.GetOptions{})
	if err != nil || ptr.Deref(live.Spec.Replicas, constants.DefaultIncrementValue) != constants.NoReplicas {
		return err
	}
	return s.apply(s.exporter)
}
