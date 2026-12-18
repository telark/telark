package authz

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	dataconstants "github.com/telark/telark/internal/data/constants"
	globalshared "github.com/telark/telark/internal/data/shared"
	"github.com/telark/telark/internal/x-ware/authz"
	authenticationv1 "k8s.io/api/authentication/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	reviewNamespace  = "telark-system"
	reviewCallers    = "auth=telark-auth-service, discovery=telark-discovery-service"
	authAccount      = "system:serviceaccount:telark-system:telark-auth-service"
	tokenAuth        = "header.auth.signature"
	tokenOtherNS     = "header.other-namespace.signature"
	tokenUnknown     = "header.unknown-account.signature"
	tokenAudience    = "header.wrong-audience.signature"
	tokenNoAudience  = "header.no-audience.signature"
	tokenRejected    = "header.rejected.signature"
	tokenOutage      = "header.outage.signature"
	oldSharedToken   = "Zx81kQp0aVb7TnE4sYc2LmR9dHw6JuG3oXf5CiK8NtB1MvAq"
	verdictLifetime  = 60 * time.Second
	verdictCacheSize = 1024
	oneReview        = 1
	outageMessage    = "token review failed: the API server is away"
	outageCalls      = 2
)

// The fake API server: what a TokenReview answers for each token, and how many reviews it was asked for.
type reviewServer struct {
	statuses map[string]authenticationv1.TokenReviewStatus
	reviews  atomic.Int64
}

func newReviewServer() *reviewServer {
	telark := []string{dataconstants.ServiceTokenAudience}
	account := func(name string, audiences []string) authenticationv1.TokenReviewStatus {
		return authenticationv1.TokenReviewStatus{Authenticated: true, Audiences: audiences,
			User: authenticationv1.UserInfo{Username: name}}
	}
	return &reviewServer{statuses: map[string]authenticationv1.TokenReviewStatus{
		tokenAuth:       account(authAccount, telark),
		tokenOtherNS:    account("system:serviceaccount:default:telark-auth-service", telark),
		tokenUnknown:    account("system:serviceaccount:telark-system:telark-ui-service", telark),
		tokenAudience:   account(authAccount, []string{"https://kubernetes.default.svc"}),
		tokenNoAudience: account(authAccount, nil),
		tokenRejected:   {Error: "token expired"},
	}}
}

func (s *reviewServer) verifier(t *testing.T) authz.ServiceVerifier {
	t.Helper()
	t.Setenv(globalshared.EnvPodNamespace, reviewNamespace)
	t.Setenv(dataconstants.EnvServiceCallers, reviewCallers)

	client := fake.NewClientset()
	client.PrependReactor("create", "tokenreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
		s.reviews.Add(1)
		review, ok := action.(k8stesting.CreateAction).GetObject().(*authenticationv1.TokenReview)
		if !ok || review.Spec.Token == tokenOutage {
			return true, nil, errors.New("the API server is away")
		}
		if len(review.Spec.Audiences) != 1 || review.Spec.Audiences[0] != dataconstants.ServiceTokenAudience {
			return true, nil, fmt.Errorf("review asked for the audiences %v", review.Spec.Audiences)
		}
		review.Status = s.statuses[review.Spec.Token]
		return true, review, nil
	})

	verifier, err := authz.NewServiceVerifierFromEnv(client.AuthenticationV1().TokenReviews())
	if err != nil {
		t.Fatalf("NewServiceVerifierFromEnv: %v", err)
	}
	return verifier
}

// The API server's verdict names the ServiceAccount, and only one the chart listed, in the release
// namespace and for the telark audience, is a service. The shared token of older releases is none.
func TestServiceTokenVerdicts(t *testing.T) {
	server := newReviewServer()
	verifier := server.verifier(t)

	tests := []struct {
		name, token, service string
		reviews              int64
	}{
		{"a listed account", tokenAuth, testService, oneReview},
		{"the same account in another namespace", tokenOtherNS, "", oneReview},
		{"an account the chart did not list", tokenUnknown, "", oneReview},
		{"a token for another audience", tokenAudience, "", oneReview},
		{"an API server that names no audience", tokenNoAudience, "", oneReview},
		{"a token the API server rejects", tokenRejected, "", oneReview},
		{"the old shared token", oldSharedToken, "", oneReview},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := server.reviews.Load()
			service, err := verifier.ServiceForToken(t.Context(), tc.token)
			if service != tc.service || (tc.service == "") != errors.Is(err, authz.ErrServiceTokenInvalid) {
				t.Errorf("ServiceForToken = %q, %v, want %q", service, err, tc.service)
			}
			if asked := server.reviews.Load() - before; asked != tc.reviews {
				t.Errorf("token reviews = %d, want %d", asked, tc.reviews)
			}
		})
	}
}

// A verdict, a refusal included, is kept for 60 seconds and no longer: a deleted pod's token dies then at the latest.
func TestServiceVerdictIsCachedForAMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := newReviewServer()
		verifier := server.verifier(t)

		for _, token := range []string{tokenAuth, tokenRejected} {
			before := server.reviews.Load()
			_, first := verifier.ServiceForToken(t.Context(), token)
			time.Sleep(verdictLifetime - time.Second)
			_, second := verifier.ServiceForToken(t.Context(), token)
			if asked := server.reviews.Load() - before; asked != 1 || !errors.Is(second, first) {
				t.Errorf("%s: reviews within the minute = %d (%v, then %v), want 1 and the same verdict", token, asked, first, second)
			}

			time.Sleep(time.Second)
			if _, err := verifier.ServiceForToken(t.Context(), token); !errors.Is(err, first) {
				t.Errorf("%s: verdict after the minute = %v, want %v", token, err, first)
			}
			if asked := server.reviews.Load() - before; asked != 2 {
				t.Errorf("%s: reviews after the minute = %d, want 2", token, asked)
			}
		}
	})
}

// A caller that sends a new token each time can't grow the cache: at its cap it starts over.
func TestServiceVerdictCacheIsCapped(t *testing.T) {
	server := newReviewServer()
	verifier := server.verifier(t)

	if _, err := verifier.ServiceForToken(t.Context(), tokenAuth); err != nil {
		t.Fatalf("ServiceForToken: %v", err)
	}
	for i := range verdictCacheSize {
		_, _ = verifier.ServiceForToken(t.Context(), fmt.Sprintf("header.%d.signature", i))
	}
	before := server.reviews.Load()
	if service, err := verifier.ServiceForToken(t.Context(), tokenAuth); service != testService || err != nil {
		t.Errorf("ServiceForToken after the cache started over = %q, %v, want auth", service, err)
	}
	if asked := server.reviews.Load() - before; asked != oneReview {
		t.Errorf("reviews for a dropped verdict = %d, want 1", asked)
	}
}

// An outage is no verdict: it is neither cached nor read as a bad token.
func TestTokenReviewOutageIsNoVerdict(t *testing.T) {
	server := newReviewServer()
	verifier := server.verifier(t)

	for range outageCalls {
		_, err := verifier.ServiceForToken(t.Context(), tokenOutage)
		if err == nil || errors.Is(err, authz.ErrServiceTokenInvalid) || !strings.Contains(err.Error(), outageMessage) {
			t.Errorf("ServiceForToken during an outage = %v, want the wrapped cause", err)
		}
	}
	if asked := server.reviews.Load(); asked != outageCalls {
		t.Errorf("reviews = %d, want 2: an outage must not be cached", asked)
	}
}

func TestServiceCallersMustNameAccounts(t *testing.T) {
	for _, callers := range []string{"", "auth", "auth=", "=telark-auth-service", "auth=telark-auth-service,"} {
		t.Setenv(dataconstants.EnvServiceCallers, callers)
		_, err := authz.NewServiceVerifierFromEnv(fake.NewClientset().AuthenticationV1().TokenReviews())
		want := fmt.Sprintf("TELARK_SERVICE_CALLERS names no service account: %q", callers)
		if err == nil || err.Error() != want {
			t.Errorf("callers %q: error = %v, want %q", callers, err, want)
		}
	}
}

// Two services on one ServiceAccount can't be told apart, so the receiver refuses to start.
func TestServiceCallersMustNotShareAnAccount(t *testing.T) {
	t.Setenv(dataconstants.EnvServiceCallers, "auth=telark-shared,discovery=telark-shared")
	_, err := authz.NewServiceVerifierFromEnv(fake.NewClientset().AuthenticationV1().TokenReviews())
	want := `TELARK_SERVICE_CALLERS gives the service account "telark-shared" to two services`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

// Through the middleware: a listed account's token reaches the handler, a bad token is 401 and an outage 503.
func TestMiddlewareVerifiesServiceTokens(t *testing.T) {
	tests := []struct {
		name, token string
		status      int
	}{
		{"a listed account", tokenAuth, http.StatusOK},
		{"a token for another audience", tokenAudience, http.StatusUnauthorized},
		{"an account the chart did not list", tokenUnknown, http.StatusUnauthorized},
		{"the old shared token", oldSharedToken, http.StatusUnauthorized},
		{"an API server outage", tokenOutage, http.StatusServiceUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			config := newTestConfig(stubResolver{})
			config.Services = newReviewServer().verifier(t)
			r := request(testInternalKey)
			r.Header.Set(dataconstants.HeaderServiceToken, tc.token)
			r.Header.Set(dataconstants.HeaderUserID, testUserID)

			rec, got := serve(t, config, r)

			if rec.Code != tc.status || got.called != (tc.status == http.StatusOK) {
				t.Fatalf("status = %d, handler ran = %t, want %d", rec.Code, got.called, tc.status)
			}
			if got.identity.Internal != (tc.status == http.StatusOK) {
				t.Errorf("identity = %+v, want internal only behind a listed account's token", got.identity)
			}
		})
	}
}
