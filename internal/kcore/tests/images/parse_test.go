package images_test

import (
	"strings"
	"testing"

	"github.com/telark/telark/internal/kcore/images"
)

const (
	nginxRepo    = "docker.io/library/nginx"
	sha256Prefix = "sha256:"
	nginxAt      = "nginx@" + sha256Prefix
	tag127       = "1.27"
	sha256Hex    = 64
	sha512Hex    = 128
	major        = 1
	minor127     = 27
	minor25      = 25
	patch        = 3
	nineDigits   = 123456789
	newer        = 1
	equal        = 0
	older        = -1
)

var (
	hexA    = strings.Repeat("a", sha256Hex)
	hexB    = strings.Repeat("b", sha256Hex)
	digestA = sha256Prefix + hexA
	digestB = sha256Prefix + hexB
)

// Kept in step with the analyzer's IMAGE_TABLE (services/analyzer/tests/test_helpers_cov.py): both name a repository the same way.
func TestParseReference(t *testing.T) {
	cases := []struct {
		spec string
		want images.Reference
		ok   bool
	}{
		{"nginx", images.Reference{Repository: nginxRepo}, true},
		{"nginx:1.27", images.Reference{Repository: nginxRepo, Tag: tag127}, true},
		{"telarklabnope/nope:1", images.Reference{Repository: "docker.io/telarklabnope/nope", Tag: "1"}, true},
		{"registry.k8s.io/pause:3.10", images.Reference{Repository: "registry.k8s.io/pause", Tag: "3.10"}, true},
		{"localhost:5000/team/app:1", images.Reference{Repository: "localhost:5000/team/app", Tag: "1"}, true},
		{"localhost/app", images.Reference{Repository: "localhost/app"}, true},
		{"my.reg:5000/app", images.Reference{Repository: "my.reg:5000/app"}, true},
		{"ghcr.io/o/r@" + digestA, images.Reference{Repository: "ghcr.io/o/r", Digest: digestA}, true},
		{"nginx:1.27@" + digestB, images.Reference{Repository: nginxRepo, Tag: tag127, Digest: digestB}, true},
		{"registry.k8s.io/Pause:3.10", images.Reference{}, false},
		{"a b", images.Reference{}, false},
		{"", images.Reference{}, false},
		{"ghcr.io/" + strings.Repeat("r", images.MaxReferenceBytes), images.Reference{}, false},
	}
	for _, c := range cases {
		got, ok := images.ParseReference(c.spec)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseReference(%q) = %+v, %t, want %+v, %t", c.spec, got, ok, c.want, c.ok)
		}
	}
}

func TestParseImageID(t *testing.T) {
	sha512 := "sha512:" + strings.Repeat("c", sha512Hex)
	cases := []struct {
		name string
		id   string
		want images.ImageID
		ok   bool
	}{
		{"docker-pullable", "docker-pullable://" + nginxAt + hexA, images.ImageID{Digest: digestA}, true},
		{"containerd repo digest", nginxRepo + "@" + digestA, images.ImageID{Digest: digestA}, true},
		{"registry with a port", "localhost:5000/team/app@" + digestB, images.ImageID{Digest: digestB}, true},
		{"sha512", "ghcr.io/o/r@" + sha512, images.ImageID{Digest: sha512}, true},
		{"docker config ID", "docker://" + digestA, images.ImageID{Digest: digestA, Local: true}, true},
		{"bare config ID", digestA, images.ImageID{Digest: digestA, Local: true}, true},
		{"empty", "", images.ImageID{}, false},
		{"bad algorithm", "nginx@md5:" + hexA, images.ImageID{}, false},
		{"short hex", nginxAt + strings.TrimSuffix(hexA, "a"), images.ImageID{}, false},
		{"long hex", nginxAt + hexA + "a", images.ImageID{}, false},
		{"upper case hex", nginxAt + strings.ToUpper(hexA), images.ImageID{}, false},
		{"sha512 with a sha256 length", "nginx@sha512:" + hexA, images.ImageID{}, false},
		{"no digest", "docker-pullable://nginx:1.27", images.ImageID{}, false},
		{"over the guard", strings.Repeat("r", images.MaxReferenceBytes-sha256Hex) + "@" + digestA, images.ImageID{}, false},
	}
	for _, c := range cases {
		got, ok := images.ParseImageID(c.id)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: ParseImageID(%q) = %+v, %t, want %+v, %t", c.name, c.id, got, ok, c.want, c.ok)
		}
	}
}

func TestVersionOf(t *testing.T) {
	cases := []struct {
		tag  string
		want images.Version
		ok   bool
	}{
		{tag127, images.Version{Major: major, Minor: minor127}, true},
		{"v1.27.3", images.Version{Major: major, Minor: minor127, Patch: patch}, true},
		{"1.25-alpine", images.Version{Major: major, Minor: minor25, Flavor: "alpine"}, true},
		{"1.25.3-alpine3.20", images.Version{Major: major, Minor: minor25, Patch: patch, Flavor: "alpine3.20"}, true},
		{"123456789.0", images.Version{Major: nineDigits}, true},
		{"latest", images.Version{}, false},
		{"", images.Version{}, false},
		{"20240115", images.Version{}, false},
		{"2024-01-15", images.Version{}, false},
		{"7", images.Version{}, false},
		{"1.2.3.4", images.Version{}, false},
		{"1234567890.0", images.Version{}, false},
		{"1.27-", images.Version{}, false},
		{"1.27_alpine", images.Version{}, false},
	}
	for _, c := range cases {
		got, ok := images.VersionOf(c.tag)
		if got != c.want || ok != c.ok {
			t.Errorf("VersionOf(%q) = %+v, %t, want %+v, %t", c.tag, got, ok, c.want, c.ok)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{tag127, "1.25", newer},
		{"1.25", tag127, older},
		{tag127, "v1.27.0", equal},
		{"2.0", "1.99.99", newer},
		{"1.27.1", "1.27.2", older},
	}
	for _, c := range cases {
		a, _ := images.VersionOf(c.a)
		b, _ := images.VersionOf(c.b)
		if got := images.Compare(a, b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
