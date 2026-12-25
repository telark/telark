package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"helm.sh/helm/v4/pkg/chart/common"
	"helm.sh/helm/v4/pkg/chart/common/util"
	"helm.sh/helm/v4/pkg/chart/v2/loader"
	chartutil "helm.sh/helm/v4/pkg/chart/v2/util"
	"helm.sh/helm/v4/pkg/engine"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	auditv1 "k8s.io/apiserver/pkg/apis/audit/v1"
	"k8s.io/client-go/kubernetes/scheme"
)

const (
	appChart     = "../../../../charts/telark"
	crdChart     = "../../../../charts/telark-crds"
	ownTemplates = Namespace + "/templates/"
	fileError    = "%s: %v"

	valkeyUsers   = "telark-valkey-users"
	valkeyScripts = "telark-valkey-init-scripts"
	valkeyConfig  = "telark-valkey-config"

	decision = "authorization.k8s.io/decision"
	forbid   = "forbid"
	accounts = "system:serviceaccounts:" + Namespace

	auditPolicy = `{"apiVersion": "audit.k8s.io/v1", "kind": "Policy", "omitStages": ["RequestReceived"],
"rules": [{"level": "Metadata", "userGroups": ["` + accounts + `"]}, {"level": "None"}]}`
)

func (e *Env) render(dir string, given map[string]any) map[string]string {
	e.t.Helper()
	chart := must(loader.Load(dir))(e.t)
	if err := chartutil.ProcessDependencies(chart, given); err != nil {
		e.t.Fatalf(fileError, dir, err)
	}
	options := common.ReleaseOptions{Name: Namespace, Namespace: Namespace, IsInstall: true}
	values := must(util.ToRenderValues(chart, given, options, common.DefaultCapabilities))(e.t)
	return must(engine.Render(chart, values))(e.t)
}

// releasesOn are the chart's values for these tests. The image check would reach out to registries.
func releasesOn(keys map[string]any, audited bool) map[string]any {
	ingest := map[string]any{"enabled": audited, "tls": map[string]any{"secretName": certificateSecret}}
	return map[string]any{
		"features": map[string]any{"releases": map[string]any{"enabled": true, "keys": keys, "audit": map[string]any{"ingest": ingest}}},
		"services": map[string]any{"discovery": map[string]any{"env": map[string]any{"DISCOVERY_IMAGES_INTERVAL_SEC": "0"}}},
	}
}

// installChart applies the accounts, rights and Secrets Helm would, and keeps the Valkey users and scripts for Valkey itself.
func (e *Env) installChart(given map[string]any) {
	e.t.Helper()
	files := e.render(appChart, given)
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if filepath.Ext(file) != ".yaml" {
			continue
		}
		documents := utilyaml.NewYAMLReader(bufio.NewReader(strings.NewReader(files[file])))
		for {
			document, err := documents.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				e.t.Fatalf(fileError, file, err)
			}
			object, _, err := scheme.Codecs.UniversalDeserializer().Decode(document, nil, nil)
			if runtime.IsNotRegisteredError(err) || runtime.IsMissingKind(err) {
				continue
			}
			if err != nil {
				e.t.Fatalf(fileError, file, err)
			}
			e.keep(object)
			if strings.HasPrefix(file, ownTemplates) {
				e.apply(object)
			}
		}
	}
	for _, name := range []string{valkeyUsers, valkeyScripts, valkeyConfig} {
		if len(e.files[name]) == none {
			e.t.Fatalf("the chart renders no %s: run make deps for its subcharts", name)
		}
	}
}

func (e *Env) keep(object runtime.Object) {
	switch o := object.(type) {
	case *corev1.ConfigMap:
		e.files[o.Name] = o.Data
	case *corev1.Secret:
		texts := map[string]string{}
		for key, value := range o.Data {
			texts[key] = string(value)
		}
		e.files[o.Name] = texts
	case *appsv1.Deployment:
		e.pods[o.Name] = &o.Spec.Template.Spec
		e.labels[o.Name] = o.Spec.Template.Labels
	default:
	}
}

func (e *Env) apply(object runtime.Object) {
	e.t.Helper()
	ctx, options, rbac := e.t.Context(), metav1.CreateOptions{}, e.Kube.RbacV1()
	var err error
	switch o := object.(type) {
	case *corev1.ServiceAccount:
		_, err = e.Kube.CoreV1().ServiceAccounts(Namespace).Create(ctx, o, options)
	case *corev1.Service:
		_, err = e.Kube.CoreV1().Services(Namespace).Create(ctx, o, options)
	case *corev1.Secret:
		_, err = e.Kube.CoreV1().Secrets(Namespace).Create(ctx, o, options)
	case *rbacv1.Role:
		_, err = rbac.Roles(Namespace).Create(ctx, o, options)
	case *rbacv1.RoleBinding:
		_, err = rbac.RoleBindings(Namespace).Create(ctx, o, options)
	case *rbacv1.ClusterRole:
		_, err = rbac.ClusterRoles().Create(ctx, o, options)
	case *rbacv1.ClusterRoleBinding:
		_, err = rbac.ClusterRoleBindings().Create(ctx, o, options)
	default:
	}
	// A second install shares the accounts, the rights and the Secrets of the first.
	if err != nil && !apierrors.IsAlreadyExists(err) {
		e.t.Fatal(err)
	}
}

// mounted writes a ConfigMap or a Secret of the chart as the files a pod sees.
func (e *Env) mounted(name string) string {
	e.t.Helper()
	for file, text := range e.files[name] {
		e.write(filepath.Join(name, file), []byte(text))
	}
	return filepath.Join(e.dir, name)
}

// checkForbidden reads the API server's audit log, which holds only the requests of Telark's accounts.
func (e *Env) checkForbidden() {
	e.t.Helper()
	requests := json.NewDecoder(bytes.NewReader(must(os.ReadFile(e.audit))(e.t)))
	refused, total := map[string]int{}, none
	for {
		var event auditv1.Event
		if err := requests.Decode(&event); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			e.t.Errorf("read the API server's audit log: %v", err)
			break
		}
		if !slices.Contains(event.User.Groups, accounts) {
			continue
		}
		total++
		if event.Annotations[decision] == forbid {
			refused[request(&event)]++
		}
	}
	if total == none && !e.t.Failed() {
		e.t.Error("the API server logged no request of Telark, so the check of its rights proves nothing")
	}
	for what, times := range refused {
		e.t.Errorf("the chart's RBAC forbids %s (%d times)", what, times)
	}
}

func request(event *auditv1.Event) string {
	what := event.RequestURI
	if ref := event.ObjectRef; ref != nil {
		what = strings.TrimSuffix(ref.Resource+"."+ref.APIGroup, ".")
		if ref.Subresource != "" {
			what += "/" + ref.Subresource
		}
		what += fmt.Sprintf(" (namespace %q, name %q)", ref.Namespace, ref.Name)
	}
	return event.User.Username + " to " + event.Verb + " " + what
}

// checkRefused reads Valkey's own list of denied commands and logins, which a restart clears.
func (v *Valkey) checkRefused(t testing.TB) {
	t.Helper()
	answer, err := v.Client.Do(context.WithoutCancel(t.Context()), "ACL", "LOG").Slice()
	if err != nil {
		t.Errorf("read Valkey's list of denied commands: %v", err)
	}
	for _, entry := range answer {
		fields, ok := entry.(map[any]any)
		if !ok {
			t.Fatalf("Valkey lists a denied command as %T", entry)
		}
		t.Errorf("the chart's Valkey users deny %v the %v %q (%v times, in %v)",
			fields["username"], fields["reason"], fields["object"], fields["count"], fields["context"])
	}
}
