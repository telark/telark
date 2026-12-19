package cleanup

import (
	metadata "github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/services/exporter/internal/constants"
)

type resourceTarget struct {
	Metadata  metadata.Metadata
	RefKeys   []string
	CacheType string
}

var registry = map[string]resourceTarget{
	metadata.PluralUsers: {
		Metadata:  metadata.UserMetadata,
		RefKeys:   []string{constants.FieldRoleRefs, constants.FieldGroupRefs},
		CacheType: constants.ResourceUser,
	},
	metadata.PluralGroups: {
		Metadata:  metadata.GroupMetadata,
		RefKeys:   []string{constants.FieldUserRefs, constants.FieldRoleRefs},
		CacheType: constants.ResourceGroup,
	},
	metadata.PluralAccessRoles: {
		Metadata:  metadata.AccessRoleMetadata,
		RefKeys:   nil,
		CacheType: constants.ResourceRole,
	},
}

func lookupTarget(resourceType string) (resourceTarget, bool) {
	target, ok := registry[resourceType]
	return target, ok
}
