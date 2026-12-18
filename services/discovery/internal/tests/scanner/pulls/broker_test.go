package pulls_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/pulls"
	"github.com/telark/telark/services/discovery/internal/tests/scanner/testutil"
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

func TestBrokerAnswersEveryWaitOnOneRepository(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := pulls.New()
		got := make(chan string)
		ask := func(wait time.Duration) { got <- b.Ask(t.Context(), testutil.Private, wait) }
		go ask(time.Second)
		for range 2 {
			go ask(time.Minute)
		}
		// The first one gives up and leaves the others waiting.
		if token := <-got; token != "" {
			t.Fatalf("token = %q", token)
		}
		if waiting := b.Waiting(); len(waiting) != 1 {
			t.Fatalf("waiting = %v", waiting)
		}
		if !b.Answer(imagedata.ScanPullToken{Repository: testutil.Private, Token: "t0ken"}) {
			t.Fatal("the answer was refused")
		}
		for range 2 {
			if token := <-got; token != "t0ken" {
				t.Fatalf("token = %q", token)
			}
		}
		if len(b.Waiting()) != 0 {
			t.Fatal("an answered question still waits")
		}
	})
}
