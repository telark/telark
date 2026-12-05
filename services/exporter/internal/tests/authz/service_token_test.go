package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"

	dataconstants "github.com/telark/telark/internal/data/constants"
	globalshared "github.com/telark/telark/internal/data/shared"
	authendpoints "github.com/telark/telark/internal/rest/endpoints/auth"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	authenticationv1 "k8s.io/api/authentication/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	releaseNamespace = "telark-system"
	serviceCallers   = "auth=telark-auth-service-sa,discovery=telark-discovery-service-sa"
	authAccount      = "system:serviceaccount:telark-system:telark-auth-service-sa"
	discoveryAccount = "system:serviceaccount:telark-system:telark-discovery-service-sa"
	uiAccount        = "system:serviceaccount:telark-system:telark-ui-service-sa"
	apiAudience      = "https://kubernetes.default.svc"

	testServiceToken    = "token-of-auth"
	tokenWrongAudience  = "token-of-auth-for-the-api-server"
	tokenUnknownAccount = "token-of-ui"
	tokenOfDiscovery    = "token-of-discovery"
	oldSharedToken      = "Zx81kQp0aVb7TnE4sYc2LmR9dHw6JuG3oXf5CiK8NtB1MvAq"
)

// What the API server answers a TokenReview for each token: one it does not know is not authenticated.
var tokenVerdicts = map[string]authenticationv1.TokenReviewStatus{
	testServiceToken:    reviewed(authAccount, dataconstants.ServiceTokenAudience),
	tokenWrongAudience:  reviewed(authAccount, apiAudience),
	tokenUnknownAccount: reviewed(uiAccount, dataconstants.ServiceTokenAudience),
	tokenOfDiscovery:    reviewed(discoveryAccount, dataconstants.ServiceTokenAudience),
}

func reviewed(account, audience string) authenticationv1.TokenReviewStatus {
	return authenticationv1.TokenReviewStatus{
		Authenticated: true,
		Audiences:     []string{audience},
		User:          authenticationv1.UserInfo{Username: account},
	}
}

func serviceVerifier(t *testing.T) xauthz.ServiceVerifier {
	t.Helper()
	t.Setenv(globalshared.EnvPodNamespace, releaseNamespace)
	t.Setenv(dataconstants.EnvServiceCallers, serviceCallers)

	client := fake.NewClientset()
	client.PrependReactor("create", "tokenreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
		review, ok := action.(k8stesting.CreateAction).GetObject().(*authenticationv1.TokenReview)
		if ok {
			review.Status = tokenVerdicts[review.Spec.Token]
		}
		return true, review, nil
	})

	verifier, err := xauthz.NewServiceVerifierFromEnv(client.AuthenticationV1().TokenReviews())
	if err != nil {
		t.Fatalf("building the service verifier: %v", err)
	}
	return verifier
}

// An Internal route opens only to a ServiceAccount the chart listed, with a token minted for telark, and only to
// the services the capability map names for it: discovery never reads a user's passkeys.
func TestInternalRouteTakesOnlyListedServiceAccounts(t *testing.T) {
	handler, err := guardedRouter(serviceVerifier(t), authendpoints.GetAllInternalPasskeysByUser)
	if err != nil {
		t.Fatalf("building guarded router: %v", err)
	}

	cases := []struct {
		name, token string
		want        int
	}{
		{"a listed account", testServiceToken, http.StatusOK},
		{"a token for another audience", tokenWrongAudience, http.StatusUnauthorized},
		{"an account the chart did not list", tokenUnknownAccount, http.StatusUnauthorized},
		{"the old shared token", oldSharedToken, http.StatusUnauthorized},
		{"a listed account of a service that does not call the route", tokenOfDiscovery, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
				pathFor(authendpoints.GetAllInternalPasskeysByUser), nil)
			request.Header.Set(dataconstants.HeaderServiceToken, tc.token)
			request.Header.Set(dataconstants.HeaderUserID, subjectUserID)

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != tc.want {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.want)
			}
			if echoed := recorder.Body.String(); (echoed == subjectUserID) != (tc.want == http.StatusOK) {
				t.Fatalf("handler answered %q", echoed)
			}
		})
	}
}
