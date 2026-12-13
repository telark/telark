package registry_test

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/registry"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// guarded answers 401 with challenge until the request carries want.
func (f *registryFake) guarded(t *testing.T, apiHost, path, challenge, want string) string {
	t.Helper()
	digest := f.publish(t, apiHost, path, imageConfig())
	key := apiHost + v2 + path + manifests + digest
	open := f.routes[key]
	f.on(key, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(authorize) != want {
			w.Header().Add(authHeader, `Negotiate`)
			w.Header().Add(authHeader, challenge)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		open(w, r)
	})
	return digest
}

func token(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
}

func TestCycleSignsInWithABearerToken(t *testing.T) {
	f, transport := newFake(t)
	digest := f.guarded(t, host, repoPath, realmHeader, bearerToken)
	f.on(authHost+tokenPath, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("service") != host || query.Get("scope") != "repository:"+repoPath+":pull" {
			t.Errorf("token query = %q", r.URL.RawQuery)
		}
		token(`{"token":"t0ken"}`)(w, r)
	})
	report := cycle(t, &hub{work: work(secretRef(), img(repository, digest))}, transport, pullSecret(t, login("https://"+host+"/v1/")))
	if got := stateOf(t, report); got != imagedata.RegistryOK || report.Access.State != imagedata.AccessGranted {
		t.Fatalf("state = %q, access = %+v", got, report.Access)
	}
	if got := f.sent(authHost, tokenPath); len(got) != one || got[none] != basicPair {
		t.Fatalf("the realm got %q, want the credential once", got)
	}
	if got := f.sent(host, v2+repoPath+manifests+digest); len(got) != two || got[none] != "" || got[one] != bearerToken {
		t.Fatalf("the registry got %q, want an anonymous try then the token", got)
	}
}

func TestCycleReadsDockerHubAnonymously(t *testing.T) {
	f, transport := newFake(t)
	challenge := `bearer realm="https://auth.docker.io/token", service="registry.docker.io"`
	digest := f.guarded(t, hubAPI, hubPath, challenge, bearerToken)
	f.on(hubAuth+tokenPath, token(`{"access_token":"t0ken"}`))
	// The Secret holds a login for another registry: Docker Hub gets none of it.
	report := cycle(t, &hub{work: work(secretRef(), img(hubRepo, digest))}, transport, pullSecret(t, login(host)))
	if got := stateOf(t, report); got != imagedata.RegistryOK {
		t.Fatalf("state = %q, want ok", got)
	}
	if got := f.sent(hubAuth, tokenPath); len(got) != one || got[none] != "" {
		t.Fatalf("the realm got %q, want no credential", got)
	}
}

func TestCycleSendsTheDockerHubLoginToDockerHub(t *testing.T) {
	for _, server := range []string{"https://index.docker.io/v1/", hubAPI, "docker.io"} {
		f, transport := newFake(t)
		digest := f.guarded(t, hubAPI, hubPath, `Basic realm="hub"`, basicPair)
		auth := map[string]any{server: map[string]string{"auth": base64.StdEncoding.EncodeToString([]byte(username + ":" + password))}}
		report := cycle(t, &hub{work: work(secretRef(), img(hubRepo, digest))}, transport, pullSecret(t, auth))
		if got := stateOf(t, report); got != imagedata.RegistryOK {
			t.Fatalf("%s: state = %q, want ok", server, got)
		}
	}
}

func TestCycleFailsAuthentication(t *testing.T) {
	tests := []struct {
		name      string
		challenge string
		token     http.HandlerFunc
		want      string
	}{
		{"basic without a credential", `Basic realm="registry"`, nil, imagedata.RegistryAuth},
		{"a challenge without a realm", `Bearer service="example.com"`, nil, imagedata.RegistryAuth},
		{"a realm outside the registry's domain", `Bearer realm="https://evil.test/token"`, nil, imagedata.RegistryInvalid},
		{"a realm that does not parse", `Bearer realm="https://%zz/"`, nil, imagedata.RegistryInvalid},
		{"a plain http realm", `Bearer realm="http://auth.example.com/token"`, nil, imagedata.RegistryInvalid},
		{"a refused token request", realmHeader, status(http.StatusForbidden), imagedata.RegistryAuth},
		{"a token that is not json", realmHeader, token("nope"), imagedata.RegistryAuth},
		{"an empty token", realmHeader, token("{}"), imagedata.RegistryAuth},
		{"a token over the cap", realmHeader, token(strings.Repeat(" ", mib)), imagedata.RegistryTooLarge},
		{"a token the registry refuses", realmHeader, token(`{"token":"stale"}`), imagedata.RegistryAuth},
		{"a token from the registry's own host", `Bearer realm="https://example.com/token"`, nil, imagedata.RegistryMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, transport := newFake(t)
			digest := f.guarded(t, host, repoPath, tt.challenge, bearerToken)
			if tt.token != nil {
				f.on(authHost+tokenPath, tt.token)
			}
			if got := stateOf(t, cycle(t, &hub{work: work(nil, img(repository, digest))}, transport)); got != tt.want {
				t.Fatalf("state = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCycleReportsTheSecretAccess(t *testing.T) {
	secrets := schema.GroupResource{Resource: "secrets"}
	big := pullSecret(t, nil)
	big.Data[corev1.DockerConfigJsonKey] = []byte(strings.Repeat(" ", two*mib))
	opaque := pullSecret(t, login(host))
	opaque.Type = corev1.SecretTypeOpaque
	broken := pullSecret(t, nil)
	broken.Data[corev1.DockerConfigJsonKey] = []byte("{")
	tests := []struct {
		name   string
		secret *corev1.Secret
		err    error
		want   string
	}{
		{"not granted", nil, apierrors.NewForbidden(secrets, secretName, errInjected), imagedata.AccessNotGranted},
		{"granted but missing", nil, nil, imagedata.AccessNotFound},
		{"the api server fails", nil, errInjected, imagedata.AccessError},
		{"another kind of secret", opaque, nil, imagedata.AccessInvalid},
		{"over the size cap", big, nil, imagedata.AccessInvalid},
		{"not json", broken, nil, imagedata.AccessInvalid},
		{"an entry without a login", pullSecret(t, map[string]any{host: map[string]string{"identitytoken": "x"}}), nil, imagedata.AccessGranted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var objects []runtime.Object
			if tt.secret != nil {
				objects = append(objects, tt.secret)
			}
			kube := fake.NewClientset(objects...)
			if tt.err != nil {
				kube.PrependReactor("get", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, tt.err })
			}
			h := &hub{work: work(secretRef())}
			registry.New(registry.Settings{Kube: kube, Hub: h, Logger: &recorder{}, Interval: interval}).Cycle(t.Context())
			want := imagedata.RegistryAccess{State: tt.want, Namespace: secretNS, Name: secretName}
			if got := h.reports[none].Access; got != want {
				t.Fatalf("access = %+v, want %+v", got, want)
			}
		})
	}
}
