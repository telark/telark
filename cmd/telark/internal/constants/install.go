package constants

import "time"

const (
	InstallUse   = "install"
	InstallShort = "Install Telark with Helm, after the pre-install checks"
	InstallLong  = "telark install runs the checks of telark check --pre, then installs the signed Telark chart as the Helm " +
		"release telark, so helm list, helm get values and helm upgrade keep working on it."
	UpgradeUse   = "upgrade"
	UpgradeShort = "Upgrade Telark with Helm, after the pre-upgrade checks"
	UpgradeLong  = "telark upgrade keeps the release's values, takes the new chart's defaults and runs the pre-upgrade " +
		"checks first. Afterward it waits for telark check to pass."
)

const (
	FlagBootstrapAdmin      = "bootstrap-admin"
	FlagBootstrapAdminUsage = "The email of the bootstrap admin, the account that signs in first (app.auth.bootstrap.admin)"
	FlagInstallModeUsage    = "The app.mode that sizes Telark: minimal, standard or performance"
	FlagValues              = "values"
	FlagValuesShort         = "f"
	FlagValuesUsage         = "A values file (repeatable)"
	FlagSet                 = "set"
	FlagSetUsage            = "A value as key=value (repeatable)"
	FlagChartVersion        = "version"
	FlagChartVersionUsage   = "The chart version (default: this CLI's version)"
	FlagChartDirectory      = "chart-directory"
	FlagChartDirectoryUsage = "A chart checkout to use instead of the registry, without the signature check"
	FlagHelmWait            = "wait"
	FlagHelmWaitUsage       = "Wait until every object is ready"
	FlagDryRun              = "dry-run"
	FlagDryRunUsage         = "Run the checks and render on the server without changing anything"
	FlagResetValues         = "reset-values"
	FlagResetValuesUsage    = "Start from the chart's defaults instead of the release's values"
)

const (
	CheckSignature     = "signature"
	CheckStep          = "step"
	CheckStoredObjects = "stored-objects"
	CheckServerDryRun  = "server-dry-run"
	CheckEnforcePlans  = "enforce-plans"
	CheckStorage       = "exporter-storage"
)

const (
	MsgSignatureValid       = "The chart's signature is valid: %s"
	MsgSignatureInvalid     = "The chart's signature doesn't verify: %s"
	MsgSignatureNoCosign    = "cosign isn't installed, so the chart's signature wasn't checked: install cosign to check it"
	MsgSignatureSkipped     = "The chart comes from %s, so its signature isn't checked"
	MsgSignaturePinned      = "The chart's digest is the one this CLI pins for %s: %s"
	MsgSignatureMismatch    = "The %s chart's digest is %s, not the %s this CLI pins for it: it isn't the published chart"
	MsgSignatureUnpinned    = "%s predates the charts signed on their release tag, and this CLI pins no digest for it: pick a newer release"
	MsgStepSame             = "%s is the release already installed"
	MsgStepNext             = "%s → %s is the next release"
	MsgStepDowngrade        = "%s is older than the installed %s: go back with helm rollback instead"
	MsgStepSkips            = "%s → %s skips %s: upgrade one release at a time"
	MsgStepUnlisted         = "Couldn't list the published releases, so skipped ones aren't checked: %v"
	MsgObjectsFit           = "Every stored object (%d) fits the %s schemas"
	MsgObjectsInvalid       = "Stored objects that don't fit the %s schemas (%d): %s"
	MsgObjectsPruned        = "The %s schemas drop fields from stored objects (%d): %s"
	MsgObjectsNoCRDs        = "The chart installs no CRDs (crds.enabled=false), so the stored objects aren't checked"
	MsgObjectExample        = "%s/%s: %s"
	MsgServerAccepts        = "The server accepts every object of the upgrade (%d, dry run)"
	MsgServerRefusesObjects = "The server refuses %d of %d objects (dry run): %s"
	MsgServerRefuses        = "The server refuses the upgrade (dry run): %v"
	MsgNoEnforcePlans       = "No protection plan enforces now"
	MsgEnforcePlans         = "Protection plans enforce now (%d): Kyverno restarts during the upgrade, and its failure policy " +
		"decides what happens to changes meanwhile"
	MsgStorageMoves      = "The exporter's data moves to new claims (%s): the exporter stops while a Job copies it, before the upgrade"
	MsgStorageUnmanaged  = "The release doesn't hold the Deployment %s on the claims it mounts, so the exporter can't be stopped to copy its data"
	MsgStorageDropped    = "The target mounts no claim at %s, where the exporter keeps data on %s: keep app.persistence.enabled=true"
	MsgStorageMove       = "%s → %s"
	MsgStorageCopying    = "Copying the exporter's data (%s).\n"
	MsgStorageCopied     = "Copied the exporter's data: the old claims are kept.\n"
	MsgInstalled         = "Installed Telark %s in namespace %q.\nNext:\n  telark check\n  telark auth enroll --email %s\n"
	MsgUpgraded          = "Upgraded Telark to %s in namespace %q.\n"
	MsgDryRunInstall     = "Dry run of Telark %s in namespace %q: nothing changed.\nValues:\n"
	MsgDryRunObjects     = "Objects:\n"
	MsgDryRunUpgrade     = "Dry run of the upgrade to %s: nothing changed.\n"
	MsgObjectKind        = "  %-34s %d\n"
	ErrBootstrapAdmin    = "pass --bootstrap-admin <email>: the chart requires the bootstrap admin (app.auth.bootstrap.admin)"
	ErrNoRelease         = "no Telark release in namespace %q: install it with telark install"
	ErrPullChart         = "pull the chart %s: %w"
	ErrLoadChart         = "load the chart from %s: %w"
	ErrChartVersion      = "%s holds the chart %s: the registry served another version"
	ErrChartDependencies = "the chart in %s lacks its subcharts, so build them first (make deps, or helm dependency build): %w"
	ErrInstallMode       = "app.mode %q: must be minimal, standard or performance"
	ErrInstall           = "install: %w"
	ErrUpgrade           = "upgrade: %w"
	ErrStorageClaims     = "create the exporter's new claims: %w"
	ErrStorageStop       = "stop the exporter: %w"
	ErrStorageCopy       = "copy the exporter's data (the exporter runs again on its old claims, and telark upgrade retries the copy): %w"
	ErrStorageJobFailed  = "the copy Job failed"
	ErrStorageJobLogs    = "%w: read kubectl logs -n %s job/%s"
	ReadExporter         = "the exporter's Deployment"
	ReadStoredObjects    = "the stored objects"
	ErrCopyJobPull       = "the pod %s can't pull the image of its container %s (%s: %s): fix the image or its registry access, " +
		"then run telark upgrade again"
	ErrRegistryRefused = "%w (retried without a saved login, after ghcr.io answered %d): if a login for ghcr.io is saved, " +
		"remove it (docker logout ghcr.io, helm registry logout ghcr.io) and try again"
	ErrCopyClaimsHeld = "these pods still mount a claim the copy uses: %s (%w): delete each one that doesn't end by itself " +
		"(kubectl delete pod), then run telark upgrade again"
)

const (
	ReleaseName                = "telark"
	ChartRepository            = "ghcr.io/telark/charts/telark"
	ChartTagSeparator          = ":"
	ChartDigestSeparator       = "@"
	HelmFieldManager           = "helm"
	ManagedByLabel             = "app.kubernetes.io/managed-by"
	ManagedByHelm              = "Helm"
	ReleaseNameAnnotation      = "meta.helm.sh/release-name"
	ReleaseNamespaceAnnotation = "meta.helm.sh/release-namespace"
	HelmDriver                 = "secret"
	HelmTimeout                = 5 * time.Minute
	HelmStatusWorkers          = 8
	UpgradeCheckWait           = 5 * time.Minute
	ServerSideApplyAuto        = "auto"
	CRDKind                    = "CustomResourceDefinition"
	MaxExamples                = 3
	CosignCommand              = "cosign"
	CosignVerify               = "verify"
	CosignIdentityFlag         = "--certificate-identity"
	CosignIdentity             = "https://github.com/telark/telark/.github/workflows/release-charts.yaml@refs/tags/v%s"
	CosignIssuerFlag           = "--certificate-oidc-issuer"
	CosignIssuer               = "https://token.actions.githubusercontent.com"
	CosignConfigPattern        = "telark-cosign-"
	DockerConfigVariable       = "DOCKER_CONFIG="
	TagSignedSince             = "0.3.0-0"
	PinnedChart020             = "0.2.0"
	PinnedDigest020            = "sha256:73cf5871a4370a85170b4aed425a2912eb8bdddbb1ac76009b43c89b4baffebc"
	PinnedChart021             = "0.2.1"
	PinnedDigest021            = "sha256:127566bf457086d4a1bc5f0bf8213bebf4ab02b847175391550e44a86db317e3"
	PinnedChart022             = "0.2.2"
	PinnedDigest022            = "sha256:d19e0b997c4bb0e4bead5f1867b18a302b8cf19d3c57c8bfcb4395264b1dbb9a"
	PinnedChart023             = "0.2.3"
	PinnedDigest023            = "sha256:90b9f3fa735890966c70a8c174657350a933757d4b67c5ab021e67577fed237a"
	KindDeployment             = "Deployment"
	DocumentSeparator          = "\n---\n"
	KindClaim                  = "PersistentVolumeClaim"
	KeyReplicas                = "replicas"
	NoReplicas                 = 0
	StorageCopyJobPrefix       = "telark-storage-copy-"
	StorageCopyName            = "telark-storage-copy"
	StorageCopyCommand         = "/app/copy-tree"
	StoragePreviousPath        = "/previous"
	StoragePreviousVolume      = "previous-"
	StorageCopyBackoffLimit    = 2
	StorageVolumesPerMove      = 2
	StorageCopyJobTTLSeconds   = 24 * 60 * 60
	StoragePollInterval        = time.Second
	StorageStopTimeout         = 2 * time.Minute
	StorageCopyTimeout         = 30 * time.Minute
	ReasonImagePullBackOff     = "ImagePullBackOff"
	ReasonErrImagePull         = "ErrImagePull"
	KeyApp                     = "app"
	KeyAuth                    = "auth"
	KeyBootstrap               = "bootstrap"
	KeyAdmin                   = "admin"
	KeyMode                    = "mode"
	KeyPersistence             = "persistence"
	KeyStorageClass            = "storageClass"
	KeyKyverno                 = "kyverno"
	KeyEnabled                 = "enabled"
	ValueAdmin                 = "app.auth.bootstrap.admin=%s"
	ValueMode                  = "app.mode=%s"
)
