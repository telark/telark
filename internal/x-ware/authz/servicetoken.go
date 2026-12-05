package authz

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	dataconstants "github.com/telark/telark/internal/data/constants"
	dataerrors "github.com/telark/telark/internal/data/errors"
	globalshared "github.com/telark/telark/internal/data/shared"
	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	authenticationclient "k8s.io/client-go/kubernetes/typed/authentication/v1"
)

// The API server stays the authority on a caller's token: this side only maps the ServiceAccount it
// names, in the release namespace, to the service the chart listed for it.
func NewServiceVerifierFromEnv(reviews authenticationclient.TokenReviewInterface) (ServiceVerifier, error) {
	callers := os.Getenv(dataconstants.EnvServiceCallers)
	accounts := map[string]string{}
	for pair := range strings.SplitSeq(callers, callerSeparator) {
		service, account, found := strings.Cut(strings.TrimSpace(pair), callerAssignment)
		if !found || service == dataconstants.EmptyString || account == dataconstants.EmptyString {
			return nil, fmt.Errorf(string(dataerrors.ErrAuthzServiceCallerUnset), callers)
		}
		user := fmt.Sprintf(accountUserFormat, globalshared.ReleaseNamespace(), account)
		// One account for two services would let either pass as the other.
		if _, shared := accounts[user]; shared {
			return nil, fmt.Errorf(string(dataerrors.ErrAuthzServiceCallerTwice), account)
		}
		accounts[user] = service
	}
	return &tokenReviewVerifier{reviews: reviews, accounts: accounts, verdicts: map[[sha256.Size]byte]serviceVerdict{}}, nil
}

func (v *tokenReviewVerifier) ServiceForToken(ctx context.Context, token string) (string, error) {
	key := sha256.Sum256([]byte(token))
	service, cached := v.cachedVerdict(key)
	if !cached {
		review, err := v.reviews.Create(ctx, &authenticationv1.TokenReview{
			Spec: authenticationv1.TokenReviewSpec{Token: token, Audiences: []string{dataconstants.ServiceTokenAudience}},
		}, metav1.CreateOptions{})
		if err != nil {
			return dataconstants.EmptyString, fmt.Errorf(string(dataerrors.ErrAuthzTokenReviewFailed), err)
		}
		service = v.serviceFor(review.Status)
		v.storeVerdict(key, service)
	}

	if service == dataconstants.EmptyString {
		return dataconstants.EmptyString, ErrServiceTokenInvalid
	}
	return service, nil
}

// An API server that ignores audiences answers with none, so a token minted for another audience
// would pass as ours unless the answer names it.
func (v *tokenReviewVerifier) serviceFor(status authenticationv1.TokenReviewStatus) string {
	if !status.Authenticated || !slices.Contains(status.Audiences, dataconstants.ServiceTokenAudience) {
		return dataconstants.EmptyString
	}
	return v.accounts[status.User.Username]
}

func (v *tokenReviewVerifier) cachedVerdict(key [sha256.Size]byte) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	verdict, found := v.verdicts[key]
	if !found || !time.Now().Before(verdict.expires) {
		return dataconstants.EmptyString, false
	}
	return verdict.service, true
}

// Refused tokens are kept too, so a caller repeating one costs the API server a single review; the
// cap keeps a caller that sends a new one each time from growing the map.
func (v *tokenReviewVerifier) storeVerdict(key [sha256.Size]byte, service string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.verdicts) >= serviceVerdictCap {
		clear(v.verdicts)
	}
	v.verdicts[key] = serviceVerdict{service: service, expires: time.Now().Add(serviceVerdictTTL)}
}
