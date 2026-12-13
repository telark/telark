package images_test

import (
	"slices"
	"testing"

	"github.com/telark/telark/internal/data/images"
)

func TestUsageKeys(t *testing.T) {
	series := images.SeriesID("docker.io/library/nginx", "sha256:ab", "shop", "deployment", "web", "app")
	cases := []struct{ name, got, want string }{
		{"series", series, "docker.io/library/nginx|sha256:ab|shop|deployment|web|app"},
		{"hourly key", images.UsageHourlyKey(series), "images:ru:h:" + series},
		{"daily key", images.UsageDailyKey(series), "images:ru:d:" + series},
		{"repository key", images.UsageRepositoryKey("docker.io/library/nginx"), "images:ru:repo:docker.io/library/nginx"},
		{"comparison key", images.ComparisonKey("shop", "deployment", "web"), "images:cmp:shop/deployment/web"},
		{"extra key", images.UsageExtraKey(series), "images:ru:x:" + series},
		{"health key", images.UsageHealthKey, "images:ru:health"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}

func TestDecodeHealth(t *testing.T) {
	const score, at = 70, 5
	got := images.DecodeHealth(`{"score":70,"reasons":["restarts"],"at":5}`)
	if got == nil || got.Score != score || !slices.Equal(got.Reasons, []string{"restarts"}) || got.At != at {
		t.Errorf("health = %+v", got)
	}
	for _, value := range []any{nil, "{broken", score} {
		if got := images.DecodeHealth(value); got != nil {
			t.Errorf("DecodeHealth(%v) = %+v, want nil", value, got)
		}
	}
}
