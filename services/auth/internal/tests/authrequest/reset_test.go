package authrequest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	authdata "github.com/telark/telark/internal/data/auth"
	requestdata "github.com/telark/telark/internal/data/resources/authrequest"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

const (
	resetPath = "bootstrap/reset"
	resetCall = resetPath + ` {"authRequest":"` + firstRequest + `"}`
)

// As telark auth reset creates it: the admission policy admitted its spec.reset.
func (b *bench) resetRequest() requestdata.AuthRequest {
	request := b.request(firstRequest, adminMailbox)
	request.Reset = true
	return request
}

// The pinned account signs with a passkey from long before the reset.
func resettableExporter() *testutil.FakeExporter {
	fake := pinnedExporter()
	fake.Credentials = map[string][]authdata.Passkey{pinnedUser: oldPasskey()}
	return fake
}

// A reset opens no request and waits for nothing: the account's earlier links and open ceremonies go before the
// exporter is asked, which answers for the wipe, and the run then seals a link and completes at its passkey.
func TestResetsThePinnedAccountAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := resettableExporter()
		b := newBench(t, adminMailbox, fake)
		links := openWaysIn(t)
		droppedFirst := false
		fake.OnRequest = func(string) { droppedFirst = enrollTokenOwners() == constants.EmptyString && !ceremoniesOpen() }

		b.begin(t, b.resetRequest())
		_, token := b.openLink(t, b.await(t, firstRequest, requestdata.PhaseLinkReady))

		testutil.Equal(t, callsLabel, strings.Join(fake.RequestCalls(), listSep), resetCall)
		testutil.Equal(t, "links and ceremonies dropped before the reset", droppedFirst, true)
		for _, link := range links {
			if _, _, err := authhelper.ResolveEnrollToken(link); err == nil {
				t.Fatal("a link from before the reset still opens a registration")
			}
		}
		testutil.Equal(t, tokensLabel, enrollTokenOwners(), pinnedUser)

		register(t, pinnedUser, token)
		last := b.end(t, firstRequest)
		b.expect(t, firstRequest, ending{
			[]string{requestdata.PhaseLinkReady, requestdata.PhaseCompleted}, fmt.Sprintf(constants.AuthRequestEnrolled, adminMailbox),
		})
		testutil.Equal(t, requestLabel, last.RequestID, constants.EmptyString)
		testutil.Equal(t, lockLabel, redisServer.Exists(constants.RedisKeyAuthRequestRun), false)
	})
}

// The reset left the account no passkey, so an unused link's end names the command that gives another without the wait.
func TestResetLinkExpiresUnused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, adminMailbox, resettableExporter())
		b.begin(t, b.resetRequest())
		b.end(t, firstRequest)
		b.expect(t, firstRequest, ending{
			[]string{requestdata.PhaseLinkReady, requestdata.PhaseExpired}, fmt.Sprintf(constants.AuthRequestResetUnused, adminMailbox),
		})
	})
}

// A reset the exporter refuses, or whose links can't be dropped first, fails with no link: auth's word resets nothing.
func TestResetStopsWithoutALink(t *testing.T) {
	failed := []string{requestdata.PhaseFailed}
	cases := []struct {
		name    string
		backend func(fake *testutil.FakeExporter) http.Handler
		want    ending
	}{
		{"the exporter refuses", func(fake *testutil.FakeExporter) http.Handler {
			return refuse(fake, http.MethodPost, resetPath, http.StatusConflict)
		}, ending{failed, fmt.Sprintf(string(constants.ErrAuthRequestResetFailed), adminMailbox, http.StatusConflict, refusal)}},
		// A key of the wrong type makes Redis refuse the drop.
		{"the links can't be dropped", func(fake *testutil.FakeExporter) http.Handler {
			redisServer.HSet(constants.RedisKeyPrefixInviteOf+pinnedUser, linkCredential, linkCredential)
			return fake
		}, ending{failed, fmt.Sprintf(string(constants.ErrAuthRequestRunFailed), anyText)}},
		// Before the pin nothing protects the account yet, and a reset object never runs as an enrollment.
		{"no account is pinned", func(fake *testutil.FakeExporter) http.Handler {
			fake.Bootstrap = telarkconfig.BootstrapStatus{}
			return fake
		}, ending{[]string{requestdata.PhaseDenied}, constants.AuthRequestResetNoPin}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fake := resettableExporter()
				b := newBench(t, adminMailbox, fake)
				b.backend = c.backend(fake)
				b.begin(t, b.resetRequest())
				last := b.end(t, firstRequest)
				b.expect(t, firstRequest, c.want)
				testutil.Equal(t, "sealed link", last.SealedLink, constants.EmptyString)
				testutil.Equal(t, callsLabel, len(fake.RequestCalls()), constants.DefaultInitValue)
				testutil.Equal(t, tokensLabel, enrollTokenOwners(), constants.EmptyString)
			})
		})
	}
}
