package install

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/telark/telark/cmd/telark/internal/check"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/kube"
	"github.com/telark/telark/cmd/telark/internal/version"
	"helm.sh/helm/v4/pkg/action"
	chartv2 "helm.sh/helm/v4/pkg/chart/v2"
	"helm.sh/helm/v4/pkg/cli/values"
	helmkube "helm.sh/helm/v4/pkg/kube"
	releasev1 "helm.sh/helm/v4/pkg/release/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/client-go/kubernetes"
)

var errBootstrapAdmin = errors.New(constants.ErrBootstrapAdmin)

func NewInstallCommand(kubeFlags *kube.Flags) *cobra.Command {
	opts := &installOptions{kube: kubeFlags}
	cmd := &cobra.Command{
		Use:   constants.InstallUse,
		Short: constants.InstallShort,
		Long:  constants.InstallLong,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.run(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&opts.bootstrapAdmin, constants.FlagBootstrapAdmin, constants.EmptyString, constants.FlagBootstrapAdminUsage)
	flags.StringVar(&opts.mode, constants.FlagMode, constants.EmptyString, constants.FlagInstallModeUsage)
	_ = cmd.RegisterFlagCompletionFunc(constants.FlagMode, cobra.FixedCompletions(check.Modes(), cobra.ShellCompDirectiveNoFileComp))
	addChartFlags(cmd, &opts.values, &opts.version, &opts.chartDirectory, &opts.wait, &opts.dryRun)
	return cmd
}

func NewUpgradeCommand(kubeFlags *kube.Flags) *cobra.Command {
	opts := &upgradeOptions{kube: kubeFlags}
	cmd := &cobra.Command{
		Use:   constants.UpgradeUse,
		Short: constants.UpgradeShort,
		Long:  constants.UpgradeLong,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.run(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().BoolVar(&opts.resetValues, constants.FlagResetValues, false, constants.FlagResetValuesUsage)
	addChartFlags(cmd, &opts.values, &opts.version, &opts.chartDirectory, &opts.wait, &opts.dryRun)
	return cmd
}

func addChartFlags(cmd *cobra.Command, vals *values.Options, chartVersion, directory *string, wait, dryRun *bool) {
	flags := cmd.Flags()
	flags.StringArrayVarP(&vals.ValueFiles, constants.FlagValues, constants.FlagValuesShort, nil, constants.FlagValuesUsage)
	flags.StringArrayVar(&vals.Values, constants.FlagSet, nil, constants.FlagSetUsage)
	flags.StringVar(chartVersion, constants.FlagChartVersion, version.Client().Version, constants.FlagChartVersionUsage)
	flags.StringVar(directory, constants.FlagChartDirectory, constants.EmptyString, constants.FlagChartDirectoryUsage)
	flags.BoolVar(wait, constants.FlagHelmWait, false, constants.FlagHelmWaitUsage)
	flags.BoolVar(dryRun, constants.FlagDryRun, false, constants.FlagDryRunUsage)
}

func (o *installOptions) run(ctx context.Context, stdout, stderr io.Writer) error {
	client, err := o.kube.Clientset()
	if err != nil {
		return err
	}
	vals, pre, err := o.settings()
	if err != nil {
		return err
	}
	chart, err := o.prepare(ctx, stdout, check.Run(ctx, client, o.kube.Namespace, stderr, pre))
	if err != nil {
		return err
	}
	released, err := accessor(newInstall(configuration(o.kube), o.kube.Namespace, o.wait, o.dryRun).RunWithContext(ctx, chart, vals))
	if err != nil {
		return fmt.Errorf(constants.ErrInstall, err)
	}
	if o.dryRun {
		return writeDryRun(stdout, released.Manifest(), chart.Metadata.Version, o.kube.Namespace, vals)
	}
	admin := stringAt(vals, constants.KeyApp, constants.KeyAuth, constants.KeyBootstrap, constants.KeyAdmin)
	_, err = fmt.Fprintf(stdout, constants.MsgInstalled, chart.Metadata.Version, o.kube.Namespace, admin)
	return err
}

func (o *installOptions) settings() (map[string]any, check.Options, error) {
	if o.bootstrapAdmin != constants.EmptyString {
		o.values.LiteralValues = append(o.values.LiteralValues, fmt.Sprintf(constants.ValueAdmin, o.bootstrapAdmin))
	}
	if o.mode != constants.EmptyString {
		o.values.LiteralValues = append(o.values.LiteralValues, fmt.Sprintf(constants.ValueMode, o.mode))
	}
	vals, err := merge(&o.values)
	if err != nil {
		return nil, check.Options{}, err
	}
	if stringAt(vals, constants.KeyApp, constants.KeyAuth, constants.KeyBootstrap, constants.KeyAdmin) == constants.EmptyString {
		return nil, check.Options{}, errBootstrapAdmin
	}
	mode := cmp.Or(stringAt(vals, constants.KeyApp, constants.KeyMode), constants.ModeStandard)
	if !slices.Contains(check.Modes(), mode) {
		return nil, check.Options{}, fmt.Errorf(constants.ErrInstallMode, mode)
	}
	kyverno, set := valueAt(vals, constants.KeyKyverno, constants.KeyEnabled).(bool)
	return vals, check.Options{Pre: true, Mode: mode, ExternalKyverno: set && !kyverno,
		Ollama:       holds(vals, true, constants.KeyOllama, constants.KeyEnabled),
		StorageClass: stringAt(vals, constants.KeyApp, constants.KeyPersistence, constants.KeyStorageClass)}, nil
}

func (o *installOptions) prepare(ctx context.Context, stdout io.Writer, pre check.Report) (*chartv2.Chart, error) {
	pre.Print(stdout)
	if err := pre.Err(); err != nil {
		return nil, err
	}
	registry, err := newRegistry()
	if err != nil {
		return nil, err
	}
	chart, signature, err := source{version: o.version, directory: o.chartDirectory, registry: registry}.chart(ctx)
	if err != nil {
		return nil, err
	}
	signed := check.NewReport([]check.Result{signature})
	signed.Print(stdout)
	return chart, signed.Err()
}

func (o *upgradeOptions) run(ctx context.Context, stdout, stderr io.Writer) error {
	client, err := o.kube.Clientset()
	if err != nil {
		return err
	}
	cfg := configuration(o.kube)
	vals, err := merge(&o.values)
	if err != nil {
		return err
	}
	chart, storage, keys, err := o.preflight(ctx, stdout, cfg, client, vals)
	if err != nil {
		return err
	}
	if o.dryRun {
		_, err := fmt.Fprintf(stdout, constants.MsgDryRunUpgrade, chart.Metadata.Version)
		return err
	}
	if err := keys.run(ctx, stdout); err != nil {
		return err
	}
	if err := storage.run(ctx, stdout); err != nil {
		return errors.Join(err, keys.restore(ctx))
	}
	upgrade := newUpgrade(cfg, o.kube.Namespace, o.resetValues, o.wait, false)
	released, err := accessor(upgrade.RunWithContext(ctx, constants.ReleaseName, chart, vals))
	if err != nil {
		return errors.Join(fmt.Errorf(constants.ErrUpgrade, err), storage.recover(ctx), keys.restore(ctx))
	}
	if err := keys.start(ctx, released.Manifest()); err != nil {
		return fmt.Errorf(constants.ErrKeysStart, err)
	}
	if _, err := fmt.Fprintf(stdout, constants.MsgUpgraded, chart.Metadata.Version, o.kube.Namespace); err != nil {
		return err
	}
	after := check.Run(ctx, client, o.kube.Namespace, stderr, check.Options{Wait: constants.UpgradeCheckWait})
	after.Print(stdout)
	return after.Err()
}

func (o *upgradeOptions) preflight(ctx context.Context, stdout io.Writer, cfg *action.Configuration, client kubernetes.Interface,
	vals map[string]any) (*chartv2.Chart, *storageCopy, *keyCopy, error) {
	installed, err := installedRelease(cfg, o.kube.Namespace)
	if err != nil {
		return nil, nil, nil, err
	}
	registry, err := newRegistry()
	if err != nil {
		return nil, nil, nil, err
	}
	chart, signature, err := source{version: o.version, directory: o.chartDirectory, registry: registry}.chart(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	published := func() ([]string, error) {
		return fetch(registry, func() ([]string, error) { return registry.Tags(constants.ChartRepository) })
	}
	room := runtimeRoom(ctx, client, installed.Chart.Values, installed.Config, vals)
	renamed := renamedValues(installed.Config, vals, chart.Values, o.resetValues)
	nats := movedValues(natsMoves, constants.NATSConfig, constants.ChartNATS, installed.Config, vals, chart.Values, o.resetValues)
	valkey := movedValues(redisMoves, constants.ValkeyAuth, constants.ChartValkey, installed.Config, vals, chart.Values, o.resetValues)
	runtime := keptRuntime(installed.Chart.Values, installed.Config, vals, chart.Values, o.resetValues)
	redis := liveRedis(ctx, client, o.kube.Namespace)
	server, manifest := o.serverChecks(ctx, cfg, client, installed, chart, probeValues(vals, chart.Values, redis))
	keys, copies := planKeys(cfg, client, installed, manifest, redis, vals)
	storage, moves := planStorage(ctx, cfg, client, installed, manifest)
	report := check.NewReport(slices.Concat(
		[]check.Result{signature, step(installed.Chart.Metadata.Version, chart.Metadata.Version, published)}, renamed, nats, valkey, runtime,
		room,
		server,
		copies, moves,
		[]check.Result{warnOnly(check.RecoveryRequest(ctx, client, o.kube.Namespace)), warnOnly(enforcePlans(ctx, client, o.kube.Namespace))}))
	report.Print(stdout)
	return chart, storage, keys, report.Err()
}

// A release whose switch is on, stored or from its chart's default, runs Ollama, whose requests the free capacity has
// left out. Read before keptRuntime, which turns the switch on for a release that runs Ollama from the old default.
func runtimeRoom(ctx context.Context, client kubernetes.Interface, installedDefaults, stored, vals map[string]any) []check.Result {
	enabled := []string{constants.KeyOllama, constants.KeyEnabled}
	installed := stored
	if valueAt(stored, enabled...) == nil {
		installed = installedDefaults
	}
	if !holds(vals, true, enabled...) {
		return nil
	}
	cpuMillis, memoryMiB := runtimeRequests(vals, stored, installedDefaults)
	if holds(installed, true, enabled...) {
		// A runtime that runs has its requests counted as taken: only what a bigger size adds needs room.
		hadCPU, hadMemory := runtimeRequests(stored, installedDefaults)
		cpuMillis, memoryMiB = max(cpuMillis-hadCPU, constants.DefaultInitValue), max(memoryMiB-hadMemory, constants.DefaultInitValue)
		if cpuMillis == constants.DefaultInitValue && memoryMiB == constants.DefaultInitValue {
			return nil
		}
	}
	return []check.Result{check.RuntimeCapacity(ctx, client, cpuMillis, memoryMiB)}
}

// The first source that sets a request names it; a chart without one gets the size its defaults render.
func runtimeRequests(sources ...map[string]any) (cpuMillis, memoryMiB int64) {
	cpuMillis, memoryMiB = constants.OllamaCPUMillis, constants.OllamaMemoryMiB
	if cpu, set := runtimeRequest(constants.KeyCPU, sources); set {
		cpuMillis = cpu.MilliValue()
	}
	if memory, set := runtimeRequest(constants.KeyMemory, sources); set {
		memoryMiB = memory.Value() / constants.BytesPerMiB
	}
	return cpuMillis, memoryMiB
}

func runtimeRequest(key string, sources []map[string]any) (resource.Quantity, bool) {
	for _, source := range sources {
		if value := valueAt(source, constants.KeyOllama, constants.KeyResources, constants.KeyRequests, key); value != nil {
			quantity, err := resource.ParseQuantity(fmt.Sprint(value))
			return quantity, err == nil
		}
	}
	return resource.Quantity{}, false
}

// A client-side release never conflicts with another field manager, so its probe forces: a dry run persists nothing.
func (o *upgradeOptions) serverChecks(ctx context.Context, cfg *action.Configuration, client kubernetes.Interface,
	installed *releasev1.Release, chart *chartv2.Chart, vals map[string]any) (results []check.Result, manifest string) {
	upgrade := newUpgrade(cfg, o.kube.Namespace, o.resetValues, o.wait, true)
	// Helm deletes the nulls from the map it merges the stored values into, and the upgrade after needs them too: vals is a copy.
	dryRun, err := accessor(upgrade.RunWithContext(ctx, constants.ReleaseName, chart, vals))
	var targets helmkube.ResourceList
	if err == nil {
		targets, err = cfg.KubeClient.Build(strings.NewReader(dryRun.Manifest()), false)
	}
	if err != nil {
		return []check.Result{check.Fail(constants.CheckServerDryRun, fmt.Sprintf(constants.MsgServerRefuses, err))}, constants.EmptyString
	}
	return []check.Result{serverApply(targets, o.kube.Namespace, forced(installed)),
		storedObjects(ctx, client, o.kube.Namespace, chart.Metadata.Version, dryRun.Manifest())}, dryRun.Manifest()
}

func forced(installed *releasev1.Release) bool {
	return installed.ApplyMethod != string(releasev1.ApplyMethodServerSideApply)
}

// 0.3.0 renamed the key with no alias, and the chart's schema refuses the old one a 0.2 release still stores. A target
// still reads the old key when its defaults lack the new one, whatever its version says (a checkout keeps the last one).
func renamedValues(stored, vals, defaults map[string]any, reset bool) []check.Result {
	old, held := valueAt(stored, constants.KeyApp, constants.KeySecurity, constants.KeyBreakGlass).(map[string]any)
	renamed := []string{constants.KeyApp, constants.KeyAuth, constants.KeyRequest, constants.KeyWaitHours}
	if reset || !held || valueAt(defaults, renamed...) == nil {
		return nil
	}
	// A null drops the key from the values Helm reuses.
	setValue(vals, nil, constants.KeyApp, constants.KeySecurity, constants.KeyBreakGlass)
	hours := old[constants.KeyWaitHours]
	if hours == nil || valueAt(vals, renamed...) != nil || valueAt(stored, renamed...) != nil {
		return []check.Result{check.Pass(constants.CheckRenamedValues, constants.MsgValueDropped)}
	}
	setValue(vals, hours, renamed...)
	return []check.Result{check.Pass(constants.CheckRenamedValues, fmt.Sprintf(constants.MsgValueMoved, hours))}
}

// 0.3.0 installs no Ollama by default. A release that runs it from the old default keeps it, since only a fresh install
// should start without it; a value the user set, on the release or the command line, decides alone.
func keptRuntime(installedDefaults, stored, vals, defaults map[string]any, reset bool) []check.Result {
	enabled := []string{constants.KeyOllama, constants.KeyEnabled}
	old := []string{constants.KeyApp, constants.KeyOllama, constants.KeyEnabled}
	if reset || !holds(installedDefaults, true, enabled...) || !holds(defaults, false, enabled...) ||
		valueAt(stored, enabled...) != nil || valueAt(stored, old...) != nil || given(vals, enabled...) || given(vals, old...) {
		return nil
	}
	setValue(vals, true, enabled...)
	return []check.Result{check.Pass(constants.CheckModelRuntime, constants.MsgRuntimeKept)}
}

// Bitnami's "-" (no class) and false (an emptyDir) mean something else in the official chart, and nats.resources replaced
// Bitnami's preset where the new key merges into telark's sizes, so the chart's guard keeps them.
var natsMoves = []valueMove{
	{from: constants.NATSPersistenceSize, to: constants.NATSFileStoreSize},
	{from: constants.NATSPersistenceClass, to: constants.NATSFileStoreClass, unmovable: constants.BitnamiNoStorageClass},
	{from: constants.NATSPersistenceEnabled, to: constants.NATSFileStoreEnabled, unmovable: false},
	{from: constants.NATSImageRegistry, to: constants.NATSContainerRegistry},
	{from: constants.NATSImageRepository, to: constants.NATSContainerRepository},
	{from: constants.NATSImageTag, to: constants.NATSContainerTag},
	{from: constants.NATSImageDigest, to: constants.NATSContainerDigest},
	{from: constants.NATSImagePullPolicy, to: constants.NATSContainerPullPolicy},
	{from: constants.NATSNodeSelector, to: constants.NATSPodNodeSelector},
	{from: constants.NATSTolerations, to: constants.NATSPodTolerations},
	{from: constants.NATSAffinity, to: constants.NATSPodAffinity},
	{from: constants.NATSTopologySpread, to: constants.NATSPodTopologySpread},
	{from: constants.NATSPriorityClass, to: constants.NATSPodPriorityClass},
	{from: constants.NATSScheduler, to: constants.NATSPodScheduler},
	{from: constants.NATSHostAliases, to: constants.NATSPodHostAliases},
	{from: constants.NATSAutomountToken, to: constants.NATSPodAutomountToken},
	{from: constants.NATSPodAnnotations, to: constants.NATSPodMetaAnnotations},
	{from: constants.NATSPodLabels, to: constants.NATSPodMetaLabels},
	{from: constants.NATSUpdateStrategy, to: constants.NATSSetUpdateStrategy},
	{from: constants.NATSPodManagement, to: constants.NATSSetPodManagement},
	{from: constants.NATSBudgetCreate, to: constants.NATSBudgetEnabled},
	{from: constants.NATSAccountCreate, to: constants.NATSAccountEnabled},
	{from: constants.NATSAccountAnnotations, to: constants.NATSAccountMetaAnnots},
	{from: constants.NATSAccountAutomount, to: constants.NATSAccountMergeMount},
	{from: constants.NATSServiceType, to: constants.NATSServiceMergeType},
	{from: constants.NATSServiceAnnotations, to: constants.NATSServiceMetaAnnots},
}

// Bitnami's "-" (no class) is a class name to the Valkey chart, so the chart's guard keeps it.
var redisMoves = []valueMove{
	{from: constants.RedisPersistenceSize, to: constants.ValkeyPersistenceSize},
	{from: constants.RedisPersistenceClass, to: constants.ValkeyPersistenceClass, unmovable: constants.BitnamiNoStorageClass},
	{from: constants.RedisResources, to: constants.ValkeyResources},
	{from: constants.RedisNodeSelector, to: constants.ValkeyNodeSelector},
	{from: constants.RedisTolerations, to: constants.ValkeyTolerations},
	{from: constants.RedisAffinity, to: constants.ValkeyAffinity},
	{from: constants.RedisTopologySpread, to: constants.ValkeyTopologySpread},
	{from: constants.RedisPriorityClass, to: constants.ValkeyPriorityClass},
	{from: constants.RedisPodAnnotations, to: constants.ValkeyPodAnnotations},
	{from: constants.RedisPodLabels, to: constants.ValkeyPodLabels},
}

// 0.3.0 replaced Bitnami's NATS and Redis charts, whose keys the chart's guards refuse: each stored one with a direct
// new home moves, once the target reads the new chart's keys (reads names one of them).
func movedValues(moves []valueMove, reads, chart string, stored, vals, defaults map[string]any, reset bool) (results []check.Result) {
	if reset || valueAt(defaults, strings.Split(reads, constants.ValueKeySeparator)...) == nil {
		return nil
	}
	for _, move := range moves {
		from, to := strings.Split(move.from, constants.ValueKeySeparator), strings.Split(move.to, constants.ValueKeySeparator)
		old := valueAt(stored, from...)
		if old == nil || old == move.unmovable || given(vals, from...) {
			continue
		}
		setValue(vals, nil, from...)
		if given(vals, to...) || valueAt(stored, to...) != nil {
			results = append(results, check.Pass(constants.CheckRenamedValues, fmt.Sprintf(constants.MsgChartValueDropped, move.from, move.to)))
			continue
		}
		setValue(vals, old, to...)
		results = append(results, check.Pass(constants.CheckRenamedValues, movedLine(move, old, chart)))
	}
	return results
}

// A table or a list printed with %v reads as Go, not as values.
func movedLine(move valueMove, old any, chart string) string {
	switch old.(type) {
	case map[string]any, []any:
		return fmt.Sprintf(constants.MsgChartBlockMoved, move.from, move.to, chart)
	}
	return fmt.Sprintf(constants.MsgChartValueMoved, move.from, old, move.to, chart)
}

func cloneValues(vals map[string]any) map[string]any {
	clone := maps.Clone(vals)
	for key, value := range clone {
		if table, ok := value.(map[string]any); ok {
			clone[key] = cloneValues(table)
		}
	}
	return clone
}

// A parent the command line sets to a non-table, null included, replaces the whole path.
func given(vals map[string]any, path ...string) bool {
	var value any = vals
	for _, key := range path {
		level, table := value.(map[string]any)
		if !table {
			return true
		}
		next, found := level[key]
		if !found {
			return false
		}
		value = next
	}
	return true
}

func setValue(vals map[string]any, value any, path ...string) {
	last := len(path) - constants.DefaultIncrementValue
	for _, key := range path[:last] {
		next, ok := vals[key].(map[string]any)
		if !ok {
			next = map[string]any{}
			vals[key] = next
		}
		vals = next
	}
	vals[path[last]] = value
}
