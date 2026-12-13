package kubelet_test

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/kcore/kubelet"
	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"
)

const (
	releaseNS     = "telark"
	readerAccount = "telark-kubelet-reader-sa"
	tokenPrefix   = "reader-token-"
	tokenSeconds  = 600
	two           = 2
	three         = 3
)

// minter answers the TokenRequests of the reader's account; each token lives the next of lives, ten minutes past them.
type minter struct {
	kube     *fake.Clientset
	minted   []string
	seconds  []int64
	lives    []time.Duration
	refusing error
}

func newMinter(lives ...time.Duration) *minter {
	m := &minter{kube: fake.NewClientset(), lives: lives}
	m.kube.PrependReactor("create", "serviceaccounts", func(action k8stesting.Action) (bool, runtime.Object, error) {
		create, ok := action.(k8stesting.CreateActionImpl)
		if !ok || action.GetSubresource() != "token" {
			return false, nil, nil
		}
		if m.refusing != nil {
			return true, nil, m.refusing
		}
		request, ok := create.GetObject().(*authenticationv1.TokenRequest)
		if !ok {
			return false, nil, nil
		}
		life := tokenSeconds * time.Second
		if len(m.minted) < len(m.lives) {
			life = m.lives[len(m.minted)]
		}
		m.minted = append(m.minted, action.GetNamespace()+"/"+create.Name)
		m.seconds = append(m.seconds, *request.Spec.ExpirationSeconds)
		request.Status = authenticationv1.TokenRequestStatus{
			Token: tokenPrefix + strconv.Itoa(len(m.minted)), ExpirationTimestamp: metav1.NewTime(time.Now().Add(life)),
		}
		return true, request, nil
	})
	return m
}

func (m *minter) tokens() *kubelet.Tokens {
	return kubelet.NewTokens(m.kube, releaseNS, readerAccount)
}

func TestOnlyTheReaderTokenReachesTheKubelet(t *testing.T) {
	e := newEnv(t, serve(summaryBody))
	m := newMinter()
	cfg := &rest.Config{BearerToken: ownToken, BearerTokenFile: "/var/run/secrets/kubernetes.io/serviceaccount/token",
		TLSClientConfig: rest.TLSClientConfig{CAData: e.ca}}
	client, err := kubelet.NewClient(cfg, m.tokens(), e.port, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := readStorage(t.Context(), client, loopback); err != nil {
		t.Fatal(err)
	}
	if err := readCounters(t.Context(), client, loopback); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.auth, []string{bearer, bearer}) {
		t.Errorf("authorization = %q, want the reader's token on both reads", e.auth)
	}
	if !slices.Equal(m.minted, []string{releaseNS + "/" + readerAccount}) || !slices.Equal(m.seconds, []int64{tokenSeconds}) {
		t.Errorf("minted %q for %v seconds, want one ten-minute token of the reader", m.minted, m.seconds)
	}
}

func TestAnExpiringTokenIsRenewed(t *testing.T) {
	e := newEnv(t, serve(summaryBody))
	m := newMinter(none, tokenSeconds*time.Second)
	client, err := kubelet.NewClient(&rest.Config{TLSClientConfig: rest.TLSClientConfig{CAData: e.ca}}, m.tokens(), e.port, false)
	if err != nil {
		t.Fatal(err)
	}
	for range three {
		if err := readStorage(t.Context(), client, loopback); err != nil {
			t.Fatal(err)
		}
	}
	second := "Bearer " + tokenPrefix + strconv.Itoa(two)
	if !slices.Equal(e.auth, []string{bearer, second, second}) || len(m.minted) != two {
		t.Errorf("authorization = %q after %d mints, want the expired first token replaced once, then reused", e.auth, len(m.minted))
	}
}

func TestNoTokenNoRead(t *testing.T) {
	e := newEnv(t, serve(summaryBody))
	m := newMinter()
	m.refusing = errors.New("forbidden")
	client, err := kubelet.NewClient(&rest.Config{TLSClientConfig: rest.TLSClientConfig{CAData: e.ca}}, m.tokens(), e.port, false)
	if err != nil {
		t.Fatal(err)
	}
	err = readStorage(t.Context(), client, loopback)
	if want := "kubelet token of telark/telark-kubelet-reader-sa: forbidden"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want %q", err, want)
	}
	if len(e.auth) != none {
		t.Errorf("a read reached the kubelet without a token: %q", e.auth)
	}
}
