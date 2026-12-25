package audit

import (
	"github.com/spf13/cobra"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/kube"
)

func NewCommand(kubeFlags *kube.Flags) *cobra.Command {
	cmd := &cobra.Command{Use: constants.AuditUse, Short: constants.AuditShort, Long: constants.AuditLong}
	cmd.AddCommand(newImportCommand(kubeFlags), newWebhookCommand(kubeFlags))
	return cmd
}

func newImportCommand(kubeFlags *kube.Flags) *cobra.Command {
	opts := &options{kube: kubeFlags}
	return &cobra.Command{
		Use:   constants.AuditImportUse,
		Short: constants.AuditImportShort,
		Long:  constants.AuditImportLong,
		Args:  cobra.ExactArgs(constants.DefaultIncrementValue),
		RunE: func(cmd *cobra.Command, args []string) error {
			return opts.importFile(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), args[constants.DefaultInitValue])
		},
	}
}

func newWebhookCommand(kubeFlags *kube.Flags) *cobra.Command {
	opts := &options{kube: kubeFlags}
	cmd := &cobra.Command{
		Use:   constants.AuditWebhookUse,
		Short: constants.AuditWebhookShort,
		Long:  constants.AuditWebhookLong,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.webhookConfig(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&opts.address, constants.FlagAddress, constants.EmptyString, constants.FlagAddressUsage)
	return cmd
}
