package audit

import (
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	"github.com/telark/telark/internal/releases/ingest"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	auditinternal "k8s.io/apiserver/pkg/apis/audit"
	"k8s.io/apiserver/pkg/audit/policy"
	"k8s.io/apiserver/pkg/authentication/user"
	"k8s.io/apiserver/pkg/authorization/authorizer"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	addressFlag      = "--address"
	nodeAddress      = listenerHost + ":30444"
	documents        = "---\n"
	chartPolicies    = "../../../../../charts/telark/templates/policies/release-pairing-policy.yaml"
	chartDeployments = "../../../../../charts/telark/templates/workloads/deployments.yaml"
	ownSecret        = "my-audit-token"
	maxEventBytes    = 100 << 10
	secrets          = "secrets"
	podExec          = "pods/exec"
	appsGroup        = "apps"
	deployments      = "deployments"
	tokenRequest     = "serviceaccounts/token"
	listVerb         = "list"
)

func webhookCluster(t *testing.T) (*testutil.FakeCluster, *authority) {
	t.Helper()
	ca := newAuthority(t)
	certificate := ca.secret(ca.issue(t, []string{listenerHost}, []byte{10, 96, 0, 44}))
	return testutil.StartCluster(t, testutil.Cluster{Objects: installed(certificate)}), ca
}

func TestWebhookConfigPrintsTheKubeconfig(t *testing.T) {
	fake, ca := webhookCluster(t)
	for name, test := range map[string]struct {
		args   []string
		server string
	}{
		"cluster IP": {args: []string{webhookConfig}, server: "https://" + clusterIP + ":8444/audit"},
		"address":    {args: []string{webhookConfig, addressFlag, nodeAddress}, server: "https://" + nodeAddress + "/audit"},
	} {
		t.Run(name, func(t *testing.T) {
			result := run(t, fake, test.args...)
			testutil.Equal(t, codeLabel, result.Code, none)
			testutil.Equal(t, stderrLabel, result.Stderr, "Warning: never replace an existing audit policy with this output, that can remove other "+
				"audit logs. Merge the rules into the existing policy.\n"+constants.MsgAuditToken)
			_, printed, _ := strings.Cut(result.Stdout, documents)
			config, err := clientcmd.RESTConfigFromKubeConfig([]byte(printed))
			if err != nil {
				t.Fatal(err)
			}
			testutil.Equal(t, "server", config.Host, test.server)
			testutil.Equal(t, "token", config.BearerToken, webhookToken)
			testutil.Equal(t, "CA", string(config.CAData), string(ca.pem))
			testutil.Equal(t, "insecure", config.Insecure, false)
		})
	}
}

func TestTheTokenComesFromTheSecretTheExporterMounts(t *testing.T) {
	ca := newAuthority(t)
	objects := []runtime.Object{
		service(), ca.secret(ca.issue(t, []string{listenerHost})), secret(ownSecret, map[string][]byte{ingest.TokenKey: []byte(webhookToken)}),
		pod(corev1.ConditionTrue, volume(ingest.TLSVolume, tlsSecret), volume(ingest.WebhookVolume, ownSecret)),
	}
	fake := testutil.StartCluster(t, testutil.Cluster{Objects: objects})
	result := run(t, fake, webhookConfig, addressFlag, nodeAddress)
	testutil.Equal(t, codeLabel, result.Code, none)
	testutil.Contains(t, stdoutLabel, result.Stdout, "token: "+webhookToken)

	fake.Refuse("GET secrets/"+ownSecret, http.StatusForbidden)
	testutil.Contains(t, stderrLabel, run(t, fake, webhookConfig, addressFlag, nodeAddress).Stderr,
		`not allowed to read Secret "`+ownSecret+`" in namespace "telark", so whether it exists is unknown: `)
}

func TestTheChartNamesTheVolumesTheCommandsRead(t *testing.T) {
	chart, err := os.ReadFile(chartDeployments)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{ingest.TLSVolume, ingest.WebhookVolume, ingest.ImportVolume} {
		testutil.Contains(t, "deployments.yaml", string(chart), quote+name+quote)
	}
}

func TestWebhookConfigErrors(t *testing.T) {
	ca := newAuthority(t)
	good := ca.secret(ca.issue(t, []string{listenerHost}))
	full := installed(good)
	cases := map[string]struct {
		objects []runtime.Object
		args    []string
		want    string
	}{
		"no service":     {want: `Service "telark-exporter-audit" not found in namespace "telark"` + notDefault},
		"no pod":         {objects: append(tokens(), service()), want: `Pod "app.kubernetes.io/component=exporter" not found`},
		"no certificate": {objects: append(tokens(), service(), pod(corev1.ConditionTrue), good), want: "the audit listener's volume audit-tls"},
		"no token volume": {
			objects: append(tokens(), service(), pod(corev1.ConditionTrue, volume(ingest.TLSVolume, tlsSecret)), good),
			args:    []string{addressFlag, nodeAddress}, want: "mounts the audit listener's volume audit-webhook-token",
		},
		"host not in the cert": {objects: full, want: "would refuse the certificate in Secret " + tlsSecret + " at " + clusterIP},
		"no port":              {objects: full, args: []string{addressFlag, listenerHost}, want: "--address must be host:port"},
		"no token": {
			objects: []runtime.Object{service(), pod(corev1.ConditionTrue, volumes()...), good}, args: []string{addressFlag, nodeAddress},
			want: `Secret "` + webhookSecret + `" not found in namespace "telark"` + notDefault,
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			fake := testutil.StartCluster(t, testutil.Cluster{Objects: test.objects})
			result := run(t, fake, append([]string{webhookConfig}, test.args...)...)
			testutil.Equal(t, codeLabel, result.Code, one)
			testutil.Equal(t, stdoutLabel, result.Stdout, "")
			testutil.Contains(t, stderrLabel, result.Stderr, test.want)
		})
	}
	t.Setenv("KUBECONFIG", t.TempDir()+"/missing")
	testutil.Contains(t, stderrLabel, testutil.Run(t, auditCommand, webhookConfig).Stderr, "no cluster selected")
}

func printedPolicy(t *testing.T) *auditinternal.Policy {
	t.Helper()
	fake, _ := webhookCluster(t)
	text, _, _ := strings.Cut(run(t, fake, webhookConfig).Stdout, documents)
	loaded, err := policy.LoadPolicyFromBytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func level(loaded *auditinternal.Policy, verb, group, resource string) auditinternal.Level {
	resource, subresource, _ := strings.Cut(resource, "/")
	return policy.NewPolicyRuleEvaluator(loaded).EvaluatePolicyRule(authorizer.AttributesRecord{
		User: &user.DefaultInfo{Name: importer}, Verb: verb, Namespace: namespace, APIGroup: group, APIVersion: "v1",
		Resource: resource, Subresource: subresource, ResourceRequest: true,
	}).Level
}

func TestTheAuditPolicyLevels(t *testing.T) {
	loaded := printedPolicy(t)
	for _, test := range []struct {
		verb, group, resource string
		want                  auditinternal.Level
	}{
		{createVerb, "", podExec, auditinternal.LevelMetadata},
		{getVerb, "", podExec, auditinternal.LevelMetadata},
		{createVerb, "", "pods/attach", auditinternal.LevelMetadata},
		{getVerb, "", "pods/attach", auditinternal.LevelMetadata},
		{updateVerb, "", secrets, auditinternal.LevelMetadata},
		{createVerb, "", "configmaps", auditinternal.LevelMetadata},
		{getVerb, "", secrets, auditinternal.LevelNone},
		{listVerb, appsGroup, deployments, auditinternal.LevelNone},
		{"patch", appsGroup, deployments, auditinternal.LevelRequestResponse},
		{"deletecollection", "batch", "jobs", auditinternal.LevelRequestResponse},
		{createVerb, "", tokenRequest, auditinternal.LevelNone},
		{createVerb, "authentication.k8s.io", "tokenreviews", auditinternal.LevelNone},
		{updateVerb, "coordination.k8s.io", "leases", auditinternal.LevelNone},
	} {
		testutil.Equal(t, test.verb+" "+test.resource, level(loaded, test.verb, test.group, test.resource), test.want)
	}
}

func TestTheMergedRulesLeaveTheOthersAlone(t *testing.T) {
	fake, _ := webhookCluster(t)
	stdout := run(t, fake, webhookConfig).Stdout
	testutil.Contains(t, stdoutLabel, stdout, "# WARNING: never replace an existing policy with this one, that can remove other audit logs.")
	testutil.Contains(t, stdoutLabel, stdout, `copy the items under "rules:" to the top of the rules in that policy, in this order.`)
	testutil.Equal(t, "a flag that replaces the policy", strings.Contains(stdout, "--audit-policy-file="), false)

	merged := printedPolicy(t)
	for i := range merged.Rules {
		if merged.Rules[i].Level == auditinternal.LevelNone {
			t.Errorf("rule %d would silence rules below it", i)
		}
	}
	merged.Rules = append(merged.Rules, auditinternal.PolicyRule{Level: auditinternal.LevelRequest})
	for _, test := range []struct {
		verb, group, resource string
		want                  auditinternal.Level
	}{
		{getVerb, "", secrets, auditinternal.LevelRequest},
		{listVerb, appsGroup, deployments, auditinternal.LevelRequest},
		{createVerb, "", tokenRequest, auditinternal.LevelRequest},
		{updateVerb, "rbac.authorization.k8s.io", "roles", auditinternal.LevelRequest},
		{getVerb, "", podExec, auditinternal.LevelMetadata},
		{updateVerb, "", secrets, auditinternal.LevelMetadata},
		{updateVerb, appsGroup, deployments, auditinternal.LevelRequestResponse},
	} {
		testutil.Equal(t, test.verb+" "+test.resource, level(merged, test.verb, test.group, test.resource), test.want)
	}
}

// The pairing policies annotate the kinds Telark watches: the audit policy must log each one.
func TestTheAuditPolicyLogsEveryWatchedKind(t *testing.T) {
	chart, err := os.ReadFile(chartPolicies)
	if err != nil {
		t.Fatal(err)
	}
	loaded := printedPolicy(t)
	rules := regexp.MustCompile(`apiGroups: \["(.*)"\]\s+apiVersions: .*\s+resources: \["(.*)"\]`).FindAllStringSubmatch(string(chart), -1)
	if len(rules) == none {
		t.Fatal("the chart's policy has no resource rule")
	}
	for _, rule := range rules {
		for resource := range strings.SplitSeq(rule[two], `", "`) {
			if level(loaded, updateVerb, rule[one], resource) == auditinternal.LevelNone {
				t.Errorf("%s of group %q is not logged", resource, rule[one])
			}
		}
	}
}

func TestAFullWebhookBatchFitsTheListener(t *testing.T) {
	if constants.AuditWebhookBatch*maxEventBytes >= ingest.MaxBodyBytes {
		t.Error("the recommended flags let the API server send a batch the listener refuses")
	}
	fake, _ := webhookCluster(t)
	testutil.Contains(t, stdoutLabel, run(t, fake, webhookConfig).Stdout, "--audit-webhook-batch-max-size=150\n")
}

func TestWebhookConfigReportsAFailedWrite(t *testing.T) {
	fake, _ := webhookCluster(t)
	config := testutil.Kubeconfig(t, contextName, map[string]string{contextName: fake.URL})
	result := testutil.RunTo(t, testutil.FailingWriter{}, auditCommand, webhookConfig, kubeFlag, config)
	testutil.Equal(t, codeLabel, result.Code, one)
	testutil.Contains(t, stderrLabel, result.Stderr, testutil.ErrWrite.Error())
}
