package install

import (
	"context"
	"fmt"
	"io"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/kube"
)

// SetImageScanner upgrades to the installed version, so the scanner's switch is the only change it brings.
func SetImageScanner(ctx context.Context, kubeFlags *kube.Flags, directory string, enabled bool, stdout, stderr io.Writer) error {
	installed, err := installedRelease(configuration(kubeFlags), kubeFlags.Namespace)
	if err != nil {
		return err
	}
	version := installed.Chart.Metadata.Version
	// The chart's own values say whether it ships the scanner, also for a -dev version of the first release that does.
	if valueAt(installed.Chart.Values, constants.KeyServices, constants.KeyScanner) == nil {
		return fmt.Errorf(constants.ErrScannerTooOld, version)
	}
	if err := checkoutOf(directory, version); err != nil {
		return err
	}
	opts := &upgradeOptions{kube: kubeFlags, version: version, chartDirectory: directory}
	opts.values.Values = []string{fmt.Sprintf(constants.ValueScanner, enabled)}
	return opts.announce(ctx, fmt.Sprintf(constants.MsgScannerSwitch, enabled, version), stdout, stderr)
}

func (o *upgradeOptions) announce(ctx context.Context, message string, stdout, stderr io.Writer) error {
	if _, err := io.WriteString(stdout, message); err != nil {
		return err
	}
	return o.run(ctx, stdout, stderr)
}
