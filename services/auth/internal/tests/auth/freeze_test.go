package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

const (
	freezeRequest   = "0123456789abcdef"
	otherUserID     = "other"
	linkToken       = "link-token"
	otherToken      = "other-token"
	linkWindow      = 11 * time.Minute
	startGeneration = 6
	frozenStamp     = "7"
	freezeRoute     = "bootstrap/freeze"
)

// The exporter pins testUserID, at a generation a few freezes in.
func pinnedFake(t *testing.T) *testutil.FakeExporter {
	t.Helper()
	fake := &testutil.FakeExporter{Bootstrap: telarkconfig.BootstrapStatus{
		UserID: testUserID, PinnedAt: time.Now().UTC().Format(time.RFC3339), Generation: startGeneration,
	}}
	testutil.StubBackend(t, fake)
	return fake
}

func digestOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func recovering(err error) bool {
	return err != nil && err.Error() == string(constants.ErrAccountRecovering)
}

// The freeze is the exporter's: a run's freeze refuses the pinned account's ceremonies and names the generation its
// later calls carry, its link's registration alone passes, and the thaw lets the account in again under the new stamp.
func TestFreezeIsHeldByTheExporter(t *testing.T) {
	fake := pinnedFake(t)
	before, err := authhelper.Stamp(testUserID, constants.EmptyString)
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "stamp before", before, authdata.Stamp{Generation: "6"})

	generation, err := authhelper.Freeze(freezeRequest)
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "generation", generation, int64(startGeneration+1))
	testutil.Equal(t, "request", fake.BootstrapNow().Freeze.RequestID, freezeRequest)
	testutil.Equal(t, "refused while frozen", recovering(authhelper.RefuseFrozen(testUserID, constants.EmptyString)), true)
	testutil.Equal(t, "another account", authhelper.RefuseFrozen(otherUserID, constants.EmptyString), nil)
	if err := authhelper.Refreeze(generation); err != nil {
		t.Fatal(err)
	}

	if err := authhelper.FreezeForLink(generation, linkToken, linkWindow); err != nil {
		t.Fatal(err)
	}
	held, err := authhelper.FrozenForLink(testUserID, linkToken)
	testutil.Equal(t, "held for the link", held && err == nil, true)
	held, _ = authhelper.FrozenForLink(testUserID, otherToken)
	testutil.Equal(t, "held for another link", held, false)
	held, _ = authhelper.FrozenForLink(otherUserID, linkToken)
	testutil.Equal(t, "held for another account", held, false)
	through, err := authhelper.Stamp(testUserID, digestOf(linkToken))
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "the link's stamp", through, authdata.Stamp{Generation: frozenStamp, Link: digestOf(linkToken)})
	testutil.Equal(t, "another link", recovering(authhelper.RefuseFrozen(testUserID, digestOf(otherToken))), true)
	testutil.Equal(t, "no link", recovering(authhelper.RefuseFrozen(testUserID, constants.EmptyString)), true)

	if err := authhelper.Unfreeze(generation); err != nil {
		t.Fatal(err)
	}
	after, err := authhelper.Stamp(testUserID, constants.EmptyString)
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "stamp after the thaw", after, authdata.Stamp{Generation: frozenStamp})
	held, _ = authhelper.FrozenForLink(testUserID, linkToken)
	testutil.Equal(t, "held after the thaw", held, false)
}

// Only the pinned account is fenced: any other, and every account before a pin, gets no stamp.
func TestOnlyThePinnedAccountIsStamped(t *testing.T) {
	pinnedFake(t)
	other, err := authhelper.Stamp(otherUserID, digestOf(linkToken))
	testutil.Equal(t, "another account", other == authdata.Stamp{} && err == nil, true)
	testutil.StubBackend(t, &testutil.FakeExporter{})
	unpinned, err := authhelper.Stamp(testUserID, constants.EmptyString)
	testutil.Equal(t, "before a pin", unpinned == authdata.Stamp{} && err == nil, true)
}

// A freeze that lapsed, or that a later one replaced, is lost to the run that held it: it extends nothing and hands
// no link over, and its thaw leaves the later freeze in force.
func TestALostFreezeIsNotExtended(t *testing.T) {
	lost := func(err error) bool { return err != nil && err.Error() == string(constants.ErrRecoveryFreezeLost) }
	fake := pinnedFake(t)
	first, err := authhelper.Freeze(freezeRequest)
	if err != nil {
		t.Fatal(err)
	}
	fake.LapseFreeze()
	testutil.Equal(t, "extend a lapsed freeze", lost(authhelper.Refreeze(first)), true)
	testutil.Equal(t, "hand over a lapsed freeze", lost(authhelper.FreezeForLink(first, linkToken, linkWindow)), true)

	second, err := authhelper.Freeze(freezeRequest)
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "a new generation", second, first+1)
	testutil.Equal(t, "extend the replaced freeze", lost(authhelper.Refreeze(first)), true)
	if err := authhelper.Unfreeze(first); err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "the later freeze", fake.BootstrapNow().Frozen(time.Now()), true)
}

// An exporter that can't answer freezes nothing and admits no ceremony.
func TestFreezeFailsClosedWithoutTheExporter(t *testing.T) {
	testutil.StubBackend(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	steps := map[string]func() error{
		"freeze": func() error {
			_, err := authhelper.Freeze(freezeRequest)
			return err
		},
		"extend":       func() error { return authhelper.Refreeze(startGeneration) },
		"hand to link": func() error { return authhelper.FreezeForLink(startGeneration, linkToken, linkWindow) },
		"thaw":         func() error { return authhelper.Unfreeze(startGeneration) },
		"held for link": func() error {
			_, err := authhelper.FrozenForLink(testUserID, linkToken)
			return err
		},
	}
	for name, step := range steps {
		if step() == nil {
			t.Errorf("%s went through, want it refused", name)
		}
	}
	_, err := authhelper.Stamp(testUserID, constants.EmptyString)
	testutil.Equal(t, "a ceremony", err, shared.ErrBackendUnavailable)
}
