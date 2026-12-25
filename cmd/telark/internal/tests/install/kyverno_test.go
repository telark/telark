package install

import (
	"testing"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	plansOn          = "features.protectionPlans.enabled=true"
	plansOff         = "features.protectionPlans.enabled=false"
	noKyverno        = "kyverno.enabled=false"
	kyvernoNamespace = "kyverno"
	kyvernoService   = "kyverno-svc"
	kyvernoRefused   = "× Kyverno already runs in this cluster (kyverno-resource-validating-webhook-cfg): to use it, set kyverno.enabled=false\n"
	kyvernoUsed      = "✔ Kyverno runs in the cluster: protection plans use it with kyverno.enabled=false\n"
	bundledService   = "telark-kyverno-svc"
	ownerName        = "meta.helm.sh/release-name"
	ownerNamespace   = "meta.helm.sh/release-namespace"
	secondKyverno    = "Kyverno already runs in namespace kyverno, and the bundled one would overwrite its webhooks"
)

func TestInstallBundlesKyvernoWithTheProtectionPlans(t *testing.T) {
	for name, c := range map[string]struct {
		set     []string
		bundled bool
	}{
		"nothing set":              {},
		"plans off":                {set: []string{plansOff}},
		"plans on":                 {set: []string{plansOn}, bundled: true},
		"plans on, Kyverno on":     {set: []string{plansOn, bundledKyverno}, bundled: true},
		"plans on, Kyverno off":    {set: []string{plansOn, noKyverno}},
		"plans off, Kyverno on":    {set: []string{plansOff, bundledKyverno}, bundled: true},
		"plans off, Kyverno off":   {set: []string{plansOff, noKyverno}},
		"plans on, Kyverno nulled": {set: []string{plansOn, "kyverno.enabled=null"}, bundled: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, kubeconfig := start(t, testutil.KyvernoWebhook(kyvernoWebhook))
			args := make([]string, none, len(c.set)+len(c.set))
			for _, value := range c.set {
				args = append(args, setFlag, value)
			}
			result := install(t, kubeconfig, previous, args...)
			line, code := kyvernoUsed, passed
			if c.bundled {
				line, code = kyvernoRefused, failed
			}
			testutil.Contains(t, stdoutLabel, result.Stdout, line)
			testutil.Equal(t, codeLabel, result.Code, code)
		})
	}
}

func TestUpgradeRefusesASecondKyverno(t *testing.T) {
	for name, c := range map[string]struct {
		objects []runtime.Object
		refused bool
	}{
		"another Kyverno": {objects: []runtime.Object{registeredWebhook(kyvernoNamespace), service(kyvernoNamespace)}, refused: true},
		"another release's Kyverno": {
			objects: []runtime.Object{registeredWebhook(kyvernoNamespace), service(kyvernoNamespace), admissionController("other")}, refused: true,
		},
		"webhooks a removed Kyverno left": {objects: []runtime.Object{registeredWebhook(kyvernoNamespace)}},
		"this release's own Kyverno": {
			objects: []runtime.Object{registeredWebhook(namespace), service(namespace), admissionController(namespace)},
		},
		"no Kyverno": {},
	} {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous)
			cluster.Add(t, append(testutil.CRDs(current), c.objects...)...)
			result := upgrade(t, kubeconfig, current, setFlag, bundledKyverno)
			if !c.refused {
				testutil.Equal(t, codeLabel, result.Code, passed)
				return
			}
			testutil.Contains(t, "output", result.Stdout+result.Stderr, secondKyverno)
			testutil.Equal(t, codeLabel, result.Code, failed)
			testutil.Equal(t, keyChart, data(cluster, keyChart), previous)
		})
	}
}

func TestUpgradeCleansTheWebhooksOfTheKyvernoItTurnsOff(t *testing.T) {
	for name, c := range map[string]struct {
		objects []runtime.Object
		cleaned bool
	}{
		"Kyverno still running": {
			objects: []runtime.Object{bundledWebhook(namespace, bundledService), bundledServiceOf(namespace)}, cleaned: true,
		},
		"an earlier cleanup failed":       {objects: []runtime.Object{bundledWebhook(namespace, "kyverno-cleanup-controller")}, cleaned: true},
		"only a mutating webhook is left": {objects: []runtime.Object{bundledMutatingWebhook()}, cleaned: true},
		"another release took the name":   {objects: []runtime.Object{bundledWebhook(namespace, bundledService), bundledServiceOf("other")}},
		"another namespace":               {objects: []runtime.Object{bundledWebhook(kyvernoNamespace, bundledService)}},
		"another Service here":            {objects: []runtime.Object{bundledWebhook(namespace, kyvernoService)}},
		"the user's own Kyverno":          {objects: []runtime.Object{registeredWebhook(namespace)}},
		"never on":                        {},
	} {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous)
			cluster.Add(t, append(testutil.CRDs(current), c.objects...)...)
			result := upgrade(t, kubeconfig, current)
			testutil.Equal(t, codeLabel, result.Code, passed)
			testutil.Equal(t, "cleanup", cluster.Find(configMaps, "telark-kyverno-webhook-cleanup") != nil, c.cleaned)
		})
	}
}

func bundledWebhook(serviceNamespace, name string) runtime.Object {
	config := testutil.KyvernoWebhook(kyvernoWebhook)
	config.Labels["telark.io/bundled-kyverno"] = "true"
	config.Webhooks = []admissionregistrationv1.ValidatingWebhook{{ClientConfig: clientConfig(serviceNamespace, name)}}
	return config
}

func bundledMutatingWebhook() runtime.Object {
	return &admissionregistrationv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: "kyverno-verify-mutating-webhook-cfg", Labels: map[string]string{"telark.io/bundled-kyverno": "true"}},
		Webhooks:   []admissionregistrationv1.MutatingWebhook{{ClientConfig: clientConfig(namespace, bundledService)}},
	}
}

func clientConfig(serviceNamespace, name string) admissionregistrationv1.WebhookClientConfig {
	return admissionregistrationv1.WebhookClientConfig{Service: &admissionregistrationv1.ServiceReference{Namespace: serviceNamespace, Name: name}}
}

func bundledServiceOf(release string) runtime.Object {
	return &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: bundledService,
		Annotations: map[string]string{ownerName: release, ownerNamespace: namespace}}}
}

func registeredWebhook(serviceNamespace string) runtime.Object {
	config := testutil.KyvernoWebhook(kyvernoWebhook)
	config.Webhooks = []admissionregistrationv1.ValidatingWebhook{{ClientConfig: clientConfig(serviceNamespace, kyvernoService)}}
	return config
}

func service(serviceNamespace string) runtime.Object {
	return &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: serviceNamespace, Name: kyvernoService}}
}

func admissionController(release string) runtime.Object {
	deployment := testutil.Deployment(namespace, "kyverno-admission-controller", "telark-kyverno", "3.10.0", "reg.kyverno.io/kyverno/kyverno:v1.20.0")
	deployment.Annotations = map[string]string{ownerName: release, ownerNamespace: namespace}
	return deployment
}
