package images_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	appresource "github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/services/discovery/internal/core/images"
	imageshandler "github.com/telark/telark/services/discovery/internal/handlers/images"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const (
	shopApp        = "shop"
	shopName       = "Shop"
	applicationURL = listURL + "/application?name="
	deploymentKind = "Deployment"
	regcred        = "regcred"
)

func application(name, display string, resources ...appresource.Resource) *appresource.Application {
	return &appresource.Application{Name: name, DisplayName: display, Resources: resources}
}

func workload(namespace, kind, name string) appresource.Resource {
	return appresource.Resource{Namespace: namespace, Kind: kind, Name: name}
}

func pulling(p *corev1.Pod, secrets ...string) *corev1.Pod {
	for _, name := range secrets {
		p.Spec.ImagePullSecrets = append(p.Spec.ImagePullSecrets, corev1.LocalObjectReference{Name: name})
	}
	return p
}

func TestListNamesTheApplicationsThatRunARepository(t *testing.T) {
	e := newEnv(t)
	e.apps = []*appresource.Application{
		application(shopApp, shopName, workload(nsShop, deploymentKind, web), workload(nsShop, "Service", web)),
		application("pay", "Pay", workload(nsPay, deploymentKind, api)),
		application("idle", "Idle", workload(nsPay, deploymentKind, "absent")),
	}
	c := e.pass(t, inventory()...)
	row := e.summary(t, nginx)
	same(t, "applications", row.Applications, []imagedata.AppRef{{Name: "pay", DisplayName: "Pay"}, {Name: shopApp, DisplayName: shopName}})
	if row.ApplicationsTotal != two {
		t.Fatalf("applicationsTotal = %d, want 2", row.ApplicationsTotal)
	}
	if got := list(t, c).Data.Repositories; len(got) == none {
		t.Fatal("the list is empty")
	}
	shop, pay := []imagedata.AppRef{{Name: shopApp, DisplayName: shopName}}, []imagedata.AppRef{{Name: "pay", DisplayName: "Pay"}}
	data := repository(t, c).Data
	same(t, "the repository's applications", data.Applications, row.Applications)
	same(t, "the newest version's applications", data.Versions[none].Applications, shop)
	same(t, "the older version's applications", data.Versions[one].Applications, pay)
	if data.ApplicationsTotal != two || data.Versions[none].ApplicationsTotal != one || data.OldestSince != row.OldestSince {
		t.Fatalf("repository = %+v", data)
	}
	same(t, "lineup", data.Lineup, row.Lineup)

	// The exporter is away for a pass: the row and the versions keep the applications they had, and the pass says so.
	e.appsErr = errInjected
	c = e.pass(t, inventory()...)
	same(t, "applications after an unreadable pass", e.summary(t, nginx).Applications, row.Applications)
	same(t, "a version's applications after an unreadable pass", repository(t, c).Data.Versions[one].Applications, pay)
	if got := e.log.lastWarn(); got != "[images] applications unreadable, the list keeps its last ones: injected" {
		t.Fatalf("warn = %q", got)
	}

	// A version no pod runs any more names no application.
	e.appsErr = nil
	c = e.pass(t, webPod(one, nginx127, one))
	if got := repository(t, c).Data.Versions[one]; got.Applications != nil || got.ApplicationsTotal != none {
		t.Fatalf("stopped version = %+v", got)
	}
}

func TestListCapsTheApplicationsOfARepository(t *testing.T) {
	e := newEnv(t)
	pods := make([]*corev1.Pod, none, imagedata.MaxApplicationsPerRepo+two)
	for i := range imagedata.MaxApplicationsPerRepo + two {
		name := fmt.Sprintf("app-%02d", i)
		e.apps = append(e.apps, application(name, name, workload(nsShop, deploymentKind, name)))
		pods = append(pods, deployed(nsShop, name, one, app(nginx127, one)))
	}
	e.pass(t, pods...)
	row := e.summary(t, nginx)
	if len(row.Applications) != imagedata.MaxApplicationsPerRepo || row.ApplicationsTotal != imagedata.MaxApplicationsPerRepo+two {
		t.Fatalf("applications = %d of %d", len(row.Applications), row.ApplicationsTotal)
	}
}

func TestPassWithoutAnApplicationSourceNamesNone(t *testing.T) {
	e := newEnv(t)
	c := images.New(images.Settings{
		Kube: fake.NewClientset(webPod(one, nginx127, one)), Redis: e.rdb, Logger: e.log, Interval: interval, Retention: retention,
		Excluded: func(context.Context) ([]string, error) { return nil, nil },
	})
	c.Pass(t.Context())
	if got := e.summary(t, nginx); got.Applications != nil || got.Pods != one {
		t.Fatalf("summary = %+v", got)
	}
}

func TestRepositoryNamesWhoPullsIt(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t,
		pulling(webPod(one, nginx127, one), regcred, "mirror"),
		pulling(webPod(two, nginx127, one), regcred),
		pulling(deployed(nsPay, api, one, app(nginx125, two)), regcred),
		deployed(nsPay, "open", one, app(nginx125, two)))
	same(t, "the workload's record", e.web(t).PullSecrets, []string{"mirror", regcred})
	same(t, "pulls", repository(t, c).Data.Pulls, []images.WorkloadPullSecrets{
		{WorkloadPull: images.WorkloadPull{Namespace: nsPay, Kind: kindDeployment, Name: api}, Secrets: []string{regcred}},
		{WorkloadPull: images.WorkloadPull{Namespace: nsShop, Kind: kindDeployment, Name: web}, Secrets: []string{"mirror", regcred}},
	})
}

func appImages(t *testing.T, c *images.Collector, name string) images.ApplicationData {
	t.Helper()
	return body[images.ApplicationData](t, serve(t, c, imageshandler.GetApplication, applicationURL+name, ""), http.StatusOK).Data
}

func webContainer(t *testing.T, got images.WorkloadContainer) {
	t.Helper()
	if got.Namespace != nsShop || got.Kind != kindDeployment || got.Name != web || got.Container != appName ||
		got.Tag != tag127 || got.Digest != digest(one) {
		t.Fatalf("container = %+v", got)
	}
}

func TestGetApplicationListsItsContainers(t *testing.T) {
	e := newEnv(t)
	e.apps = []*appresource.Application{application(shopApp, shopName,
		workload(nsShop, deploymentKind, web), workload(nsShop, "Service", web), workload(nsSystem, deploymentKind, proxy),
		workload(nsPay, deploymentKind, "absent"))}
	c := e.pass(t, inventory()...)
	data := appImages(t, c, shopApp)
	if data.Application != shopApp || data.CollectedAt != e.lastPass(t) || len(data.Containers) != two {
		t.Fatalf("application = %+v", data)
	}
	webContainer(t, data.Containers[none])

	// kube-system becomes excluded: its workload leaves the answer at once, and the whole answer waits for a pass.
	e.excluded = []string{nsSystem}
	if got := appImages(t, c, shopApp); len(got.Containers) != none || got.CollectedAt != none {
		t.Fatalf("under another excluded list = %+v", got)
	}
	if got := appImages(t, e.pass(t, inventory()...), shopApp); len(got.Containers) != one {
		t.Fatalf("after the pass = %+v", got)
	}
}

func TestGetApplicationRefusals(t *testing.T) {
	e := newEnv(t)
	e.apps = []*appresource.Application{application(shopApp, shopName, workload(nsShop, deploymentKind, web))}
	c := e.pass(t, inventory()...)
	for name, want := range map[string]int{
		"": http.StatusBadRequest, strings.Repeat("a", overLongPath+four): http.StatusBadRequest,
		"unknown": http.StatusNotFound, nilApp: http.StatusNotFound,
	} {
		if got := serve(t, c, imageshandler.GetApplication, applicationURL+name, "").Code; got != want {
			t.Fatalf("%q: status = %d, want %d", name, got, want)
		}
	}
	tests := []struct {
		name  string
		setup func(e *env)
	}{
		{"excluded namespaces", func(e *env) { e.excludedErr = errInjected }},
		{"the application", func(e *env) { e.appsErr = errInjected }},
		{"the pass mark", func(e *env) { e.rdb.AddHook(&hook{fail: on(hgetall, imagedata.MetaKey)}) }},
		{"a workload", func(e *env) { e.rdb.AddHook(&hook{fail: on(hgetall, imagedata.WorkloadKeyPrefix)}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.apps = []*appresource.Application{application(shopApp, shopName, workload(nsShop, deploymentKind, web))}
			c := e.pass(t, inventory()...)
			tt.setup(e)
			wantUnavailable(t, serve(t, c, imageshandler.GetApplication, applicationURL+shopApp, ""))
		})
	}
}
