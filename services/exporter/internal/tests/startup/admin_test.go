package startup

import (
	"encoding/base64"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	apiconstants "github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	globalshared "github.com/telark/telark/internal/api/shared"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/startup"
	"golang.org/x/crypto/bcrypt"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	credentialName = "telark-admin-credential"
	initialName    = "telark-initial-admin-secret"
	secretKind     = "Secret"
	plantedHash    = "planted"
	minPassword    = 12
	otherUser      = "u-other"
	verbGet        = "get"
	verbCreate     = "create"
	verbUpdate     = "update"
	verbDelete     = "delete"
	writeFailed    = "failed to write "
	otherRole      = "r-other"
	otherGroup     = "ug-other"
	phaseActive    = "active"
)

var (
	secretsGVR = schema.GroupVersionResource{Version: constants.SecretVersion, Resource: constants.SecretResource}
	sessionMD  = v1alpha1.SessionMetadata
	userMD     = v1alpha1.UserMetadata
	errBoom    = errors.New("boom")
)

func gvrOf(md v1alpha1.Metadata) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: md.BaseGroup, Version: md.Version, Resource: md.Plural}
}

func installAdminWorld(t *testing.T, hash string, sessions map[string]string) *dynamicfake.FakeDynamicClient {
	t.Helper()
	t.Setenv(constants.EnvAdminCredentialSecretName, credentialName)
	t.Setenv(constants.EnvInitialAdminSecretName, initialName)
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		secretsGVR:       secretKind + listSuffix,
		gvrOf(sessionMD): sessionMD.Kind + listSuffix,
		gvrOf(userMD):    userMD.Kind + listSuffix,
	})
	mustCreate(t, client, secretsGVR, globalshared.ReleaseNamespace(), secret(credentialName, hash))
	// The chart renders the initial-admin Secret empty; the exporter only ever updates it.
	mustCreate(t, client, secretsGVR, globalshared.ReleaseNamespace(), secret(initialName, constants.EmptyString))
	for name, userID := range sessions {
		mustCreate(t, client, gvrOf(sessionMD), sessionMD.Namespace, crd(sessionMD, name, map[string]any{"userId": userID}))
	}
	k8sclient.SetDynamicClient(client)
	t.Cleanup(func() { k8sclient.SetDynamicClient(nil) })
	return client
}

func secret(name, hash string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{}}
	obj.SetAPIVersion(constants.SecretVersion)
	obj.SetKind(secretKind)
	obj.SetName(name)
	obj.SetNamespace(globalshared.ReleaseNamespace())
	if hash != constants.EmptyString {
		obj.Object[constants.SecretDataField] = map[string]any{constants.AdminPasswordHashKey: hash}
	}
	return obj
}

func setSecretData(t *testing.T, client *dynamicfake.FakeDynamicClient, name string, data any) {
	t.Helper()
	secrets := client.Resource(secretsGVR).Namespace(globalshared.ReleaseNamespace())
	obj, err := secrets.Get(t.Context(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	obj.Object[constants.SecretDataField] = data
	if _, err := secrets.Update(t.Context(), obj, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
}

func crd(md v1alpha1.Metadata, name string, spec map[string]any) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{constants.SpecField: spec}}
	obj.SetAPIVersion(md.BaseGroup + "/" + md.Version)
	obj.SetKind(md.Kind)
	obj.SetName(name)
	obj.SetNamespace(md.Namespace)
	return obj
}

func mustCreate(t *testing.T, client *dynamicfake.FakeDynamicClient, gvr schema.GroupVersionResource, ns string, obj *unstructured.Unstructured) {
	t.Helper()
	if _, err := client.Resource(gvr).Namespace(ns).Create(t.Context(), obj, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
}

func secretValue(t *testing.T, client *dynamicfake.FakeDynamicClient, name, key string) (string, bool) {
	t.Helper()
	obj, err := client.Resource(secretsGVR).Namespace(globalshared.ReleaseNamespace()).Get(t.Context(), name, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return constants.EmptyString, false
	}
	if err != nil {
		t.Fatal(err)
	}
	value, _, _ := unstructured.NestedString(obj.Object, constants.SecretDataField, key)
	return value, true
}

func exists(t *testing.T, client *dynamicfake.FakeDynamicClient, md v1alpha1.Metadata, name string) bool {
	t.Helper()
	_, err := client.Resource(gvrOf(md)).Namespace(md.Namespace).Get(t.Context(), name, metav1.GetOptions{})
	return err == nil
}

// The users CRD requires a non-empty fullname and an email.
func assertAdminSpecValid(t *testing.T, client *dynamicfake.FakeDynamicClient) {
	t.Helper()
	obj, err := client.Resource(gvrOf(userMD)).Namespace(userMD.Namespace).Get(t.Context(), constants.AdminUserName, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fullname, _, _ := unstructured.NestedString(obj.Object, constants.SpecField, "fullname")
	email, _, _ := unstructured.NestedString(obj.Object, constants.SpecField, "email")
	if fullname != constants.AdminFullName || email != constants.AdminEmail {
		t.Fatalf("admin spec fullname=%q email=%q, want %q and %q", fullname, email, constants.AdminFullName, constants.AdminEmail)
	}
}

func failOn(client *dynamicfake.FakeDynamicClient, verb, resource string, err error) {
	client.PrependReactor(verb, resource, func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, err
	})
}

func decode(t *testing.T, encoded string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The published password matches the stored hash, the chart's initial Secret is updated, never created,
// admin is seeded, and only admin's sessions survive.
func TestPrepareSingleAdminGeneratesOnce(t *testing.T) {
	client := installAdminWorld(t, constants.EmptyString, map[string]string{"s-admin": constants.AdminUserName, "s-other": otherUser})
	client.ClearActions()
	if err := startup.PrepareSingleAdmin(); err != nil {
		t.Fatal(err)
	}
	hash, _ := secretValue(t, client, credentialName, constants.AdminPasswordHashKey)
	password, _ := secretValue(t, client, initialName, constants.InitialAdminPasswordKey)
	plain := decode(t, password)
	if len(plain) < minPassword {
		t.Fatalf("password too short: %d bytes", len(plain))
	}
	if err := bcrypt.CompareHashAndPassword(decode(t, hash), plain); err != nil {
		t.Fatalf("hash does not match the published password: %v", err)
	}
	assertNoSecretAction(t, client, verbCreate)
	if !exists(t, client, userMD, constants.AdminUserName) || !exists(t, client, sessionMD, "s-admin") || exists(t, client, sessionMD, "s-other") {
		t.Fatal("admin must be seeded, its session kept and the other one deleted")
	}
	assertAdminSpecValid(t, client)

	// A second start keeps the hash and publishes nothing new.
	if err := startup.PrepareSingleAdmin(); err != nil {
		t.Fatal(err)
	}
	if again, _ := secretValue(t, client, credentialName, constants.AdminPasswordHashKey); again != hash {
		t.Fatal("existing hash was regenerated")
	}
}

// The exporter's Role grants no create or delete on Secrets: it only updates those the chart rendered.
func assertNoSecretAction(t *testing.T, client *dynamicfake.FakeDynamicClient, verb string) {
	t.Helper()
	for _, action := range client.Actions() {
		if action.GetVerb() == verb && action.GetResource().Resource == constants.SecretResource {
			t.Fatalf("a Secret got a %s: %+v", verb, action)
		}
	}
}

// Fails one verb on the initial-admin Secret alone, so the credential's reads and writes go through.
func failOnInitial(client *dynamicfake.FakeDynamicClient, verb string, err error) {
	client.PrependReactor(verb, constants.SecretResource, func(action k8stesting.Action) (bool, runtime.Object, error) {
		switch a := action.(type) {
		case k8stesting.GetAction:
			return a.GetName() == initialName, nil, err
		case k8stesting.UpdateAction:
			obj, ok := a.GetObject().(*unstructured.Unstructured)
			return ok && obj.GetName() == initialName, nil, err
		}
		return false, nil, nil
	})
}

func TestPrepareSingleAdminKeepsExistingHash(t *testing.T) {
	client := installAdminWorld(t, plantedHash, nil)
	if err := startup.PrepareSingleAdmin(); err != nil {
		t.Fatal(err)
	}
	if hash, _ := secretValue(t, client, credentialName, constants.AdminPasswordHashKey); hash != plantedHash {
		t.Fatalf("hash = %q", hash)
	}
	if password, _ := secretValue(t, client, initialName, constants.InitialAdminPasswordKey); password != constants.EmptyString {
		t.Fatal("initial admin Secret written although a hash exists")
	}
}

// The initial Secret left from an earlier generation is replaced, not a failure.
func TestPrepareSingleAdminReplacesStaleInitialSecret(t *testing.T) {
	client := installAdminWorld(t, constants.EmptyString, nil)
	withPublishedPassword(t, client)
	if err := startup.PrepareSingleAdmin(); err != nil {
		t.Fatal(err)
	}
	hash, _ := secretValue(t, client, credentialName, constants.AdminPasswordHashKey)
	password, _ := secretValue(t, client, initialName, constants.InitialAdminPasswordKey)
	if err := bcrypt.CompareHashAndPassword(decode(t, hash), decode(t, password)); err != nil {
		t.Fatalf("stale initial Secret kept: %v", err)
	}
}

// Another replica set the hash first: this one returns without publishing.
func TestPrepareSingleAdminLosesRace(t *testing.T) {
	client := installAdminWorld(t, constants.EmptyString, nil)
	client.PrependReactor(verbUpdate, constants.SecretResource, func(k8stesting.Action) (bool, runtime.Object, error) {
		if err := client.Tracker().Update(secretsGVR, secret(credentialName, plantedHash), globalshared.ReleaseNamespace()); err != nil {
			t.Fatal(err)
		}
		return true, nil, k8serrors.NewConflict(secretsGVR.GroupResource(), credentialName, errBoom)
	})
	if err := startup.PrepareSingleAdmin(); err != nil {
		t.Fatal(err)
	}
	if password, _ := secretValue(t, client, initialName, constants.InitialAdminPasswordKey); password != constants.EmptyString {
		t.Fatal("the losing replica published a password")
	}
}

func TestPrepareSingleAdminFailsClosed(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*dynamicfake.FakeDynamicClient)
		want  string
	}{
		{"credential unreadable", func(c *dynamicfake.FakeDynamicClient) { failOn(c, verbGet, constants.SecretResource, errBoom) },
			"failed to read " + credentialName},
		{"credential write fails", func(c *dynamicfake.FakeDynamicClient) { failOn(c, verbUpdate, constants.SecretResource, errBoom) },
			writeFailed + credentialName},
		{"race lost without a hash", func(c *dynamicfake.FakeDynamicClient) {
			failOn(c, verbUpdate, constants.SecretResource, k8serrors.NewConflict(secretsGVR.GroupResource(), credentialName, errBoom))
		}, "changed during generation and holds no hash"},
		{"initial Secret unwritable", func(c *dynamicfake.FakeDynamicClient) { failOnInitial(c, verbUpdate, errBoom) },
			writeFailed + initialName},
		{"initial Secret missing", func(c *dynamicfake.FakeDynamicClient) {
			_ = c.Tracker().Delete(secretsGVR, globalshared.ReleaseNamespace(), initialName)
		}, writeFailed + initialName},
		{"session sweep fails", func(c *dynamicfake.FakeDynamicClient) { failOn(c, verbDelete, sessionMD.Plural, errBoom) },
			sweepFailed},
		{"admin seed fails", func(c *dynamicfake.FakeDynamicClient) { failOn(c, verbCreate, userMD.Plural, errBoom) },
			"failed to seed the admin user"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := installAdminWorld(t, constants.EmptyString, map[string]string{"s-other": otherUser})
			tc.setup(client)
			err := startup.PrepareSingleAdmin()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// A failed publish clears the hash again, so the next start retries.
func TestPrepareSingleAdminClearsHashWhenPublishFails(t *testing.T) {
	client := installAdminWorld(t, constants.EmptyString, nil)
	failOnInitial(client, verbUpdate, errBoom)
	if err := startup.PrepareSingleAdmin(); err == nil {
		t.Fatal("want an error")
	}
	if hash, _ := secretValue(t, client, credentialName, constants.AdminPasswordHashKey); hash != constants.EmptyString {
		t.Fatal("hash left without a published password")
	}
}

func TestPrepareSingleAdminNeedsSecretNames(t *testing.T) {
	installAdminWorld(t, constants.EmptyString, nil)
	t.Setenv(constants.EnvInitialAdminSecretName, constants.EmptyString)
	err := startup.PrepareSingleAdmin()
	if err == nil || !strings.Contains(err.Error(), constants.EnvInitialAdminSecretName) {
		t.Fatalf("err = %v", err)
	}
}

func TestRemoveSingleAdmin(t *testing.T) {
	client := installAdminWorld(t, constants.EmptyString, map[string]string{"s-admin": constants.AdminUserName, "s-other": otherUser})
	mustCreate(t, client, gvrOf(userMD), userMD.Namespace, crd(userMD, constants.AdminUserName, map[string]any{}))
	if err := startup.RemoveSingleAdmin(); err != nil {
		t.Fatal(err)
	}
	if exists(t, client, userMD, constants.AdminUserName) || exists(t, client, sessionMD, "s-admin") || !exists(t, client, sessionMD, "s-other") {
		t.Fatal("admin and its sessions must go, other sessions stay")
	}
	if err := startup.RemoveSingleAdmin(); err != nil {
		t.Fatalf("a missing admin is not a failure: %v", err)
	}

	for _, resource := range []string{sessionMD.Plural, userMD.Plural} {
		client := installAdminWorld(t, constants.EmptyString, map[string]string{"s-admin": constants.AdminUserName})
		mustCreate(t, client, gvrOf(userMD), userMD.Namespace, crd(userMD, constants.AdminUserName, map[string]any{}))
		failOn(client, verbDelete, resource, errBoom)
		if err := startup.RemoveSingleAdmin(); err == nil || !strings.Contains(err.Error(), "removing the admin user and its sessions failed") {
			t.Fatalf("%s: err = %v", resource, err)
		}
	}
}

// A conflicting create keeps the stored admin only when it is active, holds the admin role alone, and has
// no group, linked login or bootstrap mark; a stored admin without a phase gets the seed's.
func TestPrepareSingleAdminVerifiesStoredAdmin(t *testing.T) {
	notPlain := "the stored admin user must be active and hold only the " + apiconstants.RoleIDAdmin +
		" role, with no group, linked identity or bootstrap mark, so delete that User to reseed it"
	identity := []any{map[string]any{"provider": "google", "issuer": "https://accounts.google.com", "subject": "111"}}
	plain := func(extra map[string]any) map[string]any {
		spec := map[string]any{
			constants.FieldRoleRefs: []any{apiconstants.RoleIDAdmin},
			constants.FieldStatus:   map[string]any{constants.FieldPhase: phaseActive},
		}
		maps.Copy(spec, extra)
		return spec
	}
	tests := []struct {
		name    string
		spec    map[string]any
		failGet bool
		want    string
	}{
		{"plain admin", plain(nil), false, constants.EmptyString},
		{"extra role", plain(map[string]any{constants.FieldRoleRefs: []any{apiconstants.RoleIDAdmin, otherRole}}), false, notPlain},
		{"other role", plain(map[string]any{constants.FieldRoleRefs: []any{otherRole}}), false, notPlain},
		{"no role", map[string]any{constants.FieldStatus: map[string]any{constants.FieldPhase: phaseActive}}, false, notPlain},
		{"linked identity", plain(map[string]any{constants.FieldIdentities: identity}), false, notPlain},
		{"bootstrap mark", plain(map[string]any{constants.FieldBootstrap: true}), false, notPlain},
		{"in a group", plain(map[string]any{constants.FieldGroupRefs: []any{otherGroup}}), false, notPlain},
		{"suspended", plain(map[string]any{constants.FieldStatus: map[string]any{constants.FieldPhase: "suspended"}}), false, notPlain},
		{"inactive", plain(map[string]any{constants.FieldStatus: map[string]any{constants.FieldPhase: "inactive"}}), false, notPlain},
		{"no spec", nil, false, notPlain},
		{"mistyped spec", map[string]any{constants.FieldRoleRefs: true}, false, "cannot unmarshal"},
		{"unreadable", plain(nil), true, errBoom.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := installAdminWorld(t, plantedHash, nil)
			stored := crd(userMD, constants.AdminUserName, tt.spec)
			if tt.spec == nil {
				delete(stored.Object, constants.SpecField)
			}
			mustCreate(t, client, gvrOf(userMD), userMD.Namespace, stored)
			if tt.failGet {
				failOn(client, verbGet, userMD.Plural, errBoom)
			}
			err := startup.PrepareSingleAdmin()
			if tt.want == constants.EmptyString {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "failed to seed the admin user: ") || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want the seed failure naming %q", err, tt.want)
			}
		})
	}
}

// A stored admin without a status gets the active phase the seed writes, and nothing else changes.
func TestPrepareSingleAdminActivatesStoredAdminWithoutPhase(t *testing.T) {
	client := installAdminWorld(t, plantedHash, nil)
	mustCreate(t, client, gvrOf(userMD), userMD.Namespace,
		crd(userMD, constants.AdminUserName, map[string]any{constants.FieldRoleRefs: []any{apiconstants.RoleIDAdmin}}))
	if err := startup.PrepareSingleAdmin(); err != nil {
		t.Fatal(err)
	}
	obj, err := client.Resource(gvrOf(userMD)).Namespace(userMD.Namespace).Get(t.Context(), constants.AdminUserName, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	phase, _, _ := unstructured.NestedString(obj.Object, constants.SpecField, constants.FieldStatus, constants.FieldPhase)
	roles, _, _ := unstructured.NestedStringSlice(obj.Object, constants.SpecField, constants.FieldRoleRefs)
	if phase != phaseActive || !slices.Equal(roles, []string{apiconstants.RoleIDAdmin}) {
		t.Fatalf("stored phase = %q roles = %v, want %q and only %s", phase, roles, phaseActive, apiconstants.RoleIDAdmin)
	}

	client = installAdminWorld(t, plantedHash, nil)
	mustCreate(t, client, gvrOf(userMD), userMD.Namespace,
		crd(userMD, constants.AdminUserName, map[string]any{constants.FieldRoleRefs: []any{apiconstants.RoleIDAdmin}}))
	failOn(client, "patch", userMD.Plural, errBoom)
	if err := startup.PrepareSingleAdmin(); err == nil || !strings.Contains(err.Error(), errBoom.Error()) {
		t.Fatalf("err = %v, want the failed phase write", err)
	}
}
