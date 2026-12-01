package install

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	redisClients  = "redisClients=true"
	valkeyEnabled = "valkey.enabled=true"
	startEmpty    = "app.upgrade.startValkeyEmpty=true"
	pullSecret    = "pullSecret=regcred"
	redisSet      = "telark-redis-master"
	redisUID      = "0b0f6d5c-redis"
	statefulSets  = "statefulsets"
	valkeyClaim   = "telark-valkey"
	authName      = "telark-auth-service"
	retiredName   = "telark-retired-service"
	keysJob       = "telark-redis-copy-00001"
	valkeyPod     = "telark-valkey-7c9d5b6f4-q8x2m"
	copyPod       = "telark-redis-copy-00000-k4p7z"
	pods          = "pods"
	valkeyPatch   = "PATCH deployments.apps/" + valkeyClaim
	claimPatch    = "PATCH persistentvolumeclaims/" + valkeyClaim
	copiedFrom    = "telark.io/redis-copied-from"
	unset         = "<nil>"
	space         = " "
	valkeyUser    = int64(1000)
	keysLine      = "Valkey replaces Redis"
	keysMove      = "‼ Valkey replaces Redis on a new claim (telark-valkey): the services stop while a Job copies the keys, before the upgrade\n"
	keysCopying   = "Copying the keys from Redis to Valkey.\n"
	keysCopied    = "Copied the keys: the old claim (redis-data-telark-redis-master-0) is kept.\n"
	keysRetry     = "Error: copy the keys to Valkey (the services run again on Redis, and telark upgrade retries the copy): "
	keysEmpty     = "‼ Valkey starts empty (app.upgrade.startValkeyEmpty): insights, notifications, pending invites, " +
		"enrollment links and queued webhooks are lost\n"
	keysUnmanaged = "× The release runs Redis, but its manifest names no service that reads the Redis password or the target " +
		"renders no exporter, so the keys can't be copied: start Valkey empty with --set app.upgrade.startValkeyEmpty=true\n"
)

// A release before 0.3.0: three services on Redis, one of them autoscaled (no replica count) and one the upgrade drops.
func onRedis(t *testing.T, args ...string) (cluster *testutil.FakeCluster, kubeconfig string) {
	t.Helper()
	cluster, kubeconfig = released(t, previous, append([]string{setFlag, redisClients}, args...)...)
	redis := testutil.StatefulSet(namespace, redisSet, target)
	redis.UID = redisUID
	cluster.Add(t, redis)
	return cluster, kubeconfig
}

func toValkey(t *testing.T, cluster *testutil.FakeCluster, kubeconfig string, stdout *testutil.Stream) <-chan testutil.Result {
	t.Helper()
	done := testutil.Start(t, stdout, upgradeCommand, kubeconfigFlag, kubeconfig, versionFlag, current, setFlag, valkeyEnabled)
	testutil.Equal(t, "job name", cluster.Created(t, jobs), keysJob)
	return done
}

// A failed helm rollback to a release before Valkey deletes nothing: its Valkey still serves the claim, beside the pod
// of a copy that failed earlier.
func leftValkey() []runtime.Object {
	valkey := testutil.Deployment(namespace, valkeyClaim, valkeyClaim, next, "docker.io/valkey/valkey:9.1.3")
	valkey.Labels["app.kubernetes.io/managed-by"] = "Helm"
	valkey.Annotations = map[string]string{"meta.helm.sh/release-name": "telark", "meta.helm.sh/release-namespace": namespace}
	volume := corev1.Volume{Name: "valkey-data", VolumeSource: corev1.VolumeSource{
		PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: valkeyClaim}}}
	pod := func(name string, phase corev1.PodPhase) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec: corev1.PodSpec{Volumes: []corev1.Volume{volume}}, Status: corev1.PodStatus{Phase: phase}}
	}
	return []runtime.Object{valkey, pod(valkeyPod, corev1.PodRunning), pod(copyPod, corev1.PodFailed)}
}

func replicasOf(cluster *testutil.FakeCluster, name string) string {
	count, _, _ := unstructured.NestedFieldNoCopy(cluster.Find(deployments, name), keySpec, "replicas")
	return fmt.Sprint(count)
}

func marked(cluster *testutil.FakeCluster) string {
	for _, write := range cluster.Writes() {
		if uid := stringMap(write.Object, "annotations")[copiedFrom]; write.Request == claimPatch && uid != "" {
			return uid
		}
	}
	return ""
}

func TestUpgradeCopiesTheKeysBeforeValkeyReplacesRedis(t *testing.T) {
	cluster, kubeconfig := onRedis(t, setFlag, exporterEnabled, setFlag, pullSecret)
	var stdout testutil.Stream
	done := toValkey(t, cluster, kubeconfig, &stdout)
	for _, name := range []string{exporterName, authName, retiredName} {
		testutil.Equal(t, name+" replicas", replicasOf(cluster, name), stopped)
	}
	testutil.Equal(t, "claim's owner", stringMap(cluster.Find(claims, valkeyClaim), "labels")["app.kubernetes.io/managed-by"], "Helm")
	testutil.Equal(t, "marked before the copy", marked(cluster), "")
	template, _, _ := unstructured.NestedMap(cluster.Find(jobs, keysJob), keySpec, "template")
	var pod corev1.PodTemplateSpec
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(template, &pod); err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "admitted by Redis' NetworkPolicy", pod.Labels["telark-redis-client"], "true")
	sidecar, copier := pod.Spec.InitContainers[none], pod.Spec.Containers[none]
	testutil.Equal(t, "sidecar image", sidecar.Image, "docker.io/valkey/valkey:9.1.3")
	testutil.Equal(t, "sidecar command", strings.Join(append(sidecar.Command, sidecar.Args...), space),
		"valkey-server --dir /data --bind 127.0.0.1 --appendonly yes --save ")
	testutil.Equal(t, "sidecar stops with the copy", *sidecar.RestartPolicy, corev1.ContainerRestartPolicyAlways)
	testutil.Equal(t, "sidecar probe", strings.Join(sidecar.StartupProbe.Exec.Command, space), "valkey-cli ping")
	testutil.Equal(t, "sidecar mount", sidecar.VolumeMounts[none].MountPath+space+sidecar.VolumeMounts[none].SubPath, "/data keys")
	testutil.Equal(t, "target", pod.Spec.Volumes[none].PersistentVolumeClaim.ClaimName, valkeyClaim)
	testutil.Equal(t, "runs as", *pod.Spec.SecurityContext.RunAsUser, valkeyUser)
	testutil.Equal(t, "the exporter's pull secrets", fmt.Sprint(pod.Spec.ImagePullSecrets), "[{regcred}]")
	testutil.Equal(t, "image", copier.Image, "ghcr.io/telark/exporter:"+current)
	testutil.Equal(t, "command", strings.Join(append(copier.Command, copier.Args...), space),
		"/app/copy-keys telark-redis-master:6379 127.0.0.1:6379")
	testutil.Equal(t, "password", copier.Env[none].Name+space+copier.Env[none].ValueFrom.SecretKeyRef.Name, "REDIS_PASSWORD telark-redis-secret")
	cluster.SetStatus(t, jobs, keysJob, map[string]any{"succeeded": succeeded})
	result := testutil.Wait(t, done)
	testutil.Equal(t, stderrLabel, result.Stderr, waitingMessage)
	testutil.Equal(t, codeLabel, result.Code, passed)
	for _, part := range []string{keysMove, keysCopying + keysCopied + "Upgraded Telark to 0.2.1"} {
		testutil.Contains(t, stdoutLabel, stdout.String(), part)
	}
	testutil.Equal(t, "claim names the Redis it was filled from", marked(cluster), redisUID)
	testutil.Equal(t, replicasLabel, replicasOf(cluster, exporterName), running)
	testutil.Equal(t, "autoscaled replicas", replicasOf(cluster, authName), unset)
	testutil.Equal(t, "dropped service", cluster.Find(deployments, retiredName) == nil, true)
	// Helm deletes the StatefulSet with the upgrade, which the fake leaves to the test.
	cluster.Remove(t, statefulSets, redisSet)
	again := upgrade(t, kubeconfig, current, dryRunFlag)
	testutil.Equal(t, "second upgrade", strings.Contains(again.Stdout, keysLine), false)
	testutil.Equal(t, codeLabel, again.Code, passed)
}

func TestUpgradeDryRunNamesTheKeyCopy(t *testing.T) {
	cluster, kubeconfig := onRedis(t, setFlag, exporterEnabled)
	result := upgrade(t, kubeconfig, current, dryRunFlag, setFlag, valkeyEnabled)
	testutil.Contains(t, stdoutLabel, result.Stdout, keysMove)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, replicasLabel, replicasOf(cluster, exporterName), running)
	testutil.Equal(t, "no claim", cluster.Find(claims, valkeyClaim) == nil, true)
}

func TestUpgradeWithoutAKeyCopy(t *testing.T) {
	cases := map[string]storageCase{
		"Valkey starts empty":           {installed: []string{setFlag, exporterEnabled}, args: []string{setFlag, startEmpty}, line: keysEmpty},
		"a target without the exporter": {code: failed, line: keysUnmanaged},
		"a release with nothing on Redis": {
			installed: []string{setFlag, exporterEnabled, setFlag, "redisClients=false"}, code: failed, line: keysUnmanaged,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := onRedis(t, c.installed...)
			result := upgrade(t, kubeconfig, current, append([]string{setFlag, valkeyEnabled}, c.args...)...)
			testutil.Contains(t, stdoutLabel, result.Stdout, c.line)
			testutil.Equal(t, "names a copy", strings.Contains(result.Stdout, keysLine), false)
			testutil.Equal(t, codeLabel, result.Code, c.code)
			testutil.Equal(t, "no copy", cluster.Find(jobs, keysJob) == nil, true)
		})
	}
}

// A Redis the caller can't read counts as absent: the dry run goes without the opt-out, and the chart's guard decides.
func TestUpgradeLeavesAnUnreadableRedisToTheChart(t *testing.T) {
	cluster, kubeconfig := onRedis(t)
	cluster.Refuse("GET statefulsets.apps/"+redisSet, http.StatusForbidden)
	result := upgrade(t, kubeconfig, current, setFlag, valkeyEnabled)
	testutil.Contains(t, stdoutLabel, result.Stdout, "× The server refuses the upgrade (dry run): ")
	testutil.Equal(t, "names a copy", strings.Contains(result.Stdout, keysLine), false)
	testutil.Equal(t, codeLabel, result.Code, failed)
	testutil.Equal(t, secondLabel, cluster.Find(secrets, secondRelease) == nil, true)
}

// Helm never reads a Deployment it only deletes, so the upgrade goes through and the read after it fails.
func TestUpgradeNamesAServiceItCouldNotStartAgain(t *testing.T) {
	cluster, kubeconfig := onRedis(t, setFlag, exporterEnabled)
	var stdout testutil.Stream
	done := toValkey(t, cluster, kubeconfig, &stdout)
	cluster.Refuse("GET deployments.apps/"+retiredName, http.StatusInternalServerError)
	cluster.SetStatus(t, jobs, keysJob, map[string]any{"succeeded": succeeded})
	result := testutil.Wait(t, done)
	testutil.Contains(t, stderrLabel, result.Stderr,
		"Error: the upgrade is through, but a service the copy stopped didn't start again (kubectl scale it back): ")
	testutil.Equal(t, codeLabel, result.Code, failed)
	testutil.Equal(t, secondLabel, status(cluster, secondRelease), deployed)
}

func TestUpgradeStopsBeforeTheKeyCopy(t *testing.T) {
	cases := map[string]stopCase{
		"a claim the server refuses":      {change: claimPatch, stderr: "Error: create Valkey's claim: "},
		"a service that can't be stopped": {change: "PATCH deployments.apps/" + authName, stderr: keysRetry},
		"pods that can't be listed":       {refused: "GET pods/", stderr: keysRetry},
		"a Valkey that can't be stopped":  {objects: leftValkey(), change: valkeyPatch, stderr: keysRetry},
		"a Job the server refuses":        {refused: "POST jobs.batch/", stderr: keysRetry},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := onRedis(t, setFlag, exporterEnabled)
			cluster.Add(t, c.objects...)
			if c.refused != "" {
				cluster.Refuse(c.refused, http.StatusForbidden)
			}
			if c.change != "" {
				cluster.RefuseChange(c.change, http.StatusForbidden)
			}
			result := upgrade(t, kubeconfig, current, setFlag, valkeyEnabled)
			testutil.Contains(t, stderrLabel, result.Stderr, c.stderr)
			testutil.Equal(t, codeLabel, result.Code, failed)
			testutil.Equal(t, replicasLabel, replicasOf(cluster, exporterName), running)
			testutil.Equal(t, "retired replicas", replicasOf(cluster, retiredName), running)
			testutil.Equal(t, secondLabel, cluster.Find(secrets, secondRelease) == nil, true)
		})
	}
}

// Two servers appending to one AOF corrupt it, and the upgrade restarts no Valkey whose Deployment it doesn't change.
func TestUpgradeStopsTheValkeyAFailedRollbackLeft(t *testing.T) {
	cases := map[string]struct {
		status map[string]any
		code   int
		valkey string
	}{
		"a copy": {status: map[string]any{"succeeded": succeeded}, code: passed, valkey: running},
		"a failed copy": {
			status: map[string]any{"conditions": []any{map[string]any{"type": "Failed", "status": "True"}}}, code: failed, valkey: stopped,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := onRedis(t, setFlag, exporterEnabled)
			cluster.Add(t, leftValkey()...)
			var stdout testutil.Stream
			done := testutil.Start(t, &stdout, upgradeCommand, kubeconfigFlag, kubeconfig, versionFlag, current, setFlag, valkeyEnabled)
			testutil.Eventually(t, "Valkey stopped", func() bool { return replicasOf(cluster, valkeyClaim) == stopped })
			testutil.Equal(t, "a copy while Valkey serves the claim", cluster.Find(jobs, keysJob) == nil, true)
			cluster.Remove(t, pods, valkeyPod)
			testutil.Equal(t, "job name", cluster.Created(t, jobs), keysJob)
			cluster.SetStatus(t, jobs, keysJob, c.status)
			result := testutil.Wait(t, done)
			testutil.Equal(t, codeLabel, result.Code, c.code)
			testutil.Equal(t, "Valkey replicas", replicasOf(cluster, valkeyClaim), c.valkey)
			testutil.Equal(t, replicasLabel, replicasOf(cluster, exporterName), running)
		})
	}
}

func TestUpgradeAfterTheKeyCopyFails(t *testing.T) {
	failedJob := map[string]any{"conditions": []any{map[string]any{"type": "Failed", "status": "True"}}}
	done := map[string]any{"succeeded": succeeded}
	cases := map[string]struct {
		status   map[string]any
		refused  string
		change   string
		stderr   string
		exporter string
	}{
		"a failed Job": {
			status: failedJob, stderr: keysRetry + "the copy Job failed: read kubectl logs -n telark job/" + keysJob, exporter: running,
		},
		"a claim that can't be marked": {
			status: done, change: claimPatch, exporter: running,
			stderr: "\nunmark the claim before a plain helm upgrade (kubectl annotate pvc telark-valkey -n telark telark.io/redis-copied-from-): ",
		},
		"a failed upgrade": {status: done, refused: "POST secrets/", stderr: "Error: upgrade: ", exporter: running},
		"a service that can't be read after a failed upgrade": {
			status: done, refused: "GET deployments.apps/" + authName, stderr: "Error: upgrade: ", exporter: running,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := onRedis(t, setFlag, exporterEnabled)
			var stdout testutil.Stream
			wait := toValkey(t, cluster, kubeconfig, &stdout)
			if c.refused != "" {
				cluster.Refuse(c.refused, http.StatusInternalServerError)
			}
			if c.change != "" {
				cluster.RefuseChange(c.change, http.StatusForbidden)
			}
			cluster.SetStatus(t, jobs, keysJob, c.status)
			result := testutil.Wait(t, wait)
			testutil.Contains(t, stderrLabel, result.Stderr, c.stderr)
			testutil.Equal(t, codeLabel, result.Code, failed)
			testutil.Equal(t, replicasLabel, replicasOf(cluster, exporterName), c.exporter)
			testutil.Equal(t, secondLabel, status(cluster, secondRelease) == deployed, false)
			// The services write to Redis again, so a plain helm upgrade must not take the copy as current.
			testutil.Equal(t, "claim still marked", stringMap(cluster.Find(claims, valkeyClaim), "annotations")[copiedFrom], "")
		})
	}
}

const (
	movedScalars = 3
	keyRedis     = "redis"
	keyMaster    = "master"
	valkeyKeys   = "valkeyKeys"
	redisLine    = "The release's redis."
	redisMoved   = "✔ The release's redis.master.%s (%s) moves to valkey.%s, its name in the Valkey chart since 0.3.0\n"
	redisBlock   = "✔ The release's redis.master.%s moves to valkey.%s, its name in the Valkey chart since 0.3.0\n"
	redisRefused = "redis.%s: a value of the Bitnami Redis chart"
	chartKeys    = `{"persistence":{"size":"2Gi","storageClass":""}}`
	movedKeys    = `{"affinity":{"nodeAffinity":{"key":"zone"}},"nodeSelector":{"disk":"ssd"},"persistence":{"size":"4Gi",` +
		`"storageClass":"fast"},"podAnnotations":{"team":"core"},"podLabels":{"tier":"cache"},"priorityClassName":"high",` +
		`"resources":{"limits":{"memory":"1Gi"}},"tolerations":[{"key":"dedicated"}],"topologySpreadConstraints":[{"maxSkew":1}]}`
)

func TestUpgradeMovesTheRedisValues(t *testing.T) {
	blocks := []string{"resources", "nodeSelector", "tolerations", "affinity", "topologySpreadConstraints", "podAnnotations", "podLabels"}
	cluster, kubeconfig := released(t, previous)
	storeConfig(t, cluster, map[string]any{keyRedis: map[string]any{keyMaster: map[string]any{
		keyPersist:  map[string]any{keySize: "4Gi", "storageClass": "fast"},
		"resources": map[string]any{"limits": map[string]any{"memory": "1Gi"}}, "nodeSelector": map[string]any{"disk": "ssd"},
		"tolerations": []any{map[string]any{"key": "dedicated"}}, "affinity": map[string]any{"nodeAffinity": map[string]any{"key": "zone"}},
		"topologySpreadConstraints": []any{map[string]any{"maxSkew": 1}}, "priorityClassName": "high",
		"podAnnotations": map[string]any{"team": "core"}, "podLabels": map[string]any{"tier": "cache"},
	}}})
	lines := make([]string, none, movedScalars+len(blocks))
	lines = append(lines, fmt.Sprintf(redisMoved, "persistence.size", "4Gi", "persistence.size"),
		fmt.Sprintf(redisMoved, "persistence.storageClass", "fast", "persistence.storageClass"),
		fmt.Sprintf(redisMoved, "priorityClassName", "high", "priorityClassName"))
	for _, block := range blocks {
		lines = append(lines, fmt.Sprintf(redisBlock, block, block))
	}
	dryRun := upgrade(t, kubeconfig, current, dryRunFlag)
	testutil.Equal(t, "dry run kept", data(cluster, valkeyKeys), chartKeys)
	result := upgrade(t, kubeconfig, current)
	for _, line := range lines {
		testutil.Contains(t, stdoutLabel, dryRun.Stdout, line)
		testutil.Contains(t, stdoutLabel, result.Stdout, line)
	}
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, valkeyKeys, data(cluster, valkeyKeys), movedKeys)
	again := upgrade(t, kubeconfig, current)
	testutil.Equal(t, "moved once", strings.Contains(again.Stdout, redisLine), false)
	testutil.Equal(t, codeLabel, again.Code, passed)
	testutil.Equal(t, "kept after the move", data(cluster, valkeyKeys), movedKeys)
}

func TestUpgradeLeavesTheGuardTheRedisValuesWithNoNewHome(t *testing.T) {
	cases := map[string]map[string]any{
		"no storage class":   {keyMaster: map[string]any{keyPersist: map[string]any{"storageClass": "-"}}},
		"the password's key": {keyAuth: map[string]any{"existingSecret": "my-redis"}},
	}
	for name, redis := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous)
			storeConfig(t, cluster, map[string]any{keyRedis: redis})
			for _, args := range [][]string{{dryRunFlag}, nil} {
				result := upgrade(t, kubeconfig, current, args...)
				testutil.Equal(t, "moved lines", strings.Contains(result.Stdout, redisLine), false)
				testutil.Contains(t, stdoutLabel, result.Stdout, "a value of the Bitnami Redis chart")
				testutil.Equal(t, codeLabel, result.Code, failed)
			}
			testutil.Equal(t, releaseLabel, status(cluster, firstRelease), deployed)
		})
	}
}

// A 0.3.0 CLI also takes a 0.2 release to 0.2.3 first, and that chart still reads Bitnami's Redis keys.
func TestUpgradeToAChartBeforeValkeyKeepsTheRedisKeys(t *testing.T) {
	cluster, kubeconfig := released(t, previous, directoryFlag, oldChart)
	storeConfig(t, cluster, map[string]any{
		"app":    map[string]any{keyAuth: map[string]any{keyBootstrap: map[string]any{"admin": adminEmail}}},
		keyRedis: map[string]any{keyMaster: map[string]any{keyPersist: map[string]any{keySize: "4Gi"}}},
	})
	result := upgrade(t, kubeconfig, previous, directoryFlag, oldChart)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, "names a Redis key", strings.Contains(result.Stdout, redisLine), false)
	_, release := storedRelease(t, cluster, secondRelease)
	size := release.Config[keyRedis].(map[string]any)[keyMaster].(map[string]any)[keyPersist].(map[string]any)[keySize]
	testutil.Equal(t, "stored size", fmt.Sprint(size), "4Gi")
}
