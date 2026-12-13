package insights

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/output"
	"github.com/telark/telark/internal/data/metadata/base"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/utils/ptr"
)

// The model's download state is known only to the analyzer, behind a Telark login the CLI doesn't use.
func (o *options) status(ctx context.Context, w io.Writer) error {
	core, err := o.kube.Clientset()
	if err != nil {
		return err
	}
	runtime, err := modelRuntime(ctx, core, o.kube.Namespace)
	if err != nil {
		return err
	}
	path := fmt.Sprintf(constants.TelarkResourcePath, base.Group, base.V1Alpha1, o.kube.Namespace, v1alpha1.PluralTelarkConfigs) +
		constants.PathSeparator + telarkconfig.TelarkConfigResourceName
	var config telarkConfigObject
	raw, err := core.Discovery().RESTClient().Get().AbsPath(path).DoRaw(ctx)
	if err == nil {
		err = json.Unmarshal(raw, &config)
	}
	if err != nil {
		return fmt.Errorf(constants.ErrReadStatus, err)
	}
	status := statusReport{Runtime: runtime, Insights: config.Spec.AI}
	if o.format != output.FormatTable {
		return output.Write(w, o.format, status)
	}
	_, err = io.WriteString(w, describe(status))
	return err
}

func modelRuntime(ctx context.Context, core kubernetes.Interface, namespace string) (runtimePods, error) {
	list, err := core.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{LabelSelector: constants.OllamaSelector})
	if err != nil {
		return runtimePods{}, fmt.Errorf(constants.ErrListRuntime, namespace, err)
	}
	runtime := runtimePods{Installed: len(list.Items) > constants.DefaultInitValue}
	for i := range list.Items {
		runtime.Pods += ptr.Deref(list.Items[i].Spec.Replicas, constants.DefaultIncrementValue)
		runtime.ReadyPods += list.Items[i].Status.ReadyReplicas
	}
	return runtime, nil
}

func describe(status statusReport) string {
	runtime := constants.MsgRuntimeOff
	if status.Runtime.Installed {
		runtime = fmt.Sprintf(constants.MsgRuntimePods, status.Runtime.ReadyPods, status.Runtime.Pods)
	}
	insights := constants.MsgInsightsOff
	if status.Insights.Enabled {
		insights = constants.MsgInsightsOn
	}
	return runtime + fmt.Sprintf(insights, status.Insights.Model)
}
