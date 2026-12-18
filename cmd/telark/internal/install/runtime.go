package install

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/kube"
	chartutil "helm.sh/helm/v4/pkg/chart/v2/util"
)

var runtimeProfiles = map[string]string{
	constants.ProfileTiny: constants.ValuesProfileTiny,
	constants.ProfileCPU4: constants.ValuesProfileCPU4,
	constants.ProfileCPU8: constants.ValuesProfileCPU8,
	constants.ProfileGPU:  constants.ValuesProfileGPU,
}

// The upgrade targets the installed version, so the runtime's switch, and the profile passed with it, are the only
// changes it brings.
func SetModelRuntime(ctx context.Context, kubeFlags *kube.Flags, directory, profile string, enabled bool, stdout, stderr io.Writer) error {
	sized, known := runtimeProfiles[profile]
	if profile != constants.EmptyString && !known {
		return fmt.Errorf(constants.ErrRuntimeProfile, profile)
	}
	installed, err := installedRelease(configuration(kubeFlags), kubeFlags.Namespace)
	if err != nil {
		return err
	}
	version := installed.Chart.Metadata.Version
	if err := checkoutOf(directory, version); err != nil {
		return err
	}
	opts := &upgradeOptions{kube: kubeFlags, version: version, chartDirectory: directory}
	opts.values.Values = []string{fmt.Sprintf(constants.ValueRuntime, enabled)}
	message := fmt.Sprintf(constants.MsgRuntimeSwitch, enabled, version)
	if known {
		opts.values.Values = append(opts.values.Values, sized)
		message = fmt.Sprintf(constants.MsgRuntimeProfile, profile, version)
	}
	return opts.announce(ctx, message, stdout, stderr)
}

// A checkout of another version would upgrade the release, not only set the switch.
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
