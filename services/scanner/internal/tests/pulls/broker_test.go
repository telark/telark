package pulls_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/scanner/internal/pulls"
	"github.com/telark/telark/services/scanner/internal/tests/testutil"
)

func TestBrokerPassesOneAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := pulls.New()
		got := make(chan string)
		go func() { got <- b.Ask(t.Context(), testutil.Private, time.Minute) }()
		synctest.Wait()
		if waiting := b.Waiting(); len(waiting) != 1 || waiting[0] != testutil.Private {
			t.Fatalf("waiting = %v", waiting)
		}
		for _, refused := range []imagedata.ScanPullToken{
			{Repository: testutil.Repository, Token: "t"}, {Repository: testutil.Private, Token: "a\nb"},
			{Repository: testutil.Private, Token: strings.Repeat("x", imagedata.MaxPullTokenBytes+1)},
		} {
			if b.Answer(refused) {
				t.Errorf("took an answer for %q of %d bytes", refused.Repository, len(refused.Token))
			}
		}
		answer := imagedata.ScanPullToken{Repository: testutil.Private, Token: "t0ken"}
		if !b.Answer(answer) || b.Answer(answer) {
			t.Error("want exactly one answer taken")
		}
		if token := <-got; token != "t0ken" {
			t.Fatalf("token = %q", token)
		}
	})
}

func TestBrokerStopsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := pulls.New()
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		if b.Ask(t.Context(), testutil.Private, time.Minute) != "" || b.Ask(canceled, testutil.Private, time.Minute) != "" {
			t.Fatal("an unanswered question has a token")
		}
		if len(b.Waiting()) != 0 {
			t.Fatal("a question outlived its scan")
		}
	})
}
