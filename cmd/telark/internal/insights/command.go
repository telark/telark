package insights

import (
	"github.com/spf13/cobra"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/install"
	"github.com/telark/telark/cmd/telark/internal/kube"
	"github.com/telark/telark/cmd/telark/internal/output"
)

func NewCommand(kubeFlags *kube.Flags) *cobra.Command {
	cmd := &cobra.Command{Use: constants.InsightsUse, Short: constants.InsightsShort, Long: constants.InsightsLong}
	cmd.AddCommand(newSwitchCommand(kubeFlags, constants.InsightsEnableUse, constants.InsightsEnableShort, true),
		newSwitchCommand(kubeFlags, constants.InsightsDisableUse, constants.InsightsDisableShort, false),
		newStatusCommand(kubeFlags))
	return cmd
}

func newSwitchCommand(kubeFlags *kube.Flags, use, short string, enabled bool) *cobra.Command {
	var directory, profile string
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return install.SetModelRuntime(cmd.Context(), kubeFlags, directory, profile, enabled, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&directory, constants.FlagChartDirectory, constants.EmptyString, constants.FlagRuntimeChartDirectoryUsage)
	if enabled {
		cmd.Flags().StringVar(&profile, constants.FlagProfile, constants.EmptyString, constants.FlagProfileUsage)
	}
	return cmd
}

func newStatusCommand(kubeFlags *kube.Flags) *cobra.Command {
	opts := &options{kube: kubeFlags}
	cmd := &cobra.Command{
		Use:   constants.InsightsStatusUse,
		Short: constants.InsightsStatusShort,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.status(cmd.Context(), cmd.OutOrStdout())
		},
	}
	output.AddFormatFlag(cmd, &opts.format)
	return cmd
}
