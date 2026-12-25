package shared

import (
	"net/http"

	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/services/exporter/internal/exporters/generics"
	"github.com/telark/telark/services/exporter/internal/utils/concurrency"
)

func DeleteResource(w http.ResponseWriter, resourceMetadata v1alpha1.Metadata, resourceName string) {
	lock := concurrency.GetLock(resourceName)
	lock.Lock()
	defer lock.Unlock()
	generics.GenericDeleteCustomResource(w, resourceMetadata, resourceName)
}
