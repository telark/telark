package request

import (
	"testing"

	"github.com/telark/telark/internal/rest/utils/request"
)

const (
	strongTag = `"v1"`
	weakTag   = `W/"v1"`
)

func TestMatchesIfNoneMatch(t *testing.T) {
	cases := []struct {
		name, header, etag string
		want               bool
	}{
		{"same strong tag", strongTag, strongTag, true},
		{"weakened by a proxy", weakTag, strongTag, true},
		{"strong form of a weak tag", strongTag, weakTag, true},
		{"both weak", weakTag, weakTag, true},
		{"one of a list", `"v0" ,` + weakTag + `, "v2"`, strongTag, true},
		{"wildcard", "*", weakTag, true},
		{"another tag", `W/"v2"`, weakTag, false},
		{"a list without it", `"v0", W/"v2"`, strongTag, false},
		{"no header", "", weakTag, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := request.MatchesIfNoneMatch(c.header, c.etag); got != c.want {
				t.Errorf("MatchesIfNoneMatch(%q, %q) = %t, want %t", c.header, c.etag, got, c.want)
			}
		})
	}
}
