package snapshots

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/internal/api/constants"
	eps "github.com/telark/telark/internal/api/endpoints/snapshots"
	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/response"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8sjson "k8s.io/apimachinery/pkg/util/json"
)

const (
	scopeQueryParam      = "scope"
	namespaceQueryParam  = "namespace"
	generationQueryParam = "generation"
)

type Client struct {
	*shared.Client
}

type CreateSnapshotPayload struct {
	ID         string `json:"id"`
	Scope      string `json:"scope"`
	Namespace  string `json:"namespace"`
	Generation int    `json:"generation"`
	Manifest   any    `json:"manifest"`
}

type SnapshotStorageInfo struct {
	TotalPVCSpace  map[string]any `json:"totalPVCSpace"`
	ConsumedSpace  map[string]any `json:"consumedSpace"`
	AvailableSpace map[string]any `json:"availableSpace"`
	TotalSnapshots int            `json:"totalSnapshots"`
	SnapshotsPath  string         `json:"snapshotsPath"`
	SnapshotScopes []string       `json:"snapshotScopes"`
	PVCName        string         `json:"pvcName"`
	PVCNamespace   string         `json:"pvcNamespace"`
}

func NewClient() *Client {
	return &Client{
		Client: shared.New(base.Exporter),
	}
}

func (c *Client) CreateSnapshot(payload *CreateSnapshotPayload) *response.GenericResponse {
	return c.Create(eps.CreateSnapshot, payload)
}

func (c *Client) GetSnapshot(id string, scope string) (*map[string]any, error) {
	withQuery := base.Endpoint(string(eps.GetSnapshot) + constants.QuerySeparator + scopeQueryParam + "=" + url.QueryEscape(scope))
	return shared.GetTyped[map[string]any](c.ByID(id), withQuery)
}

func (c *Client) GetSnapshotManifest(
	ctx context.Context,
	snapshotID string,
	scope string,
	namespace string,
	generation string,
) ([]unstructured.Unstructured, error) {
	_ = ctx
	epWithQuery, err := appendSnapshotQuery(eps.GetSnapshotManifest, scope, namespace, generation)
	if err != nil {
		return nil, err
	}

	raw, err := shared.GetRawJSONWithHeaders[json.RawMessage](
		c.ByID(snapshotID),
		epWithQuery,
		map[string]string{"Accept": "application/json"},
	)
	if err != nil {
		return nil, err
	}

	// encoding/json yields float64 for every number; unstructured's accessors
	// only accept the int64 that k8sjson produces for whole numbers.
	var objs []map[string]any
	if err := k8sjson.Unmarshal(*raw, &objs); err != nil {
		return nil, fmt.Errorf(string(errors.ErrRestDecodeResponse), err)
	}

	out := make([]unstructured.Unstructured, constants.DefaultInitValue, len(objs))
	for _, obj := range objs {
		out = append(out, unstructured.Unstructured{Object: obj})
	}
	return out, nil
}

func (c *Client) GetSnapshotInfos() (*SnapshotStorageInfo, error) {
	return shared.GetTyped[SnapshotStorageInfo](c.Client, eps.GetSnapshotInfos)
}

func (c *Client) DeleteSnapshot(
	id string,
	scope string,
	namespace string,
	generation string,
) (*response.GenericResponse, error) {
	if generation == constants.EmptyString {
		return nil, fmt.Errorf(string(errors.ErrRestRequiredParam), generationQueryParam)
	}
	epWithQuery, err := appendSnapshotQuery(eps.DeleteSnapshot, scope, namespace, generation)
	if err != nil {
		return nil, err
	}
	return c.ByID(id).Delete(epWithQuery), nil
}

func appendSnapshotQuery(ep base.Endpoint, scope, namespace, generation string) (base.Endpoint, error) {
	q := url.Values{}
	if scope != constants.EmptyString {
		q.Set(scopeQueryParam, scope)
	}
	if namespace != constants.EmptyString {
		q.Set(namespaceQueryParam, namespace)
	}
	if generation != constants.EmptyString {
		if _, err := strconv.Atoi(generation); err != nil {
			return constants.EmptyString, fmt.Errorf("invalid generation query param: %w", err)
		}
		q.Set(generationQueryParam, generation)
	}
	if len(q) == constants.DefaultInitValue {
		return ep, nil
	}
	return shared.WithQuery(ep, q), nil
}
