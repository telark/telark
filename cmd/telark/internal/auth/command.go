package auth

import (
	"github.com/spf13/cobra"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/kube"
	"github.com/telark/telark/cmd/telark/internal/output"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

func NewCommand(kubeFlags *kube.Flags) *cobra.Command {
	cmd := &cobra.Command{Use: constants.AuthUse, Short: constants.AuthShort, Long: constants.AuthLong}
	cmd.AddCommand(
		newRequestCommand(&options{kube: kubeFlags}, constants.EnrollUse, constants.EnrollShort, constants.EnrollLong),
		newRequestCommand(&options{kube: kubeFlags, reset: true}, constants.ResetUse, constants.ResetShort, constants.ResetLong),
		newStatusCommand(kubeFlags),
	)
	return cmd
}

// enroll and reset create the same object and follow it the same way: a reset only adds spec.reset.
func newRequestCommand(opts *options, use, short, long string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.enroll(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&opts.email, constants.FlagEmail, constants.EmptyString, constants.FlagEmailUsage)
	_ = cmd.MarkFlagRequired(constants.FlagEmail)
	if opts.reset {
		cmd.Flags().BoolVarP(&opts.yes, constants.FlagYes, constants.FlagYesShort, false, constants.FlagYesUsage)
	}
	return cmd
}

func newStatusCommand(kubeFlags *kube.Flags) *cobra.Command {
	opts := &options{kube: kubeFlags}
	cmd := &cobra.Command{
		Use:   constants.AuthStatusUse,
		Short: constants.AuthStatusShort,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return opts.status(cmd.Context(), cmd.OutOrStdout())
		},
	}
	output.AddFormatFlag(cmd, &opts.format)
	return cmd
}

func (o *options) clients() (kubernetes.Interface, dynamic.Interface, error) {
	objects, err := o.kube.Dynamic()
	if err != nil {
		return nil, nil, err
	}
	core, err := o.kube.Clientset()
	return core, objects, err
}
