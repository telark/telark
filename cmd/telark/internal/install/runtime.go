package install

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/Masterminds/semver/v3"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/kube"
	chartutil "helm.sh/helm/v4/pkg/chart/v2/util"
)

// The upgrade targets the installed version, so the runtime's switch is the only change it brings.
func SetModelRuntime(ctx context.Context, kubeFlags *kube.Flags, directory string, enabled bool, stdout, stderr io.Writer) error {
	installed, err := installedRelease(configuration(kubeFlags), kubeFlags.Namespace)
	if err != nil {
		return err
	}
	version := installed.Chart.Metadata.Version
	// An installed chart is a release, whose version says which key it reads: before 0.2.0, only app.ollama.enabled.
	if semver.MustParse(version).LessThan(semver.MustParse(constants.RuntimeKeySince)) {
		return fmt.Errorf(constants.ErrRuntimeTooOld, version)
	}
	if err := checkoutOf(directory, version); err != nil {
		return err
	}
	// A release that already stores the switch on runs Ollama, whose requests the free capacity has left out.
	addsRuntime := enabled && !holds(installed.Config, true, constants.KeyOllama, constants.KeyEnabled)
	opts := &upgradeOptions{kube: kubeFlags, version: version, chartDirectory: directory, addsRuntime: addsRuntime}
	opts.values.Values = []string{fmt.Sprintf(constants.ValueRuntime, enabled)}
	// The chart reads the pre-0.2.0 key first, so one the release still stores would hide the switch.
	if valueAt(installed.Config, constants.KeyApp, constants.KeyOllama, constants.KeyEnabled) != nil {
		opts.values.Values = append(opts.values.Values, constants.ValueOldRuntime)
	}
	if _, err := fmt.Fprintf(stdout, constants.MsgRuntimeSwitch, enabled, version); err != nil {
		return err
	}
	return opts.run(ctx, stdout, stderr)
}

// A checkout of another version would upgrade the release, not only switch the runtime.
func checkoutOf(directory, version string) error {
	if directory == constants.EmptyString {
		return nil
	}
	chart, err := chartutil.LoadChartfile(filepath.Join(directory, chartutil.ChartfileName))
	if err != nil {
		return fmt.Errorf(constants.ErrLoadChart, directory, err)
	}
	if chart.Version != version {
		return fmt.Errorf(constants.ErrRuntimeCheckout, directory, chart.Version, version)
	}
	return nil
}
