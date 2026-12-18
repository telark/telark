package registry_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/registry"
	"k8s.io/client-go/kubernetes/fake"
)

type scannerFake struct {
	waiting   []string
	err       error
	answerErr error
	answers   chan imagedata.ScanPullToken
	// What discovery allows, every waiting repository unless set.
	allowed *imagedata.ScanPulls
	hubErr  error
}

func (s *scannerFake) Pulls(context.Context) ([]string, error) { return s.waiting, s.err }

func (s *scannerFake) AnswerPull(_ context.Context, token imagedata.ScanPullToken) error {
	s.answers <- token
	return s.answerErr
}

func pullReader(t *testing.T, s *scannerFake, transport http.RoundTripper, log *recorder) *registry.Reader {
	t.Helper()
	s.answers = make(chan imagedata.ScanPullToken, imagedata.MaxRegistryBatch)
	if s.allowed == nil && s.hubErr == nil {
		s.allowed = &imagedata.ScanPulls{Repositories: s.waiting}
	}
	return registry.New(registry.Settings{
		Kube: fake.NewClientset(pullSecret(t, login(host))), Transport: transport, Logger: log,
		Hub:      &hub{work: work(secretRef()), pullable: s.allowed, pullsErr: s.hubErr},
		Interval: interval, Scanner: s, PullInterval: time.Millisecond,
	})
}

func challenged(header string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(authHeader, header)
		w.WriteHeader(http.StatusUnauthorized)
	}
}

func TestReaderGivesTheScannerAScopedToken(t *testing.T) {
	f, transport := newFake(t)
	f.on(host+v2, challenged(realmHeader))
	f.on(authHost+tokenPath, func(w http.ResponseWriter, r *http.Request) {
		if scope := r.URL.Query().Get("scope"); scope != "repository:"+repoPath+":pull" {
			t.Errorf("scope = %q", scope)
		}
		token(`{"token":"t0ken"}`)(w, r)
	})
	s := &scannerFake{waiting: []string{repository}}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	reader := pullReader(t, s, transport, &recorder{})
	go func() { reader.Run(ctx); close(done) }()
	// The first answers may come before the first work list named the Secret.
	deadline := time.After(wait)
	for given := (imagedata.ScanPullToken{}); given.Token != "t0ken"; {
		select {
		case given = <-s.answers:
		case <-deadline:
			t.Fatal("no token")
		}
	}
	cancel()
	<-done
	if got := f.sent(authHost, tokenPath); got[none] != basicPair {
		t.Fatalf("the realm got %q", got[none])
	}
}

func TestReaderKeepsItsCredential(t *testing.T) {
	tests := []struct {
		name, repository string
		route            http.HandlerFunc
	}{
		{"a registry with Basic alone", repository, challenged(`Basic realm="r"`)},
		{"a registry that asks for nothing", repository, status(http.StatusOK)},
		{"a registry that is away", repository, status(http.StatusBadGateway)},
		{"a realm outside the registry's domain", repository, challenged(`Bearer realm="https://evil.test/token"`)},
		{"a registry the Secret does not name", "other.example.org/a/b", nil},
		{"what is no repository", "nginx", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, transport := newFake(t)
			if tt.route != nil {
				f.on(host+v2, tt.route)
			}
			s := &scannerFake{waiting: []string{tt.repository}, answerErr: errInjected}
			log := &recorder{}
			reader := pullReader(t, s, transport, log)
			reader.Cycle(t.Context())
			reader.AnswerPulls(t.Context())
			if given := <-s.answers; given.Token != "" || given.Repository != tt.repository || len(log.warns) != one {
				t.Fatalf("answer = %+v, warnings = %v", given, log.warns)
			}
		})
	}
}

func TestReaderAsksForNothingWhenNoScanWaits(t *testing.T) {
	_, transport := newFake(t)
	log := &recorder{}
	s := &scannerFake{}
	reader := pullReader(t, s, transport, log)
	reader.AnswerPulls(t.Context())
	s.err = errInjected
	reader.AnswerPulls(t.Context())
	if len(s.answers) != none || len(log.warns) != one {
		t.Fatalf("answers = %d, warnings = %v", len(s.answers), log.warns)
	}
}

func TestReaderMintsNoTokenDiscoveryDoesNotAllow(t *testing.T) {
	for name, s := range map[string]*scannerFake{
		"a repository it does not allow": {allowed: &imagedata.ScanPulls{}},
		"a check that failed":            {hubErr: errInjected},
	} {
		t.Run(name, func(t *testing.T) {
			f, transport := newFake(t)
			f.on(host+v2, challenged(realmHeader))
			f.on(authHost+tokenPath, token(`{"token":"t0ken"}`))
			s.waiting = []string{repository}
			log := &recorder{}
			reader := pullReader(t, s, transport, log)
			reader.Cycle(t.Context())
			reader.AnswerPulls(t.Context())
			if len(f.sent(host, v2)) != none || len(f.sent(authHost, tokenPath)) != none {
				t.Fatal("the registry was asked")
			}
			if s.hubErr != nil {
				if len(s.answers) != none || len(log.warns) != one ||
					log.warns[none] != "[registry] scanner pulls not checked, none answered: "+errInjected.Error() {
					t.Fatalf("answers = %d, warnings = %v", len(s.answers), log.warns)
				}
				return
			}
			if given := <-s.answers; given != (imagedata.ScanPullToken{Repository: repository}) {
				t.Fatalf("answer = %+v", given)
			}
		})
	}
}
