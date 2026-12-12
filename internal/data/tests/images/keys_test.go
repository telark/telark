package images_test

import (
	"strings"
	"testing"

	"github.com/telark/telark/internal/data/images"
)

func TestKeys(t *testing.T) {
	cases := []struct{ name, got, want string }{
		{"workload member", images.WorkloadMember("shop", "deployment", "web"), "shop/deployment/web"},
		{"workload key", images.WorkloadKey("shop", "deployment", "web"), "images:wc:shop/deployment/web"},
		{"repository key", images.RepositoryKey("docker.io/library/nginx"), "images:repo:docker.io/library/nginx"},
		{"history key", images.HistoryKey("docker.io/library/nginx"), "images:hist:docker.io/library/nginx"},
		{"container field", images.ContainerField("app", false), "c/app"},
		{"init container field", images.ContainerField("migrate", true), "i/migrate"},
		{"registry field", images.RegistryField("ghcr.io/acme/tool", "sha256:1"), "ghcr.io/acme/tool@sha256:1"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}

func TestValidDigest(t *testing.T) {
	const (
		prefix = "sha256:"
		blocks = 4
		first  = 1
	)
	hex := strings.Repeat("0123456789abcdef", blocks)
	cases := map[string]bool{
		prefix + hex:                        true,
		"sha512:" + hex:                     false,
		hex:                                 false,
		prefix + hex[first:]:                false,
		prefix + strings.ToUpper(hex):       false,
		prefix + hex[:len(hex)-first] + "/": false,
		prefix + hex + "0":                  false,
	}
	for digest, want := range cases {
		if got := images.ValidDigest(digest); got != want {
			t.Errorf("ValidDigest(%q) = %t, want %t", digest, got, want)
		}
	}
}
