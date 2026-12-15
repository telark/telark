package scan

import (
	"github.com/spf13/cobra"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/install"
	"github.com/telark/telark/cmd/telark/internal/kube"
)

func NewCommand(kubeFlags *kube.Flags) *cobra.Command {
	cmd := &cobra.Command{Use: constants.ScanUse, Short: constants.ScanShort, Long: constants.ScanLong}
	cmd.AddCommand(newSwitchCommand(kubeFlags, constants.ScanEnableUse, constants.ScanEnableShort, true),
		newSwitchCommand(kubeFlags, constants.ScanDisableUse, constants.ScanDisableShort, false))
	return cmd
}

func newSwitchCommand(kubeFlags *kube.Flags, use, short string, enabled bool) *cobra.Command {
	var directory string
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return install.SetImageScanner(cmd.Context(), kubeFlags, directory, enabled, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&directory, constants.FlagChartDirectory, constants.EmptyString, constants.FlagRuntimeChartDirectoryUsage)
	return cmd
}
