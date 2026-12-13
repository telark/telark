package informers

import (
	"context"
	"fmt"
	"sync/atomic"

	metadata "github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/exporter/internal/constants"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"
	k8scache "k8s.io/client-go/tools/cache"
)

var telarkConfig atomic.Pointer[Source]

func UseTelarkConfig(store k8scache.Store, synced k8scache.InformerSynced) {
	telarkConfig.Store(&Source{Store: store, Synced: synced})
}

func TelarkConfigSynced() bool {
	src := telarkConfig.Load()
	return src != nil && src.Store != nil && src.Synced != nil && src.Synced()
}

// The watch-fed copy of the TelarkConfig, so a check made on every request costs no apiserver call. It may trail a
// write, and before sync or on a miss the caller asks the apiserver.
func GetTelarkConfig() (*unstructured.Unstructured, bool) {
	if !TelarkConfigSynced() {
		return nil, false
	}
	key := fmt.Sprintf(constants.InformerKeyFormat, metadata.TelarkConfigMetadata.Namespace, constants.TelarkConfigResourceName)
	obj, exists, err := telarkConfig.Load().Store.GetByKey(key)
	if err != nil || !exists {
		return nil, false
	}
	config, ok := obj.(*unstructured.Unstructured)
	return config, ok
}

func StartTelarkConfig(ctx context.Context) {
	dyn, err := k8sclient.InitDynamicClient()
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrTelarkConfigInformerStartFailed), err))
		return
	}
	RunTelarkConfig(ctx, dyn)
}

func RunTelarkConfig(ctx context.Context, dyn dynamic.Interface) {
	runMirror(ctx, dyn, mirror{
		md:        metadata.TelarkConfigMetadata,
		install:   UseTelarkConfig,
		synced:    constants.InfTelarkConfigInformerSynced,
		notSynced: constants.WarnTelarkConfigInformerNotSynced,
	})
}
