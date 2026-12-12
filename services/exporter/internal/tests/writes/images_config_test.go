package writes

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	roledata "github.com/telark/telark/internal/data/resources/role"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	confighandler "github.com/telark/telark/services/exporter/internal/handlers/config"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	keyNamespace        = "namespace"
	registryNamespace   = "team-a"
	registryName        = "regcred"
	registrySecretPatch = `{"images":{"registrySecret":{"namespace":"team-a","name":"regcred"}}}`
	registrySecretLog   = `config: user "owner\nforged line" set spec.images to "map[registrySecret:map[name:regcred namespace:team-a]]"`
)

func stdoutOf(t *testing.T, fn func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	fn()
	os.Stdout = original
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func patchConfigAs(t *testing.T, identity xauthz.Identity, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/v1/config", strings.NewReader(body))
	w := httptest.NewRecorder()
	confighandler.PatchConfig()(w, r.WithContext(xauthz.WithIdentity(r.Context(), identity)))
	return w
}

// The reference says which Secret the registry reader signs in with: a Settings Owner stores it, the change is
// logged with who made it, and a name that holds a newline can't start a forged line.
func TestConfigPatchStoresAndLogsTheRegistrySecret(t *testing.T) {
	client := installFake(t, defaultConfig(), trustSecret(oldJWK))
	owner := xauthz.Identity{UserID: "owner\nforged line", Grants: xauthz.Grants{
		Levels: map[string]roledata.PermissionLevel{roledata.ScopeSettings: roledata.PermissionLevelOwner},
	}}
	var code int
	out := stdoutOf(t, func() { code = patchConfigAs(t, owner, registrySecretPatch).Code })
	if code != http.StatusOK || !strings.Contains(out, registrySecretLog) {
		t.Fatalf("code = %d, log = %q, want %s", code, out, registrySecretLog)
	}
	kept := stored(t, client, v1alpha1.TelarkConfigMetadata, v1alpha1.TelarkConfigSingleton)
	ref, _, _ := unstructured.NestedStringMap(kept.Object, keySpec, telarkconfig.FieldImages, telarkconfig.FieldRegistrySecret)
	if ref[keyName] != registryName || ref[keyNamespace] != registryNamespace {
		t.Fatalf("stored spec.images.registrySecret = %v, want %s/%s", ref, registryNamespace, registryName)
	}
	if quiet := stdoutOf(t, func() { patchConfigAs(t, owner, `{"snapshots":{"maxPerApp":3}}`) }); strings.Contains(quiet, "spec.images") {
		t.Fatalf("a patch without the reference logged %q", quiet)
	}
	contributor := xauthz.Identity{Grants: xauthz.Grants{
		Levels: map[string]roledata.PermissionLevel{roledata.ScopeSettings: roledata.PermissionLevelContributor},
	}}
	if got := patchConfigAs(t, contributor, registrySecretPatch).Code; got != http.StatusForbidden {
		t.Fatalf("a Contributor's patch = %d, want 403", got)
	}
}
