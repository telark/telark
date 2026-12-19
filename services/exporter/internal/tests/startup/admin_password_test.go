package startup

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	globalshared "github.com/telark/telark/internal/api/shared"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/startup"
	"golang.org/x/crypto/bcrypt"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	adminPassword = "correct-horse-battery"
	newPassword   = "a-new-admin-password"
	filler        = "a"
	noClientEnv   = "KUBERNETES_SERVICE_HOST"
	sweepFailed   = "failed to delete the sessions of accounts other than admin"
)

func adminHash(t *testing.T) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(hash)
}

func withPublishedPassword(t *testing.T, client *dynamicfake.FakeDynamicClient) {
	t.Helper()
	setSecretData(t, client, initialName, map[string]any{constants.InitialAdminPasswordKey: "c3RhbGU="})
}

// Off-cluster with no injected client, the in-cluster config is the only source and fails.
func dropClient(t *testing.T) {
	t.Helper()
	t.Setenv(noClientEnv, constants.EmptyString)
	k8sclient.SetDynamicClient(nil)
}

func TestVerifyAdminPassword(t *testing.T) {
	installAdminWorld(t, adminHash(t), nil)
	if err := startup.VerifyAdminPassword(adminPassword); err != nil {
		t.Fatalf("right password: %v", err)
	}
	if err := startup.VerifyAdminPassword(adminPassword + "x"); !errors.Is(err, startup.ErrAdminPasswordWrong) {
		t.Fatalf("wrong password: %v", err)
	}
	for _, hash := range []string{constants.EmptyString, plantedHash} {
		installAdminWorld(t, hash, nil)
		if err := startup.VerifyAdminPassword(constants.EmptyString); !errors.Is(err, startup.ErrAdminPasswordWrong) {
			t.Fatalf("hash %q matched: %v", hash, err)
		}
	}
}

func TestVerifyAdminPasswordFailsClosed(t *testing.T) {
	client := installAdminWorld(t, adminHash(t), nil)
	failOn(client, verbGet, constants.SecretResource, errBoom)
	err := startup.VerifyAdminPassword(adminPassword)
	if err == nil || err.Error() != "failed to read "+credentialName+", the admin credential Secret: boom" {
		t.Fatalf("unreadable credential: %v", err)
	}

	installAdminWorld(t, adminHash(t), nil)
	dropClient(t)
	if err := startup.VerifyAdminPassword(adminPassword); err == nil || !strings.Contains(err.Error(), "failed to read "+credentialName) {
		t.Fatalf("no client: %v", err)
	}

	installAdminWorld(t, adminHash(t), nil)
	t.Setenv(constants.EnvAdminCredentialSecretName, constants.EmptyString)
	if err := startup.VerifyAdminPassword(adminPassword); err == nil || !strings.Contains(err.Error(), constants.EnvAdminCredentialSecretName) {
		t.Fatalf("no names: %v", err)
	}
}

// The new hash replaces the old, the initial password is gone, and so is every admin session.
func TestChangeAdminPassword(t *testing.T) {
	client := installAdminWorld(t, adminHash(t), map[string]string{"s-admin": constants.AdminUserName, "s-other": otherUser})
	withPublishedPassword(t, client)
	if err := startup.ChangeAdminPassword(adminPassword, newPassword); err != nil {
		t.Fatal(err)
	}
	if startup.VerifyAdminPassword(newPassword) != nil || startup.VerifyAdminPassword(adminPassword) == nil {
		t.Fatal("only the new password must verify")
	}
	if password, ok := secretValue(t, client, initialName, constants.InitialAdminPasswordKey); !ok || password != constants.EmptyString {
		t.Fatalf("initial-admin Secret kept = %t, password = %q; want it kept and emptied", ok, password)
	}
	if exists(t, client, sessionMD, "s-admin") || !exists(t, client, sessionMD, "s-other") {
		t.Fatal("admin sessions must go, other sessions stay")
	}
	assertNoSecretAction(t, client, verbDelete)
	if err := client.Tracker().Delete(secretsGVR, globalshared.ReleaseNamespace(), initialName); err != nil {
		t.Fatal(err)
	}
	if err := startup.ChangeAdminPassword(newPassword, adminPassword); err != nil {
		t.Fatalf("a missing initial-admin Secret is not a failure: %v", err)
	}
}

func TestChangeAdminPasswordRefuses(t *testing.T) {
	installAdminWorld(t, adminHash(t), nil)
	for _, next := range []string{strings.Repeat(filler, minPassword-1), strings.Repeat(filler, constants.AdminPasswordMaxBytes+1)} {
		if err := startup.ChangeAdminPassword(adminPassword, next); !errors.Is(err, startup.ErrAdminPasswordLength) {
			t.Fatalf("%d bytes: %v", len(next), err)
		}
	}
	for _, next := range []string{strings.Repeat(filler, minPassword), strings.Repeat(filler, constants.AdminPasswordMaxBytes)} {
		installAdminWorld(t, adminHash(t), nil)
		if err := startup.ChangeAdminPassword(adminPassword, next); err != nil {
			t.Fatalf("%d bytes: %v", len(next), err)
		}
	}
	installAdminWorld(t, adminHash(t), nil)
	if err := startup.ChangeAdminPassword(newPassword, newPassword); !errors.Is(err, startup.ErrAdminPasswordWrong) {
		t.Fatalf("wrong current: %v", err)
	}
}

func TestChangeAdminPasswordFailsClosed(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*dynamicfake.FakeDynamicClient)
	}{
		{"hash write fails", func(c *dynamicfake.FakeDynamicClient) { failOn(c, verbUpdate, constants.SecretResource, errBoom) }},
		{"initial Secret clear fails", func(c *dynamicfake.FakeDynamicClient) { failOnInitial(c, verbUpdate, errBoom) }},
		{"initial Secret unreadable", func(c *dynamicfake.FakeDynamicClient) { failOnInitial(c, verbGet, errBoom) }},
		{"session purge fails", func(c *dynamicfake.FakeDynamicClient) { failOn(c, verbDelete, sessionMD.Plural, errBoom) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := installAdminWorld(t, adminHash(t), map[string]string{"s-admin": constants.AdminUserName})
			withPublishedPassword(t, client)
			tc.setup(client)
			err := startup.ChangeAdminPassword(adminPassword, newPassword)
			if err == nil || !strings.HasPrefix(err.Error(), "failed to change the admin password: ") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// The new hash is written, so the old password's sessions end even when the published password can't be cleared.
func TestChangeAdminPasswordPurgesSessionsWhenClearFails(t *testing.T) {
	client := installAdminWorld(t, adminHash(t), map[string]string{"s-admin": constants.AdminUserName})
	withPublishedPassword(t, client)
	failOnInitial(client, verbUpdate, errBoom)
	if err := startup.ChangeAdminPassword(adminPassword, newPassword); err == nil || !strings.Contains(err.Error(), errBoom.Error()) {
		t.Fatalf("err = %v", err)
	}
	if exists(t, client, sessionMD, "s-admin") {
		t.Fatal("admin session kept after the hash changed")
	}
}

// The start-up failures no other test reaches: no client, a credential whose data is no map, and an unlistable session kind.
func TestPrepareSingleAdminFailsClosedOnShape(t *testing.T) {
	installAdminWorld(t, constants.EmptyString, nil)
	dropClient(t)
	if err := startup.PrepareSingleAdmin(); err == nil || !strings.Contains(err.Error(), "kubernetes client unavailable") {
		t.Fatalf("no client: %v", err)
	}

	client := installAdminWorld(t, constants.EmptyString, nil)
	setSecretData(t, client, credentialName, plantedHash)
	if err := startup.PrepareSingleAdmin(); err == nil || !strings.Contains(err.Error(), writeFailed+credentialName) {
		t.Fatalf("data not a map: %v", err)
	}

	client = installAdminWorld(t, adminHash(t), nil)
	failOn(client, verbList, sessionMD.Plural, errBoom)
	if err := startup.PrepareSingleAdmin(); err == nil || !strings.Contains(err.Error(), sweepFailed) {
		t.Fatalf("sessions unlistable: %v", err)
	}
}

// A lost race whose re-read fails, and a stored session that doesn't decode, both stop the start.
func TestPrepareSingleAdminFailsClosedOnReRead(t *testing.T) {
	client := installAdminWorld(t, constants.EmptyString, nil)
	failOn(client, verbUpdate, constants.SecretResource, k8serrors.NewConflict(secretsGVR.GroupResource(), credentialName, errBoom))
	reads := constants.DefaultInitValue
	client.PrependReactor(verbGet, constants.SecretResource, func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		return reads > 1, nil, errBoom
	})
	if err := startup.PrepareSingleAdmin(); err == nil || !strings.Contains(err.Error(), "failed to read "+credentialName) {
		t.Fatalf("re-read: %v", err)
	}

	client = installAdminWorld(t, adminHash(t), nil)
	mustCreate(t, client, gvrOf(sessionMD), sessionMD.Namespace, crd(sessionMD, "s-bad", map[string]any{"userId": int64(1)}))
	if err := startup.PrepareSingleAdmin(); err == nil || !strings.Contains(err.Error(), sweepFailed) {
		t.Fatalf("undecodable session: %v", err)
	}
}
