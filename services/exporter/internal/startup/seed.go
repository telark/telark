package startup

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	categorydata "github.com/telark/telark/internal/api/classification/category"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	roledata "github.com/telark/telark/internal/api/resources/role"
	"github.com/telark/telark/internal/api/resources/telarkconfig"
	"github.com/telark/telark/internal/kcore/crds/api"
	"github.com/telark/telark/services/exporter/internal/constants"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

var lg = logger.GetLogger(constants.PrefixStartup)

// The built-in definitions are the permission model, so they are reconciled on every
// boot rather than created once: an edit made straight against the API is undone at
// the next restart.
func SeedBuiltins() {
	lg.Info(string(constants.InfSeedStarting))
	seedRoles()
	seedCategories()
}

// Only the API server's NotFound means the kind is not served, so no plan exists; any other failure stops the start.
func RefuseLivePlans() error {
	list, err := sharedutils.ListResources(v1alpha1.ProtectionPlanMetadata, constants.ErrInvalidListOrEmptyItems)
	if k8serrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf(string(constants.ErrLivePlansCheckFailed), err)
	}
	var live []string
	for i := range list.Items {
		phase, _, _ := unstructured.NestedString(list.Items[i].Object, constants.FieldStatus, constants.FieldPhase)
		if slices.Contains(constants.LivePlanPhases, phase) {
			live = append(live, fmt.Sprintf(constants.LivePlanFormat, list.Items[i].GetName(), phase))
		}
	}
	if len(live) == constants.DefaultInitValue {
		return nil
	}
	return fmt.Errorf(string(constants.ErrLivePlansWithPlansOff), strings.Join(live, constants.ListSeparator))
}

func seedRoles() {
	for _, builtin := range roledata.BuiltinRoles {
		spec, err := sharedutils.StructToSpecMap(builtin)
		if err != nil {
			lg.Error(fmt.Sprintf(string(constants.ErrSeedSpecEncodeFailed), builtin.ID, err))
			continue
		}

		if err := upsert(v1alpha1.AccessRoleMetadata, builtin.ID, spec); err != nil {
			lg.Error(fmt.Sprintf(string(constants.ErrSeedRoleFailed), builtin.ID, err))
			continue
		}
	}
}

// Built-ins and user-created categories share one resource, so the built-ins are
// restored in place and everything else is carried across untouched.
func seedCategories() {
	md := v1alpha1.CategoryMetadata

	existing, err := currentCategories(md)
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrSeedCategoriesFailed), err))
		return
	}

	spec, err := sharedutils.StructToSpecMap(categorydata.CategorySpec{
		Categories: categorydata.WithBuiltins(existing),
	})
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrSeedCategoriesFailed), err))
		return
	}

	if err := upsert(md, constants.CategoriesCRDName, spec); err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrSeedCategoriesFailed), err))
		return
	}
	lg.Info(fmt.Sprintf(string(constants.InfSeedCategoriesMerged), len(categorydata.BuiltinCategories)))
}

func currentCategories(md v1alpha1.Metadata) ([]categorydata.Category, error) {
	exists, err := api.CheckCustomResourceExistsByName(constants.CategoriesCRDName, md)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}

	result := api.GetCustomResourceByName(constants.CategoriesCRDName, md)
	if result.Error != nil {
		return nil, result.Error
	}
	resource, ok := result.Data.(*unstructured.Unstructured)
	if !ok || resource == nil {
		return nil, nil
	}

	current, err := sharedutils.UnstructuredToStruct[categorydata.CategorySpec](
		resource,
		constants.ErrCategoriesSpecNotFound,
		constants.ErrCategoriesSpecInvalid,
		constants.ErrFailedToUnmarshalCategory,
	)
	if err != nil {
		return nil, err
	}
	return current.Categories, nil
}

// Created once and never reconciled: cluster version, AI settings, display
// preferences and the identity provider are all written after creation, and
// rewriting the defaults would discard them.
func SeedTelarkConfig() {
	md := v1alpha1.TelarkConfigMetadata

	exists, err := api.CheckCustomResourceExistsByName(v1alpha1.TelarkConfigSingleton, md)
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrSeedExistsCheckFailed), v1alpha1.TelarkConfigSingleton, err))
		return
	}
	if exists {
		lg.Info(string(constants.InfSeedTelarkConfigKept))
		return
	}

	spec, err := sharedutils.StructToSpecMap(telarkconfig.DefaultTelarkConfig())
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrSeedTelarkConfigFail), err))
		return
	}

	if err := create(md, v1alpha1.TelarkConfigSingleton, spec); err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrSeedTelarkConfigFail), err))
		return
	}
	lg.Info(string(constants.InfSeedTelarkConfigOK))
}

func upsert(md v1alpha1.Metadata, name string, spec map[string]any) error {
	exists, err := api.CheckCustomResourceExistsByName(name, md)
	if err != nil {
		return fmt.Errorf(string(constants.ErrSeedExistsCheckFailed), name, err)
	}
	if !exists {
		return create(md, name, spec)
	}

	result := sharedutils.PatchCustomResource(md, name, map[string]any{constants.SpecField: spec})
	return resultError(result.Status, result.Error)
}

func create(md v1alpha1.Metadata, name string, spec map[string]any) error {
	result := api.CreateCustomResourceWithStatus(sharedutils.ConvertToCRDTemplate(md, name, spec), md)
	// A concurrent replica winning the create is the expected outcome, not a failure.
	if result.Status == http.StatusConflict {
		return nil
	}
	return resultError(result.Status, result.Error)
}

func resultError(status int, err error) error {
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return errors.New(http.StatusText(status))
	}
	return nil
}
