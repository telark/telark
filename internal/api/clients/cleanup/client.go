package cleanup

import (
	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/internal/api/constants"
	eps "github.com/telark/telark/internal/api/endpoints/cleanup"
	"github.com/telark/telark/internal/api/resources/finalizers"
	"github.com/telark/telark/internal/api/response"
)

type Finalizers struct {
	client       *shared.Client
	resourceType string
}

func NewFinalizers(client *shared.Client, resourceType string) Finalizers {
	return Finalizers{client: client, resourceType: resourceType}
}

func (f Finalizers) AddFinalizer(id, name string) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(f.byID(id), base.Update, eps.AddFinalizer, finalizerPayload(name), nil)
}

func (f Finalizers) RemoveFinalizer(id, name string) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(f.byID(id), base.Delete, eps.RemoveFinalizer, finalizerPayload(name), nil)
}

func (f Finalizers) GetCleanupViewByID(id string) (*finalizers.CleanupView, error) {
	return shared.GetTyped[finalizers.CleanupView](f.byID(id), eps.GetCleanupViewByID)
}

func (f Finalizers) ListCleanupViews() ([]*finalizers.CleanupView, error) {
	return shared.GetListTyped[*finalizers.CleanupView](
		f.client.WithParams(map[string]string{constants.TypeParam: f.resourceType}), eps.ListCleanupViews,
	)
}

func (f Finalizers) byID(id string) *shared.Client {
	return f.client.WithParams(map[string]string{constants.TypeParam: f.resourceType, constants.IDParam: id})
}

func finalizerPayload(name string) map[string]any {
	return map[string]any{constants.FieldFinalizerName: name}
}
