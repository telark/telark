package authrequests

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/telark/telark/internal/api/logger"
	metadata "github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/resources/authrequest"
	"github.com/telark/telark/internal/kcore/crds/api"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/informers"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

var (
	lg          = logger.GetLogger(constants.PrefixAuthRequests)
	ErrNotFound = errors.New(string(constants.ErrAuthRequestNotFound))
	ErrPhase    = errors.New(string(constants.ErrAuthRequestPhase))
	reported    = []string{
		authrequest.PhaseWaitingForApproval, authrequest.PhaseRecovering, authrequest.PhaseLinkReady,
		authrequest.PhaseCompleted, authrequest.PhaseDenied, authrequest.PhaseCanceled, authrequest.PhaseExpired,
		authrequest.PhaseFailed,
	}
)

// The requests no run has finished, oldest first: the ones not started yet, and the ones a run left halfway. The mirror
// trails a status write, so each one is read back: a run that just ended is never handed to the next.
func Pending() ([]authrequest.AuthRequest, error) {
	items, err := list()
	if err != nil {
		return nil, err
	}
	pending := make([]authrequest.AuthRequest, constants.DefaultInitValue, len(items))
	for i := range items {
		if !unfinished(toRequest(&items[i])) {
			continue
		}
		request, err := Get(items[i].GetName())
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if unfinished(request) {
			pending = append(pending, request)
		}
	}
	slices.SortFunc(pending, func(a, b authrequest.AuthRequest) int {
		return cmp.Or(cmp.Compare(a.CreatedAt, b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return pending, nil
}

// The object as the API server holds it, never the informer's mirror.
func Get(name string) (authrequest.AuthRequest, error) {
	result := api.GetCustomResourceByName(name, metadata.AuthRequestMetadata)
	if k8serrors.IsNotFound(result.Error) {
		return authrequest.AuthRequest{}, ErrNotFound
	}
	stored, ok := result.Data.(*unstructured.Unstructured)
	if !ok {
		return authrequest.AuthRequest{}, fmt.Errorf(string(constants.ErrAuthRequestRead), name, result.Error)
	}
	return toRequest(stored), nil
}

func unfinished(request authrequest.AuthRequest) bool {
	return request.Phase == constants.EmptyString || request.Phase == authrequest.PhasePending || request.InFlight()
}

// The API server answers 200 even when it drops a field its stored CRD lacks, so the phase that came back must be
// the one written.
func SetStatus(name string, status authrequest.Status) error {
	if !slices.Contains(reported, status.Phase) {
		return ErrPhase
	}
	request, err := patchStatus(name, status)
	if err != nil {
		return err
	}
	if request.Phase != status.Phase {
		return fmt.Errorf(string(constants.ErrAuthRequestStatusPruned), name)
	}
	lg.Info(fmt.Sprintf(string(constants.InfAuthRequestStatus), name, request.Email, request.RequestedBy, status.Phase))
	return nil
}

// A reset runs once per request. The mark must come back as written, like a phase, or the reset would run unmarked.
func MarkReset(name string, at time.Time) error {
	mark := at.UTC().Format(time.RFC3339)
	request, err := patchStatus(name, map[string]any{authrequest.FieldResetAt: mark})
	if err != nil {
		return err
	}
	if request.ResetAt != mark {
		return fmt.Errorf(string(constants.ErrAuthRequestStatusPruned), name)
	}
	return nil
}

func patchStatus(name string, status any) (authrequest.AuthRequest, error) {
	result := api.PatchCustomResourceStatus(metadata.AuthRequestMetadata, name, map[string]any{constants.FieldStatus: status})
	if k8serrors.IsNotFound(result.Error) {
		return authrequest.AuthRequest{}, ErrNotFound
	}
	if result.Error != nil {
		return authrequest.AuthRequest{}, fmt.Errorf(string(constants.ErrAuthRequestStatusWrite), name, result.Error)
	}
	stored, ok := result.Data.(*unstructured.Unstructured)
	if !ok {
		return authrequest.AuthRequest{}, fmt.Errorf(string(constants.ErrAuthRequestStatusPruned), name)
	}
	return toRequest(stored), nil
}

func list() ([]unstructured.Unstructured, error) {
	if items, synced := informers.ListAuthRequests(); synced {
		return items, nil
	}
	result := api.ListCustomResources(metadata.AuthRequestMetadata)
	if result.Error != nil {
		return nil, fmt.Errorf(string(constants.ErrAuthRequestList), result.Error)
	}
	listed, ok := result.Data.(*unstructured.UnstructuredList)
	if !ok || listed == nil {
		return nil, fmt.Errorf(string(constants.ErrAuthRequestList), constants.ErrInvalidResourceTypeReturned)
	}
	return listed.Items, nil
}

func toRequest(obj *unstructured.Unstructured) authrequest.AuthRequest {
	text := func(fields ...string) string {
		value, _, _ := unstructured.NestedString(obj.Object, fields...)
		return value
	}
	reset, _, _ := unstructured.NestedBool(obj.Object, constants.SpecField, authrequest.FieldReset)
	return authrequest.AuthRequest{
		ID: obj.GetName(),
		Spec: authrequest.Spec{
			Email:        text(constants.SpecField, authrequest.FieldEmail),
			RequestedBy:  text(constants.SpecField, authrequest.FieldRequestedBy),
			RecipientKey: text(constants.SpecField, authrequest.FieldRecipientKey),
			Reset:        reset,
		},
		Status:    authrequest.Status{Phase: text(constants.FieldStatus, metadata.StatusPhase)},
		ResetAt:   text(constants.FieldStatus, authrequest.FieldResetAt),
		CreatedAt: obj.GetCreationTimestamp().UTC().Format(time.RFC3339),
	}
}
