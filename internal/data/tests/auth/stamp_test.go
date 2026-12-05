package auth

import (
	"maps"
	"testing"

	"github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/constants"
)

const (
	generation = "7"
	linkDigest = "digest"
)

func TestStampHeadersCarryOnlyTheSetFields(t *testing.T) {
	cases := []struct {
		name  string
		stamp auth.Stamp
		want  map[string]string
	}{
		{"unstamped", auth.Stamp{}, map[string]string{}},
		{"generation only", auth.Stamp{Generation: generation}, map[string]string{constants.HeaderAuthGeneration: generation}},
		{"link only", auth.Stamp{Link: linkDigest}, map[string]string{constants.HeaderAuthLink: linkDigest}},
		{"both", auth.Stamp{Generation: generation, Link: linkDigest}, map[string]string{
			constants.HeaderAuthGeneration: generation,
			constants.HeaderAuthLink:       linkDigest,
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.stamp.Headers(); !maps.Equal(got, c.want) {
				t.Fatalf("Headers() = %v, want %v", got, c.want)
			}
		})
	}
}
