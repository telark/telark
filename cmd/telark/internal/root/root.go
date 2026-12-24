package root

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"github.com/telark/telark/cmd/telark/internal/audit"
	"github.com/telark/telark/cmd/telark/internal/auth"
	"github.com/telark/telark/cmd/telark/internal/check"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/insights"
	"github.com/telark/telark/cmd/telark/internal/install"
	"github.com/telark/telark/cmd/telark/internal/kube"
	"github.com/telark/telark/cmd/telark/internal/scan"
	"github.com/telark/telark/cmd/telark/internal/version"
)

func Run(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args []string) int {
	cmd := newCommand(stdin, stdout, stderr)
	cmd.SetArgs(args)
	if err := cmd.ExecuteContext(ctx); err != nil {
		_, _ = fmt.Fprintf(stderr, constants.ErrorFormat, err)
		return constants.ExitCodeFailure
	}
	return constants.ExitCodeSuccess
}

func newCommand(stdin io.Reader, stdout, stderr io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:           constants.CommandName,
		Short:         constants.RootShort,
		Long:          constants.RootLong,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetIn(stdin)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	kubeFlags := kube.AddFlags(cmd)
	cmd.AddCommand(version.NewCommand(kubeFlags), check.NewCommand(kubeFlags),
		install.NewInstallCommand(kubeFlags), install.NewUpgradeCommand(kubeFlags),
		install.NewUninstallCommand(kubeFlags), audit.NewCommand(kubeFlags), auth.NewCommand(kubeFlags), insights.NewCommand(kubeFlags),
		scan.NewCommand(kubeFlags))
	return cmd
}
