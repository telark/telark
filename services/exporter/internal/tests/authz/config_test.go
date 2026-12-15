package authz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	roledata "github.com/telark/telark/internal/data/resources/role"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
)

const (
	keyEnabled   = "enabled"
	keyVersion   = "version"
	keyUnknown   = "foo"
	versionValue = "1.31"
)

func settingsIdentity(level roledata.PermissionLevel, denied ...string) xauthz.Identity {
	grants := xauthz.Grants{
		Levels: map[string]roledata.PermissionLevel{roledata.ScopeSettings: level},
	}
	if len(denied) > constants.DefaultInitValue {
		grants.Denied = map[string][]string{roledata.ScopeSettings: denied}
	}
	return xauthz.Identity{UserID: callerID, Grants: grants}
}

func patchRequest(identity xauthz.Identity) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPatch, "/api/v1/config", nil)
	return r.WithContext(xauthz.WithIdentity(r.Context(), identity))
}

// The route's own check is Contributor, so without this guard a Contributor
// could write every part of the config, including the AI keys the role model
// reserves for Owner.
func TestGuardConfigPatchLevelPerField(t *testing.T) {
	tests := []struct {
		name  string
		level roledata.PermissionLevel
		field string
		want  bool
	}{
		{"contributor edits discovery config", roledata.PermissionLevelContributor, telarkconfig.FieldExcludedNamespaces, true},
		{"contributor edits snapshot storage", roledata.PermissionLevelContributor, telarkconfig.FieldSnapshots, true},
		{"contributor cannot touch ai", roledata.PermissionLevelContributor, telarkconfig.FieldAI, false},
		{"owner edits ai", roledata.PermissionLevelOwner, telarkconfig.FieldAI, true},
		{"contributor cannot set the registry secret", roledata.PermissionLevelContributor, telarkconfig.FieldImages, false},
		{"owner sets the registry secret", roledata.PermissionLevelOwner, telarkconfig.FieldImages, true},
		{"admin sets the registry secret", roledata.PermissionLevelAdmin, telarkconfig.FieldImages, true},
		{"owner cannot touch oidc", roledata.PermissionLevelOwner, telarkconfig.FieldOIDC, false},
		{"settings admin cannot touch oidc", roledata.PermissionLevelAdmin, telarkconfig.FieldOIDC, false},
		{"readonly edits nothing", roledata.PermissionLevelReadOnly, telarkconfig.FieldExcludedNamespaces, false},
		{"admin cannot touch cluster", roledata.PermissionLevelAdmin, telarkconfig.FieldCluster, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			spec := map[string]any{tt.field: "value"}

			got := authz.GuardConfigPatch(w, patchRequest(settingsIdentity(tt.level)), spec)

			if got != tt.want {
				t.Errorf("GuardConfigPatch() = %v, want %v", got, tt.want)
			}
			if !tt.want && w.Code != http.StatusForbidden {
				t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
			}
		})
	}
}

// The settings rules an admin can untick on a role must actually bite.
func TestGuardConfigPatchHonorsDenyRules(t *testing.T) {
	tests := []struct {
		name   string
		field  string
		action string
		level  roledata.PermissionLevel
	}{
		{"discovery config denied", telarkconfig.FieldExcludedNamespaces, roledata.ActionEditDiscoveryConfig, roledata.PermissionLevelOwner},
		{"snapshot storage denied", telarkconfig.FieldSnapshots, roledata.ActionEditSnapshotStorage, roledata.PermissionLevelOwner},
		{"ai insights denied", telarkconfig.FieldAI, roledata.ActionControlAIInsights, roledata.PermissionLevelOwner},
		{"image settings denied", telarkconfig.FieldImages, roledata.ActionEditImageSettings, roledata.PermissionLevelOwner},
		{"image settings denied to an admin", telarkconfig.FieldImages, roledata.ActionEditImageSettings, roledata.PermissionLevelAdmin},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			rule := xauthz.RuleKey(roledata.ScopeSettings, tt.action)
			identity := settingsIdentity(tt.level, rule)

			if authz.GuardConfigPatch(w, patchRequest(identity), map[string]any{tt.field: "value"}) {
				t.Errorf("deny rule %q did not block the field", rule)
			}
		})
	}
}

// Denying one setting must not withhold the others.
func TestGuardConfigPatchDenyIsPerField(t *testing.T) {
	w := httptest.NewRecorder()
	rule := xauthz.RuleKey(roledata.ScopeSettings, roledata.ActionEditSnapshotStorage)
	identity := settingsIdentity(roledata.PermissionLevelOwner, rule)

	spec := map[string]any{telarkconfig.FieldExcludedNamespaces: []any{"kube-system"}}
	if !authz.GuardConfigPatch(w, patchRequest(identity), spec) {
		t.Error("a deny on snapshot storage blocked discovery config")
	}
}

// A body touching several parts must satisfy the strictest of them.
func TestGuardConfigPatchChecksEveryFieldPresent(t *testing.T) {
	w := httptest.NewRecorder()
	spec := map[string]any{
		telarkconfig.FieldExcludedNamespaces: []any{"kube-system"},
		telarkconfig.FieldAI:                 map[string]any{"enabled": true},
	}

	identity := settingsIdentity(roledata.PermissionLevelContributor)
	if authz.GuardConfigPatch(w, patchRequest(identity), spec) {
		t.Error("an Owner-only field slipped through beside a Contributor one")
	}
}

// The cluster version is reported by discovery; a session, even one holding
// Admin on ALL, never writes it.
func TestGuardConfigPatchClusterIsInternalOnly(t *testing.T) {
	spec := map[string]any{telarkconfig.FieldCluster: map[string]any{keyVersion: versionValue}}
	for name, identity := range map[string]xauthz.Identity{
		"no scopes":    {UserID: callerID},
		"admin on all": levels(roledata.ScopeAll, roledata.PermissionLevelAdmin),
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			if authz.GuardConfigPatch(w, patchRequest(identity), spec) {
				t.Error("a session wrote the cluster version")
			}
			if w.Code != http.StatusForbidden {
				t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
			}
		})
	}
}

func TestGuardConfigPatchDeniesWithoutIdentity(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/v1/config", nil)

	if authz.GuardConfigPatch(w, r, map[string]any{telarkconfig.FieldAI: "x"}) {
		t.Error("allowed with no identity in context")
	}
}

// Auth is the one service the route lists, so a service's token writes what auth writes and nothing else: not
// the fields a session's grant governs, and not the cluster version, which has a route of its own.
func TestGuardConfigPatchKeepsAServiceToTheAuthFields(t *testing.T) {
	version := map[string]any{keyVersion: versionValue}
	resourceVersion := map[string]any{constants.ResourceVersionField: "7"}
	tests := []struct {
		name string
		spec map[string]any
		want bool
	}{
		{"oidc beside the unwrapped metadata", map[string]any{telarkconfig.FieldOIDC: true, constants.MetadataField: resourceVersion}, true},
		{"an empty patch, which reads as GET does", map[string]any{}, true},
		{"cluster", map[string]any{telarkconfig.FieldCluster: version}, false},
		{"ai", map[string]any{telarkconfig.FieldAI: "x"}, false},
		{"the registry secret", map[string]any{telarkconfig.FieldImages: map[string]any{}}, false},
		{"excluded namespaces", map[string]any{telarkconfig.FieldExcludedNamespaces: []any{}}, false},
		{"snapshots", map[string]any{telarkconfig.FieldSnapshots: "x"}, false},
		{"an auth field beside cluster", map[string]any{telarkconfig.FieldOIDC: true, telarkconfig.FieldCluster: version}, false},
		{"an unknown key", map[string]any{keyUnknown: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			if got := authz.GuardConfigPatch(w, patchRequest(internalIdentity), tt.spec); got != tt.want {
				t.Fatalf("GuardConfigPatch = %v, want %v (%d)", got, tt.want, w.Code)
			}
			if !tt.want && w.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
			}
		})
	}
}

// The cluster route answers discovery alone, and its body holds the cluster view key and nothing else: no
// session passes, and a service's token writes no other field through it.
func TestGuardClusterPatchTakesOnlyTheClusterKeyFromAService(t *testing.T) {
	version := map[string]any{keyVersion: versionValue}
	cluster := map[string]any{telarkconfig.FieldCluster: version}
	tests := []struct {
		name     string
		identity xauthz.Identity
		spec     map[string]any
		want     bool
	}{
		{"a service, cluster", internalIdentity, cluster, true},
		{"a service, cluster beside the unwrapped metadata", internalIdentity,
			map[string]any{telarkconfig.FieldCluster: version, constants.MetadataField: map[string]any{}}, true},
		{"a service, oidc", internalIdentity, map[string]any{telarkconfig.FieldOIDC: true}, false},
		{"a service, cluster beside oidc", internalIdentity,
			map[string]any{telarkconfig.FieldCluster: version, telarkconfig.FieldOIDC: true}, false},
		{"a service, an unknown key", internalIdentity, map[string]any{keyUnknown: true}, false},
		{"admin on ALL, cluster", allAdmin(), cluster, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			if got := authz.GuardClusterPatch(w, patchRequest(tt.identity), tt.spec); got != tt.want {
				t.Fatalf("GuardClusterPatch = %v, want %v (%d)", got, tt.want, w.Code)
			}
			if !tt.want && w.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
			}
		})
	}
}

func TestGuardClusterPatchDeniesWithoutIdentity(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/v1/config/cluster", nil)

	if authz.GuardClusterPatch(w, r, map[string]any{telarkconfig.FieldCluster: "x"}) || w.Code != http.StatusForbidden {
		t.Errorf("allowed with no identity in context (%d)", w.Code)
	}
}

// Whoever controls the identity settings decides who can sign in, so auth is their
// only writer: every session is refused, Admin on ALL included.
func TestGuardConfigPatchIdentitySettingsAreInternalOnly(t *testing.T) {
	tests := []struct {
		name     string
		identity xauthz.Identity
		want     bool
	}{
		{"admin on ALL", levels(roledata.ScopeAll, roledata.PermissionLevelAdmin), false},
		{"admin on settings only", settingsIdentity(roledata.PermissionLevelAdmin), false},
		{"internal", internalIdentity, true},
	}
	// The JWK is stored in a Secret, not the CR, but it is the same trust decision.
	bodies := map[string]map[string]any{
		"oidc flags":        {telarkconfig.FieldOIDC: map[string]any{keyEnabled: true}},
		"oidc jwk only":     {telarkconfig.FieldOIDC: map[string]any{telarkconfig.OIDCSecretKey: `{"keys":[]}`}},
		"self-registration": {telarkconfig.FieldSelfRegistration: map[string]any{keyEnabled: true}},
		"auth alerts":       {telarkconfig.FieldAuthAlerts: map[string]any{telarkconfig.FieldNotifyAdmins: false}},
	}
	for _, tt := range tests {
		for bodyName, spec := range bodies {
			t.Run(tt.name+"/"+bodyName, func(t *testing.T) {
				w := httptest.NewRecorder()
				got := authz.GuardConfigPatch(w, patchRequest(tt.identity), spec)
				if got != tt.want {
					t.Fatalf("GuardConfigPatch = %v, want %v (%d)", got, tt.want, w.Code)
				}
				if !tt.want && w.Code != http.StatusForbidden {
					t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
				}
			})
		}
	}
}

// Seen live: PATCH config {} answered 200 with the whole config, OIDC client id
// and trust set included, to callers GET config refuses.
func TestGuardConfigPatchWithoutGovernedFieldNeedsRead(t *testing.T) {
	tests := []struct {
		name     string
		identity xauthz.Identity
		want     bool
	}{
		{"no settings scope", levels(roledata.ScopeApplications, roledata.PermissionLevelOwner), false},
		{"no scopes", xauthz.Identity{UserID: callerID}, false},
		{"settings read-only", settingsIdentity(roledata.PermissionLevelReadOnly), true},
		{"admin on ALL", allAdmin(), true},
	}
	for _, tt := range tests {
		for bodyName, spec := range map[string]map[string]any{"empty": {}, "unknown key": {keyUnknown: true}} {
			t.Run(tt.name+"/"+bodyName, func(t *testing.T) {
				w := httptest.NewRecorder()
				if got := authz.GuardConfigPatch(w, patchRequest(tt.identity), spec); got != tt.want {
					t.Fatalf("GuardConfigPatch = %v, want %v (%d)", got, tt.want, w.Code)
				}
				if !tt.want && w.Code != http.StatusForbidden {
					t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
				}
			})
		}
	}
}
