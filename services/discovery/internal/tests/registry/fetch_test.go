package registry_test

import (
	"net/http"
	"runtime"
	"strings"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
)

func TestCycleReadsAPublicImage(t *testing.T) {
	f, transport := newFake(t)
	digest := f.publish(t, host, repoPath, imageConfig())
	h := &hub{work: work(nil, img(repository, digest))}
	report := cycle(t, h, transport)
	want := imagedata.RegistryMeta{
		State: imagedata.RegistryOK, Created: createdUnix, SizeBytes: two*layerSize + int64(len(mustRaw(t, imageConfig()))),
		OS: osLinux, Arch: runtime.GOARCH, Source: source, Revision: revision, Authors: authors,
	}
	if got := report.Results[none].Meta; got != want {
		t.Fatalf("meta = %+v, want %+v", got, want)
	}
	if report.Access.State != imagedata.AccessUnset {
		t.Fatalf("access = %q, want unset", report.Access.State)
	}
}

func mustRaw(t *testing.T, v any) []byte {
	t.Helper()
	raw, _ := encode(t, v)
	return raw
}

func TestCyclePicksThePlatformOfAnIndex(t *testing.T) {
	tests := []struct {
		name     string
		entries  func(own, other string) []entry
		wantArch string
		want     string
	}{
		{"own platform over the others", func(own, other string) []entry {
			return []entry{
				{Digest: other, Platform: &platform{OS: platformUnknown, Architecture: platformUnknown}},
				{Digest: other, Platform: &platform{OS: "windows", Architecture: "amd64"}},
				{Digest: other, Platform: &platform{OS: osLinux, Architecture: "s390x"}},
				{Digest: own, Platform: &platform{OS: osLinux, Architecture: runtime.GOARCH}},
			}
		}, runtime.GOARCH, imagedata.RegistryOK},
		{"any linux over another system", func(own, other string) []entry {
			return []entry{
				{Digest: other, Platform: &platform{OS: "windows", Architecture: "amd64"}},
				{Digest: own, Platform: &platform{OS: osLinux, Architecture: "s390x"}}}
		}, runtime.GOARCH, imagedata.RegistryOK},
		{"only attestations", func(_, other string) []entry {
			return []entry{{Digest: other}, {Digest: other, Platform: &platform{OS: platformUnknown}}, {Digest: other, Platform: &platform{}}}
		}, "", imagedata.RegistryInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, transport := newFake(t)
			own := f.publish(t, host, repoPath, imageConfig())
			other := digestOf([]byte(tt.name))
			raw, digest := encode(t, index{Manifests: tt.entries(own, other)})
			f.on(host+v2+repoPath+manifests+digest, serve(raw))
			report := cycle(t, &hub{work: work(nil, img(repository, digest))}, transport)
			if got := report.Results[none].Meta; got.State != tt.want || got.Arch != tt.wantArch {
				t.Fatalf("meta = %+v, want state %q arch %q", got, tt.want, tt.wantArch)
			}
		})
	}
}

func TestCycleRefusesWorkItCannotName(t *testing.T) {
	_, transport := newFake(t)
	for _, image := range []imagedata.RegistryImage{
		img("Not A Repository", digestOf(nil)), img(repository+":tag", digestOf(nil)), img(repository, "sha256:short"),
	} {
		if got := stateOf(t, cycle(t, &hub{work: work(nil, image)}, transport)); got != imagedata.RegistryInvalid {
			t.Fatalf("%+v: state = %q, want invalid", image, got)
		}
	}
}

func TestCycleMapsRegistryAnswersToStates(t *testing.T) {
	raw, digest := encode(t, manifest{})
	manifestKey := host + v2 + repoPath + manifests + digest
	tests := []struct {
		name  string
		route http.HandlerFunc
		want  string
	}{
		{"not found", nil, imagedata.RegistryMissing},
		{"forbidden", status(http.StatusForbidden), imagedata.RegistryAuth},
		{"unauthorized without a challenge", status(http.StatusUnauthorized), imagedata.RegistryAuth},
		{"server error", status(http.StatusInternalServerError), imagedata.RegistryUnreachable},
		{"another content than the digest names", serve([]byte("{}")), imagedata.RegistryInvalid},
		{"a manifest without a config", serve(raw), imagedata.RegistryInvalid},
		{"an answer over the cap", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat(" ", oversize)))
		}, imagedata.RegistryTooLarge},
		{"a body cut short", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "10")
			_, _ = w.Write([]byte("{"))
		}, imagedata.RegistryUnreachable},
		{"a dropped connection", func(w http.ResponseWriter, _ *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		}, imagedata.RegistryUnreachable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, transport := newFake(t)
			if tt.route != nil {
				f.on(manifestKey, tt.route)
			}
			if got := stateOf(t, cycle(t, &hub{work: work(nil, img(repository, digest))}, transport)); got != tt.want {
				t.Fatalf("state = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCycleRefusesManifestsItCannotSize(t *testing.T) {
	notJSON := []byte("not json")
	tests := []struct {
		name string
		m    any
		want string
	}{
		{"not json", nil, imagedata.RegistryInvalid},
		{"a negative config size", manifest{Config: config{Digest: digestOf(nil), Size: negative}}, imagedata.RegistryInvalid},
		{"a config over the cap", manifest{Config: config{Digest: digestOf(nil), Size: oversize}}, imagedata.RegistryTooLarge},
		{"a negative layer", manifest{Config: config{Digest: digestOf(nil)}, Layers: []layer{{Size: negative}}}, imagedata.RegistryInvalid},
		{"sizes that overflow", manifest{Config: config{Digest: digestOf(nil), Size: one}, Layers: []layer{{Size: maxInt64}}},
			imagedata.RegistryInvalid},
		{"a config that is not json", manifest{Config: config{Digest: digestOf(notJSON), Size: int64(len(notJSON))}}, imagedata.RegistryInvalid},
		{"a config the registry lacks", manifest{Config: config{Digest: digestOf([]byte("gone"))}}, imagedata.RegistryMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, transport := newFake(t)
			raw, digest := notJSON, digestOf(notJSON)
			if tt.m != nil {
				raw, digest = encode(t, tt.m)
			}
			f.on(host+v2+repoPath+manifests+digest, serve(raw))
			f.on(host+v2+repoPath+blobs+digestOf(notJSON), serve(notJSON))
			if got := stateOf(t, cycle(t, &hub{work: work(nil, img(repository, digest))}, transport)); got != tt.want {
				t.Fatalf("state = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCycleFollowsABlobRedirectWithoutTheCredential(t *testing.T) {
	f, transport := newFake(t)
	rawConfig, configDigest := encode(t, imageConfig())
	rawManifest, digest := encode(t, manifest{Config: config{Digest: configDigest, Size: int64(len(rawConfig))}})
	f.on(host+v2+repoPath+manifests+digest, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(authorize) != basicPair {
			w.Header().Set(authHeader, `Basic realm="registry"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(rawManifest)
	})
	f.on(host+v2+repoPath+blobs+configDigest, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://"+cdnHost+"/blob", http.StatusTemporaryRedirect)
	})
	f.on(cdnHost+"/blob", serve(rawConfig))
	report := cycle(t, &hub{work: work(secretRef(), img(repository, digest))}, transport, pullSecret(t, login(host)))
	if got := stateOf(t, report); got != imagedata.RegistryOK {
		t.Fatalf("state = %q, want ok", got)
	}
	if got := f.sent(host, v2+repoPath+blobs+configDigest); len(got) != one || got[none] != basicPair {
		t.Fatalf("the registry got %q, want the credential once", got)
	}
	if got := f.sent(cdnHost, "/blob"); len(got) != one || got[none] != "" {
		t.Fatalf("the redirect target got %q, want no Authorization header", got)
	}
}

func TestCycleRefusesUnsafeRedirects(t *testing.T) {
	tests := []struct {
		name     string
		location string
	}{
		{"plain http", "http://" + cdnHost + "/blob"},
		{"the metadata address", "https://169.254.169.254/latest"},
		{"loopback", "https://[::1]/blob"},
		{"no location", ""},
		{"a loop", "https://" + cdnHost + "/loop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, transport := newFake(t)
			_, digest := encode(t, manifest{})
			f.on(host+v2+repoPath+manifests+digest, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Location", tt.location)
				w.WriteHeader(http.StatusFound)
			})
			f.on(cdnHost+"/loop", func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/loop", http.StatusMovedPermanently)
			})
			if got := stateOf(t, cycle(t, &hub{work: work(nil, img(repository, digest))}, transport)); got != imagedata.RegistryInvalid {
				t.Fatalf("state = %q, want invalid", got)
			}
		})
	}
}
