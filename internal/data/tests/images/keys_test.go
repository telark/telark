package images_test

import (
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
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}
