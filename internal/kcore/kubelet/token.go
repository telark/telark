package kubelet

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/telark/telark/internal/kcore/constants"
	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// NewTokens mints the tokens the reads send: short-lived ones of account, a ServiceAccount in namespace that may only
// get the kubelet's read subresources, so the caller's own token, and its rights, never reach a node.
func NewTokens(kube kubernetes.Interface, namespace, account string) *Tokens {
	return &Tokens{kube: kube, namespace: namespace, account: account}
}

func (t *Tokens) token(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if now.Before(t.renewAt) {
		return t.held, nil
	}
	seconds := int64(constants.KubeletTokenSeconds)
	request := &authenticationv1.TokenRequest{Spec: authenticationv1.TokenRequestSpec{ExpirationSeconds: &seconds}}
	issued, err := t.kube.CoreV1().ServiceAccounts(t.namespace).CreateToken(ctx, t.account, request, metav1.CreateOptions{})
	if err != nil {
		return constants.EmptyString, fmt.Errorf(string(constants.ErrKubeletToken), t.namespace, t.account, err)
	}
	life := issued.Status.ExpirationTimestamp.Sub(now)
	t.held, t.renewAt = issued.Status.Token, now.Add(life-life/constants.KubeletTokenRenewShare)
	return t.held, nil
}

// RoundTrip sends nothing when no token could be minted.
func (b *bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	token, err := b.tokens.token(req.Context())
	if err != nil {
		return nil, err
	}
	req = req.Clone(req.Context())
	req.Header.Set(constants.KubeletAuthorization, constants.KubeletBearer+token)
	return b.base.RoundTrip(req)
}
