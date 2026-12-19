package v1alpha1

import (
	"fmt"

	globalshared "github.com/telark/telark/internal/api/shared"
)

type Metadata struct {
	BaseGroup string `json:"baseGroup"`
	Kind      string `json:"kind"`
	Version   string `json:"version"`
	Plural    string `json:"plural"`
	Namespace string `json:"namespace"`
	// View key to status key; an empty status key projects the whole status object.
	StatusFields map[string]string `json:"statusFields,omitempty"`
	// Object name of a kind that holds exactly one object in the namespace.
	Singleton string `json:"singleton,omitempty"`
}

func (metadata *Metadata) GetAPIVersion() string {
	return fmt.Sprintf("%s/%s", metadata.BaseGroup, metadata.Version)
}

const (
	Group    = "telark.io"
	V1Alpha1 = "v1alpha1"
)

const (
	KindApplication    = "Application"
	KindProtectionPlan = "ProtectionPlan"
	KindTelarkConfig   = "TelarkConfig"
	KindCategory       = "Category"
	KindUser           = "User"
	KindGroup          = "Group"
	KindAccessRole     = "AccessRole"
	KindPasskey        = "Passkey"
	KindSession        = "Session"
	KindAuthRequest    = "AuthRequest"

	PluralApplications    = "applications"
	PluralProtectionPlans = "protectionplans"
	PluralTelarkConfigs   = "telarkconfigs"
	PluralCategories      = "categories"
	PluralUsers           = "users"
	PluralGroups          = "groups"
	PluralAccessRoles     = "accessroles"
	PluralPasskeys        = "passkeys"
	PluralSessions        = "sessions"
	PluralAuthRequests    = "authrequests"

	TelarkConfigSingleton = "default"
	CategorySingleton     = "categories"
)

const (
	StatusPhase              = "phase"
	StatusReason             = "reason"
	StatusConditions         = "conditions"
	StatusObservedGeneration = "observedGeneration"
	StatusRenderedPolicies   = "renderedPolicies"
	StatusHealth             = "health"
	StatusHealthCheckedAt    = "healthCheckedAt"
	StatusHealthDetail       = "healthDetail"
	StatusStartedAt          = "startedAt"
	StatusStartedBy          = "startedBy"
	StatusTerminatedAt       = "terminatedAt"
	StatusTerminatedBy       = "terminatedBy"
	StatusApproval           = "approval"
	StatusWindow             = "window"
	StatusResourceCount      = "resourceCount"
	StatusNamespaces         = "namespaces"
	StatusResourceSummary    = "resourceSummary"
	StatusResources          = "resources"
	StatusImages             = "images"
	StatusPorts              = "ports"
	StatusEnvVarKeys         = "envVarKeys"
	StatusConfigMapRefs      = "configMapRefs"
	StatusSecretRefs         = "secretRefs"
	StatusServiceMappings    = "serviceMappings"
	StatusIngressRules       = "ingressRules"
	StatusMetrics            = "metrics"
	StatusSnapshots          = "snapshots"
	StatusRollbacks          = "rollbacks"
	StatusHistory            = "history"
	StatusCreatedAt          = "createdAt"
	StatusLastUpdated        = "lastUpdated"
	StatusCluster            = "cluster"
	StatusRequestID          = "requestId"
	StatusApprovalURL        = "approvalUrl"
	StatusCompletesAt        = "completesAt"
	StatusSealedLink         = "sealedLink"
	StatusLinkExpiresAt      = "linkExpiresAt"
)

var ApplicationMetadata = define(KindApplication, PluralApplications, flat(
	StatusHealth, StatusResourceCount, StatusNamespaces, StatusResourceSummary, StatusResources,
	StatusImages, StatusPorts, StatusEnvVarKeys, StatusConfigMapRefs, StatusSecretRefs,
	StatusServiceMappings, StatusIngressRules, StatusMetrics, StatusSnapshots, StatusRollbacks,
	StatusHistory, StatusCreatedAt, StatusLastUpdated, StatusConditions,
))

var ProtectionPlanMetadata = define(KindProtectionPlan, PluralProtectionPlans, flat(
	StatusPhase, StatusReason, StatusConditions, StatusObservedGeneration, StatusRenderedPolicies,
	StatusHealth, StatusHealthCheckedAt, StatusHealthDetail, StatusStartedAt, StatusStartedBy,
	StatusTerminatedAt, StatusTerminatedBy, StatusApproval, StatusWindow,
))

var TelarkConfigMetadata = singleton(
	define(KindTelarkConfig, PluralTelarkConfigs, flat(StatusCluster)), TelarkConfigSingleton,
)

var CategoryMetadata = singleton(define(KindCategory, PluralCategories, nil), CategorySingleton)

// User phase and AccessRole lifecycle are admin intent, so they stay in spec: no status projection.
var UserMetadata = define(KindUser, PluralUsers, nil)

var GroupMetadata = define(KindGroup, PluralGroups, nil)

var AccessRoleMetadata = define(KindAccessRole, PluralAccessRoles, nil)

var PasskeyMetadata = define(KindPasskey, PluralPasskeys, nil)

var SessionMetadata = define(KindSession, PluralSessions, nil)

var AuthRequestMetadata = define(KindAuthRequest, PluralAuthRequests, flat(
	StatusPhase, StatusReason, StatusRequestID, StatusApprovalURL, StatusCompletesAt, StatusSealedLink, StatusLinkExpiresAt,
))

func define(kind, plural string, statusFields map[string]string) Metadata {
	return Metadata{
		BaseGroup:    Group,
		Kind:         kind,
		Version:      V1Alpha1,
		Plural:       plural,
		Namespace:    globalshared.ReleaseNamespace(),
		StatusFields: statusFields,
	}
}

func singleton(metadata Metadata, name string) Metadata {
	metadata.Singleton = name
	return metadata
}

func flat(keys ...string) map[string]string {
	fields := make(map[string]string, len(keys))
	for _, key := range keys {
		fields[key] = key
	}
	return fields
}
