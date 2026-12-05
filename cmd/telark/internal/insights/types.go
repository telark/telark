package insights

import (
	"github.com/telark/telark/cmd/telark/internal/kube"
	"github.com/telark/telark/cmd/telark/internal/output"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
)

type options struct {
	kube   *kube.Flags
	format output.Format
}

type statusReport struct {
	Runtime  runtimePods           `json:"runtime"`
	Insights telarkconfig.AIConfig `json:"insights"`
}

type runtimePods struct {
	Installed bool  `json:"installed"`
	ReadyPods int32 `json:"readyPods"`
	Pods      int32 `json:"pods"`
}

type telarkConfigObject struct {
	Spec telarkconfig.TelarkConfig `json:"spec"`
}
