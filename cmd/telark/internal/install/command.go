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
	chart, storage, err := o.preflight(ctx, stdout, cfg, client, vals)
	if err != nil {
		return err
	}
	if o.dryRun {
		_, err := fmt.Fprintf(stdout, constants.MsgDryRunUpgrade, chart.Metadata.Version)
		return err
	}
	if err := storage.run(ctx, stdout); err != nil {
		return err
	}
	upgrade := newUpgrade(cfg, o.kube.Namespace, o.resetValues, o.wait, false)
	if _, err := upgrade.RunWithContext(ctx, constants.ReleaseName, chart, vals); err != nil {
		return errors.Join(fmt.Errorf(constants.ErrUpgrade, err), storage.recover(ctx))
	}
	if _, err := fmt.Fprintf(stdout, constants.MsgUpgraded, chart.Metadata.Version, o.kube.Namespace); err != nil {
		return err
	}
	after := check.Run(ctx, client, o.kube.Namespace, stderr, check.Options{Wait: constants.UpgradeCheckWait})
	after.Print(stdout)
	return after.Err()
}

func (o *upgradeOptions) preflight(ctx context.Context, stdout io.Writer, cfg *action.Configuration, client kubernetes.Interface,
	vals map[string]any) (*chartv2.Chart, *storageCopy, error) {
	installed, err := installedRelease(cfg, o.kube.Namespace)
	if err != nil {
		return nil, nil, err
	}
	registry, err := newRegistry()
	if err != nil {
		return nil, nil, err
	}
	chart, signature, err := source{version: o.version, directory: o.chartDirectory, registry: registry}.chart(ctx)
	if err != nil {
		return nil, nil, err
	}
	published := func() ([]string, error) {
		return fetch(registry, func() ([]string, error) { return registry.Tags(constants.ChartRepository) })
	}
	room := runtimeRoom(ctx, client, installed.Chart.Values, installed.Config, vals)
	server, manifest := o.serverChecks(ctx, cfg, client, installed, chart, cloneValues(vals))
	storage, moves := planStorage(ctx, cfg, client, installed, manifest)
	report := check.NewReport(slices.Concat(
		[]check.Result{signature, step(installed.Chart.Metadata.Version, chart.Metadata.Version, published)},
		room,
		server,
		moves,
		[]check.Result{warnOnly(check.RecoveryRequest(ctx, client, o.kube.Namespace)), warnOnly(enforcePlans(ctx, client, o.kube.Namespace))}))
	report.Print(stdout)
	return chart, storage, report.Err()
}

// A release whose switch is on, stored or from its chart's default, runs Ollama, whose requests the free capacity has
// left out.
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

func cloneValues(vals map[string]any) map[string]any {
	clone := maps.Clone(vals)
	for key, value := range clone {
		if table, ok := value.(map[string]any); ok {
			clone[key] = cloneValues(table)
		}
	}
	return clone
}
