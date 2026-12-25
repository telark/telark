package kube

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/spf13/cobra"
	"github.com/telark/telark/cmd/telark/internal/constants"
	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

var (
	errNoCluster             = errors.New(constants.ErrNoCluster)
	kyvernoLegacyKindWarning = regexp.MustCompile(constants.KyvernoLegacyKindWarning)
)

func AddFlags(cmd *cobra.Command) *Flags {
	// kubectl's form: one "Warning: <text>" line on stderr per distinct warning, never client-go's klog line.
	f := &Flags{warnings: warningFilter{rest.NewWarningWriter(cmd.ErrOrStderr(), rest.WarningWriterOptions{Deduplicate: true})}}
	flags := cmd.PersistentFlags()
	flags.StringVar(&f.kubeconfig, constants.FlagKubeconfig, constants.EmptyString, constants.FlagKubeconfigUsage)
	flags.StringVar(&f.kubeContext, constants.FlagContext, constants.EmptyString, constants.FlagContextUsage)
	flags.StringVarP(&f.Namespace, constants.FlagNamespace, constants.FlagNamespaceShort, constants.DefaultNamespace, constants.FlagNamespaceUsage)
	_ = cmd.RegisterFlagCompletionFunc(constants.FlagContext, f.completeContexts)
	return f
}

// The bundled Kyverno chart lists its own legacy kinds each time it renders, and nobody running telark can act on that.
func (w warningFilter) HandleWarningHeader(code int, agent, text string) {
	if kyvernoLegacyKindWarning.MatchString(text) {
		return
	}
	w.WarningHandler.HandleWarningHeader(code, agent, text)
}

func (f *Flags) Clientset() (kubernetes.Interface, error) {
	config, err := f.RESTConfig()
	if err != nil {
		return nil, err
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// AuthRequests are created and watched as custom objects, which only the dynamic client decodes.
func (f *Flags) Dynamic() (dynamic.Interface, error) {
	config, err := f.RESTConfig()
	if err != nil {
		return nil, err
	}
	return dynamic.NewForConfig(config)
}

func Username(ctx context.Context, core kubernetes.Interface) (string, error) {
	review, err := core.AuthenticationV1().SelfSubjectReviews().Create(ctx, &authenticationv1.SelfSubjectReview{}, metav1.CreateOptions{})
	if err != nil {
		return constants.EmptyString, fmt.Errorf(constants.ErrWhoAmI, err)
	}
	return review.Status.UserInfo.Username, nil
}

// client-go's own message points at KUBERNETES_MASTER, which this CLI never reads.
func (f *Flags) RESTConfig() (*rest.Config, error) {
	config, err := f.clientConfig().ClientConfig()
	if clientcmd.IsEmptyConfig(err) {
		return nil, errNoCluster
	}
	if err != nil {
		return nil, err
	}
	return f.tune(config), nil
}

// Helm's SDK reads the cluster through cli-runtime, so it gets the same three flags.
func (f *Flags) RESTClientGetter() genericclioptions.RESTClientGetter {
	getter := genericclioptions.NewConfigFlags(true)
	getter.KubeConfig, getter.Context, getter.Namespace = &f.kubeconfig, &f.kubeContext, &f.Namespace
	getter.WrapConfigFn = f.tune
	return getter
}

// client-go's default of 5 requests a second would throttle check --pre's one access review per kind. Warnings print
// once each as kubectl's "Warning:" lines, never as klog's.
func (f *Flags) tune(config *rest.Config) *rest.Config {
	config.QPS, config.Burst = constants.ClientQPS, constants.ClientBurst
	config.WarningHandler = f.warnings
	return config
}

func (f *Flags) clientConfig() clientcmd.ClientConfig {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	rules.ExplicitPath = f.kubeconfig
	overrides := &clientcmd.ConfigOverrides{CurrentContext: f.kubeContext}
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides)
}

func (f *Flags) completeContexts(_ *cobra.Command, _ []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
	raw, err := f.clientConfig().RawConfig()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	return slices.Sorted(maps.Keys(raw.Contexts)), cobra.ShellCompDirectiveNoFileComp
}
