package install

import (
	"cmp"
	"fmt"
	"strings"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	releasev1 "helm.sh/helm/v4/pkg/release/v1"
	"helm.sh/helm/v4/pkg/storage/driver"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

const (
	keyWait      = "wait"
	keySecurity  = "security"
	keyBootstrap = "bootstrap"
	keyOld       = "breakGlass"
	keyHours     = "waitHours"
	keyAuth      = "auth"
	oldHours     = 48
	storedHours  = 12
	chartWait    = "24"
	valueMoved   = "✔ The release's app.security.breakGlass.waitHours (48) moves to app.auth.request.waitHours, its name since 0.3.0\n"
	valueDropped = "✔ The release's app.security.breakGlass is dropped: app.auth.request.waitHours replaces it since 0.3.0\n"
	oldKeyRefuse = "additional properties 'breakGlass' not allowed"
	natsVolume   = "natsVolume"
	natsImage    = "natsImage"
	keyNATS      = "nats"
	keyImage     = "image"
	keyPersist   = "persistence"
	natsMoved    = "✔ The release's nats.%s (%s) moves to nats.%s, its name in the official NATS chart since 0.3.0\n"
	natsDropped  = "✔ The release's nats.persistence.size is dropped: nats.config.jetstream.fileStore.pvc.size replaces it since 0.3.0\n"
	natsRefused  = "nats.%s: a value of the Bitnami NATS chart"
	chartVolume  = `{"enabled":true,"size":"1Gi","storageClassName":""}`
	chartImage   = `{"repository":"nats","tag":"2.12.15-scratch"}`
	movedSize    = "persistence.size (2Gi)"
	movedVolume  = "2Gi"
	natsLine     = "The release's nats."
	keySize      = "size"
	keyTag       = "tag"
	oldTag       = "2.12.14-scratch"
	natsPod      = "natsPod"
	natsBlock    = "✔ The release's nats.%s moves to nats.%s, its name in the official NATS chart since 0.3.0\n"
	chartPod     = `{"podTemplate":{"merge":{"spec":{"automountServiceAccountToken":false}}},"service":{"enabled":true},` +
		`"serviceAccount":{"enabled":true}}`
	movedPod = `{"podDisruptionBudget":{"enabled":false},"podTemplate":{"merge":{"metadata":{"annotations":{"team":"core"},` +
		`"labels":{"tier":"queue"}},"spec":{"affinity":{"nodeAffinity":{"key":"zone"}},"automountServiceAccountToken":true,` +
		`"hostAliases":[{"ip":"10.0.0.1"}],"nodeSelector":{"disk":"ssd"},"priorityClassName":"high","schedulerName":"custom",` +
		`"tolerations":[{"key":"dedicated"}],"topologySpreadConstraints":[{"maxSkew":1}]}}},"service":{"enabled":true,` +
		`"merge":{"metadata":{"annotations":{"lb":"internal"}},"spec":{"type":"NodePort"}}},"serviceAccount":{"enabled":false,` +
		`"merge":{"automountServiceAccountToken":false,"metadata":{"annotations":{"role":"queue"}}}},` +
		`"statefulSet":{"merge":{"spec":{"podManagementPolicy":"Parallel","updateStrategy":{"type":"OnDelete"}}}}}`
	oldChart   = "testdata/telark-0.2"
	shownFalse = "false"
)

// A 0.2 release stored the key the 0.3.0 chart renamed, which no install of the test chart can do anymore.
func storeValues(t *testing.T, cluster *testutil.FakeCluster, app map[string]any) {
	t.Helper()
	storeConfig(t, cluster, map[string]any{"app": app})
}

func storeConfig(t *testing.T, cluster *testutil.FakeCluster, config map[string]any) {
	t.Helper()
	releases, release := storedRelease(t, cluster, firstRelease)
	release.Config = config
	if err := releases.Update(firstRelease, release); err != nil {
		t.Fatal(err)
	}
}

func storedRelease(t *testing.T, cluster *testutil.FakeCluster, name string) (*driver.Secrets, *releasev1.Release) {
	t.Helper()
	client, err := kubernetes.NewForConfig(&rest.Config{Host: cluster.URL})
	if err != nil {
		t.Fatal(err)
	}
	releases := driver.NewSecrets(client.CoreV1().Secrets(namespace))
	stored, err := releases.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	release, ok := stored.(*releasev1.Release)
	if !ok {
		t.Fatalf("the stored release is a %T", stored)
	}
	return releases, release
}

func TestUpgradeMovesTheRenamedValue(t *testing.T) {
	oldKey := map[string]any{keyOld: map[string]any{keyHours: oldHours}}
	bootstrap := map[string]any{keyBootstrap: map[string]any{"admin": adminEmail}}
	cases := map[string]valuesCase{
		"the old key alone": {app: map[string]any{keySecurity: oldKey, keyAuth: bootstrap}, line: valueMoved, wait: "48"},
		"the new key on the command line": {
			app: map[string]any{keySecurity: oldKey, keyAuth: bootstrap}, args: []string{setFlag, "app.auth.request.waitHours=72"},
			line: valueDropped, wait: "72",
		},
		"the new key in the release too": {
			app: map[string]any{keySecurity: oldKey, keyAuth: map[string]any{
				keyBootstrap: bootstrap[keyBootstrap], "request": map[string]any{keyHours: storedHours}}},
			line: valueDropped, wait: "12",
		},
		"an old block without the hours": {
			app:  map[string]any{keySecurity: map[string]any{keyOld: map[string]any{}}, keyAuth: bootstrap},
			line: valueDropped, wait: chartWait,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous)
			storeValues(t, cluster, c.app)
			dryRun := upgrade(t, kubeconfig, current, append([]string{dryRunFlag}, c.args...)...)
			testutil.Contains(t, stdoutLabel, dryRun.Stdout, c.line)
			testutil.Equal(t, codeLabel, dryRun.Code, passed)
			result := upgrade(t, kubeconfig, current, c.args...)
			testutil.Contains(t, stdoutLabel, result.Stdout, c.line)
			testutil.Equal(t, codeLabel, result.Code, passed)
			testutil.Equal(t, keyWait, data(cluster, keyWait), c.wait)
			testutil.Equal(t, "kept admin", data(cluster, "admin"), adminEmail)
			again := upgrade(t, kubeconfig, current)
			testutil.Equal(t, "moved once", strings.Contains(again.Stdout, keyOld), false)
			testutil.Equal(t, "kept after the move", data(cluster, keyWait), c.wait)
		})
	}
}

func TestUpgradeResetDropsTheRenamedValue(t *testing.T) {
	cluster, kubeconfig := released(t, previous)
	storeValues(t, cluster, map[string]any{keySecurity: map[string]any{keyOld: map[string]any{keyHours: oldHours}}})
	result := upgrade(t, kubeconfig, current, resetFlag, setFlag, "app.auth.bootstrap.admin="+adminEmail)
	testutil.Equal(t, "names the key", strings.Contains(result.Stdout, keyOld), false)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, keyWait, data(cluster, keyWait), chartWait)
}

func TestTheChartRefusesTheRenamedValue(t *testing.T) {
	_, kubeconfig := start(t)
	result := install(t, kubeconfig, current, setFlag, "app.security.breakGlass.waitHours=48")
	testutil.Contains(t, stderrLabel, result.Stderr, oldKeyRefuse)
	testutil.Equal(t, codeLabel, result.Code, failed)
}

func TestUpgradeMovesTheNATSValues(t *testing.T) {
	cases := map[string]natsCase{
		"the volume": {
			nats: map[string]any{keyPersist: map[string]any{keySize: movedVolume, "storageClass": "fast", "enabled": true}},
			lines: []string{
				fmt.Sprintf(natsMoved, "persistence.size", movedVolume, "config.jetstream.fileStore.pvc.size"),
				fmt.Sprintf(natsMoved, "persistence.storageClass", "fast", "config.jetstream.fileStore.pvc.storageClassName"),
				fmt.Sprintf(natsMoved, "persistence.enabled", "true", "config.jetstream.fileStore.pvc.enabled"),
			},
			volume: `{"enabled":true,"size":"2Gi","storageClassName":"fast"}`, image: chartImage,
		},
		"the image": {
			nats: map[string]any{keyImage: map[string]any{"registry": "registry.example.com", "repository": "mirror/nats",
				keyTag: oldTag, "digest": "sha256:0123", "pullPolicy": "Always"}},
			lines: []string{
				fmt.Sprintf(natsMoved, "image.registry", "registry.example.com", "container.image.registry"),
				fmt.Sprintf(natsMoved, "image.repository", "mirror/nats", "container.image.repository"),
				fmt.Sprintf(natsMoved, "image.tag", oldTag, "container.image.tag"),
				fmt.Sprintf(natsMoved, "image.digest", "sha256:0123", "container.image.digest"),
				fmt.Sprintf(natsMoved, "image.pullPolicy", "Always", "container.image.pullPolicy"),
			},
			volume: chartVolume,
			image: `{"digest":"sha256:0123","pullPolicy":"Always","registry":"registry.example.com",` +
				`"repository":"mirror/nats","tag":"2.12.14-scratch"}`,
		},
		"the new key on the command line": {
			nats:  map[string]any{keyPersist: map[string]any{keySize: movedVolume}},
			args:  []string{setFlag, "nats.config.jetstream.fileStore.pvc.size=3Gi"},
			lines: []string{natsDropped}, volume: `{"enabled":true,"size":"3Gi","storageClassName":""}`, image: chartImage,
		},
		"the new key in the release too": {
			nats: map[string]any{keyPersist: map[string]any{keySize: movedVolume}, "config": map[string]any{
				"jetstream": map[string]any{"fileStore": map[string]any{"pvc": map[string]any{keySize: "4Gi"}}}}},
			lines: []string{natsDropped}, volume: `{"enabled":true,"size":"4Gi","storageClassName":""}`, image: chartImage,
		},
		"the old block dropped on the command line": {
			nats: map[string]any{keyImage: map[string]any{keyTag: oldTag, "pullSecrets": []any{"registry-pull"}}},
			args: []string{setFlag, "nats.image=null"}, volume: chartVolume, image: chartImage,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) { upgradeMovesNATS(t, c) })
	}
}

func upgradeMovesNATS(t *testing.T, c natsCase) {
	t.Helper()
	cluster, kubeconfig := released(t, previous)
	storeConfig(t, cluster, map[string]any{keyNATS: c.nats})
	dryRun := upgrade(t, kubeconfig, current, append([]string{dryRunFlag}, c.args...)...)
	testutil.Equal(t, codeLabel, dryRun.Code, passed)
	testutil.Equal(t, "dry run lines", strings.Count(dryRun.Stdout, natsLine), len(c.lines))
	testutil.Equal(t, "dry run kept", data(cluster, natsVolume)+data(cluster, natsImage)+data(cluster, natsPod),
		chartVolume+chartImage+chartPod)
	result := upgrade(t, kubeconfig, current, c.args...)
	for _, line := range c.lines {
		testutil.Contains(t, stdoutLabel, dryRun.Stdout, line)
		testutil.Contains(t, stdoutLabel, result.Stdout, line)
	}
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, natsVolume, data(cluster, natsVolume), c.volume)
	testutil.Equal(t, natsImage, data(cluster, natsImage), c.image)
	testutil.Equal(t, natsPod, data(cluster, natsPod), cmp.Or(c.pod, chartPod))
	again := upgrade(t, kubeconfig, current)
	testutil.Equal(t, "moved once", strings.Contains(again.Stdout, natsLine), false)
	testutil.Equal(t, codeLabel, again.Code, passed)
	testutil.Equal(t, "kept after the move", data(cluster, natsVolume)+data(cluster, natsPod), c.volume+cmp.Or(c.pod, chartPod))
}

func TestUpgradeMovesTheNATSPodValues(t *testing.T) {
	moves := []natsMove{
		{"nodeSelector", "", "podTemplate.merge.spec.nodeSelector"},
		{"tolerations", "", "podTemplate.merge.spec.tolerations"},
		{"affinity", "", "podTemplate.merge.spec.affinity"},
		{"topologySpreadConstraints", "", "podTemplate.merge.spec.topologySpreadConstraints"},
		{"priorityClassName", "high", "podTemplate.merge.spec.priorityClassName"},
		{"schedulerName", "custom", "podTemplate.merge.spec.schedulerName"},
		{"hostAliases", "", "podTemplate.merge.spec.hostAliases"},
		{"automountServiceAccountToken", "true", "podTemplate.merge.spec.automountServiceAccountToken"},
		{"podAnnotations", "", "podTemplate.merge.metadata.annotations"},
		{"podLabels", "", "podTemplate.merge.metadata.labels"},
		{"updateStrategy", "", "statefulSet.merge.spec.updateStrategy"},
		{"podManagementPolicy", "Parallel", "statefulSet.merge.spec.podManagementPolicy"},
		{"pdb.create", shownFalse, "podDisruptionBudget.enabled"},
		{"serviceAccount.create", shownFalse, "serviceAccount.enabled"},
		{"serviceAccount.annotations", "", "serviceAccount.merge.metadata.annotations"},
		{"serviceAccount.automountServiceAccountToken", shownFalse, "serviceAccount.merge.automountServiceAccountToken"},
		{"service.type", "NodePort", "service.merge.spec.type"},
		{"service.annotations", "", "service.merge.metadata.annotations"},
	}
	lines := make([]string, len(moves))
	for i, move := range moves {
		lines[i] = fmt.Sprintf(natsBlock, move.from, move.to)
		if move.value != "" {
			lines[i] = fmt.Sprintf(natsMoved, move.from, move.value, move.to)
		}
	}
	upgradeMovesNATS(t, natsCase{nats: map[string]any{
		"nodeSelector": map[string]any{"disk": "ssd"}, "tolerations": []any{map[string]any{"key": "dedicated"}},
		"affinity": map[string]any{"nodeAffinity": map[string]any{"key": "zone"}}, "topologySpreadConstraints": []any{map[string]any{"maxSkew": 1}},
		"priorityClassName": "high", "schedulerName": "custom", "hostAliases": []any{map[string]any{"ip": "10.0.0.1"}},
		"automountServiceAccountToken": true, "podAnnotations": map[string]any{"team": "core"}, "podLabels": map[string]any{"tier": "queue"},
		"updateStrategy": map[string]any{"type": "OnDelete"}, "podManagementPolicy": "Parallel", "pdb": map[string]any{"create": false},
		"serviceAccount": map[string]any{"create": false, "annotations": map[string]any{"role": "queue"}, "automountServiceAccountToken": false},
		"service":        map[string]any{"type": "NodePort", "annotations": map[string]any{"lb": "internal"}},
	}, lines: lines, volume: chartVolume, image: chartImage, pod: movedPod})
}

func TestUpgradeLeavesTheGuardTheNATSValuesWithNoNewHome(t *testing.T) {
	cases := map[string]natsCase{
		"a key with no new home beside one that moves": {
			nats:    map[string]any{keyPersist: map[string]any{keySize: movedVolume, "accessModes": []any{"ReadWriteMany"}}},
			lines:   []string{fmt.Sprintf(natsMoved, "persistence.size", movedVolume, "config.jetstream.fileStore.pvc.size")},
			refused: fmt.Sprintf(natsRefused, keyPersist),
		},
		"no storage class": {
			nats: map[string]any{keyPersist: map[string]any{"storageClass": "-"}}, refused: fmt.Sprintf(natsRefused, keyPersist),
		},
		"no claim":        {nats: map[string]any{keyPersist: map[string]any{"enabled": false}}, refused: fmt.Sprintf(natsRefused, keyPersist)},
		"a server config": {nats: map[string]any{"configuration": "port: 4222"}, refused: fmt.Sprintf(natsRefused, "configuration")},
		"the resources": {
			nats:    map[string]any{"resources": map[string]any{"limits": map[string]any{"memory": "512Mi"}}},
			refused: fmt.Sprintf(natsRefused, "resources"),
		},
		"a Service key": {
			nats: map[string]any{"service": map[string]any{"clusterIP": "10.0.0.10"}}, refused: fmt.Sprintf(natsRefused, "service.clusterIP"),
		},
		"the old key on the command line": {
			nats: map[string]any{keyImage: map[string]any{keyTag: oldTag}}, args: []string{setFlag, "nats.image.tag=2.12.13-scratch"},
			refused: fmt.Sprintf(natsRefused, keyImage),
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous)
			storeConfig(t, cluster, map[string]any{keyNATS: c.nats})
			for _, args := range [][]string{append([]string{dryRunFlag}, c.args...), c.args} {
				result := upgrade(t, kubeconfig, current, args...)
				for _, line := range c.lines {
					testutil.Contains(t, stdoutLabel, result.Stdout, line)
				}
				testutil.Equal(t, "moved lines", strings.Count(result.Stdout, natsLine), len(c.lines))
				testutil.Contains(t, stdoutLabel, result.Stdout, c.refused)
				testutil.Equal(t, codeLabel, result.Code, failed)
			}
			testutil.Equal(t, releaseLabel, status(cluster, firstRelease), deployed)
		})
	}
}

func TestUpgradeLeavesAReleaseWithoutNATSValuesAlone(t *testing.T) {
	cluster, kubeconfig := released(t, previous)
	result := upgrade(t, kubeconfig, current)
	testutil.Equal(t, "names NATS", strings.Contains(result.Stdout, natsLine), false)
	testutil.Equal(t, codeLabel, result.Code, passed)
	_, release := storedRelease(t, cluster, secondRelease)
	testutil.Equal(t, "stored NATS values", release.Config[keyNATS] == nil, true)
	testutil.Equal(t, natsVolume, data(cluster, natsVolume), chartVolume)
}

func TestUpgradeResetDropsTheNATSValues(t *testing.T) {
	cluster, kubeconfig := released(t, previous)
	storeConfig(t, cluster, map[string]any{keyNATS: map[string]any{keyPersist: map[string]any{keySize: movedVolume}}})
	result := upgrade(t, kubeconfig, current, resetFlag, setFlag, "app.auth.bootstrap.admin="+adminEmail)
	testutil.Equal(t, "names NATS", strings.Contains(result.Stdout, movedSize), false)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, natsVolume, data(cluster, natsVolume), chartVolume)
}

// A 0.3.0 CLI also takes a 0.2 release to 0.2.3 first, and that chart still reads the keys 0.3.0 renamed.
func TestUpgradeToAChartBeforeTheRenamesKeepsTheOldKeys(t *testing.T) {
	cluster, kubeconfig := released(t, previous, directoryFlag, oldChart)
	storeConfig(t, cluster, map[string]any{
		"app": map[string]any{keySecurity: map[string]any{keyOld: map[string]any{keyHours: oldHours}},
			keyAuth: map[string]any{keyBootstrap: map[string]any{"admin": adminEmail}}},
		keyNATS: map[string]any{keyImage: map[string]any{keyTag: oldTag}},
	})
	result := upgrade(t, kubeconfig, previous, directoryFlag, oldChart)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, "names a renamed key", strings.Contains(result.Stdout, keyOld) || strings.Contains(result.Stdout, natsLine), false)
	testutil.Equal(t, keyWait, data(cluster, keyWait), "48")
	testutil.Equal(t, natsImage, data(cluster, natsImage), `{"repository":"nats","tag":"2.12.14-scratch"}`)
}

// A 0.2 chart installed Ollama by default, which the test chart, on 0.3.0's default, no longer does.
func storeOldRuntimeDefault(t *testing.T, cluster *testutil.FakeCluster) {
	t.Helper()
	releases, release := storedRelease(t, cluster, firstRelease)
	release.Chart.Values[keyOllama] = map[string]any{keyEnabled: true}
	if err := releases.Update(firstRelease, release); err != nil {
		t.Fatal(err)
	}
}

// 0.3.0 installs no Ollama by default: a release that runs it from the 0.2 default keeps it, and a value the user set,
// on the release or the command line, or --reset-values, decides alone.
func TestUpgradeKeepsTheRuntimeOfTheOldDefault(t *testing.T) {
	const kept = "✔ The release keeps Ollama, which it has from the default before 0.3.0: a fresh install now leaves it out, " +
		"and --set ollama.enabled=false removes it\n"
	off := map[string]any{keyEnabled: false}
	cases := map[string]struct {
		stored map[string]any
		args   []string
		want   any
		kept   bool
	}{
		"the old default":                       {want: true, kept: true},
		"turned off on the release":             {stored: map[string]any{keyOllama: off}, want: false},
		"turned off on the command line":        {args: []string{setFlag, "ollama.enabled=false"}, want: false},
		"kept on the command line":              {args: []string{setFlag, "ollama.enabled=true"}, want: true},
		"the pre-0.2.0 key on the release":      {stored: map[string]any{keyApp: map[string]any{keyOllama: off}}},
		"the pre-0.2.0 key on the command line": {args: []string{setFlag, "app.ollama.enabled=false"}},
		"reset to the chart's new defaults":     {args: []string{resetFlag, setFlag, "app.auth.bootstrap.admin=" + adminEmail}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous)
			storeOldRuntimeDefault(t, cluster)
			if c.stored != nil {
				storeConfig(t, cluster, c.stored)
			}
			result := upgrade(t, kubeconfig, current, c.args...)
			testutil.Equal(t, codeLabel, result.Code, passed)
			testutil.Equal(t, "keeps the runtime", strings.Contains(result.Stdout, kept), c.kept)
			// A kept runtime already runs, so its requests count as taken.
			testutil.Equal(t, "node capacity line", strings.Contains(result.Stdout, runtimeRoom), false)
			value, _ := runtimeSwitch(t, cluster, secondRelease, keyOllama, keyEnabled)
			testutil.Equal(t, "ollama.enabled", value, c.want)
		})
	}
}

func TestUpgradeFromAChartWithoutTheRuntimeDefaultChangesNothing(t *testing.T) {
	cluster, kubeconfig := released(t, previous)
	result := upgrade(t, kubeconfig, current)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, "names the runtime", strings.Contains(result.Stdout, "Ollama"), false)
	_, held := runtimeSwitch(t, cluster, secondRelease, keyOllama)
	testutil.Equal(t, "stores ollama", held, false)
}

// An upgrade that turns Ollama on asks the nodes for its room, as install and insights enable do; one that keeps it on doesn't.
func TestUpgradeThatTurnsTheRuntimeOnAsksForRoom(t *testing.T) {
	cases := map[string]struct {
		install []string
		room    bool
	}{
		"a release without the runtime": {room: true},
		"a release that runs it":        {install: []string{setFlag, "ollama.enabled=true"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous, c.install...)
			result := upgrade(t, kubeconfig, current, setFlag, "ollama.enabled=true")
			testutil.Equal(t, codeLabel, result.Code, passed)
			testutil.Equal(t, "node capacity line", strings.Contains(result.Stdout, runtimeRoom), c.room)
			value, _ := runtimeSwitch(t, cluster, secondRelease, keyOllama, keyEnabled)
			testutil.Equal(t, "ollama.enabled", value, any(true))
		})
	}
}
