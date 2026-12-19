package cleanup

import (
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/services/auth/internal/constants"
)

type refSpec struct {
	ResourceType string
	ArrayField   string
}

var targetRefs = map[string][]refSpec{
	v1alpha1.PluralUsers: {
		{ResourceType: v1alpha1.PluralGroups, ArrayField: constants.SpecFieldUserRefs},
	},
	v1alpha1.PluralGroups: {
		{ResourceType: v1alpha1.PluralUsers, ArrayField: constants.SpecFieldGroupRefs},
	},
	v1alpha1.PluralAccessRoles: {
		{ResourceType: v1alpha1.PluralUsers, ArrayField: constants.SpecFieldRoleRefs},
		{ResourceType: v1alpha1.PluralGroups, ArrayField: constants.SpecFieldRoleRefs},
	},
}

var targetPurges = map[string]PurgeFn{
	v1alpha1.PluralUsers: purgeUser,
}

var targetLastPurges = map[string]PurgeFn{
	v1alpha1.PluralUsers: purgeUserNotifications,
}

func DefaultTargets() map[string]Target {
	out := make(map[string]Target, len(targetRefs))
	for _, resourceType := range RegisteredResourceTypes() {
		out[resourceType] = buildTarget(resourceType)
	}
	return out
}

func buildTarget(resourceType string) Target {
	ops, _ := GetResourceOps(resourceType)
	refs := targetRefs[resourceType]
	backRefs := make([]BackRef, constants.DefaultInitValue, len(refs))
	for _, r := range refs {
		refOps, ok := GetResourceOps(r.ResourceType)
		if !ok {
			continue
		}
		backRefs = append(backRefs, BackRef{
			ResourceType: r.ResourceType,
			ArrayField:   r.ArrayField,
			List:         refOps.List,
			Patch:        refOps.Patch,
		})
	}
	return Target{
		ResourceType:    resourceType,
		Finalizer:       ops.Finalizer,
		Purge:           targetPurges[resourceType],
		BackRefs:        backRefs,
		RemoveFinalizer: ops.RemoveFinalizer,
		PurgeLast:       targetLastPurges[resourceType],
	}
}
