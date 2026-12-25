package cleanup

import (
	"context"
	"fmt"
	"net/http"

	"github.com/telark/telark/internal/api/resources/finalizers"

	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/response"
	authclients "github.com/telark/telark/services/auth/internal/clients"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
)

type ResourceOps struct {
	Finalizer       string
	List            ListFn
	Patch           PatchFn
	AddFinalizer    AddFinalizerFn
	RemoveFinalizer RemoveFinalizerFn
}

func GetResourceOps(resourceType string) (ResourceOps, bool) {
	ops, ok := resourceRegistry[resourceType]
	return ops, ok
}

func RegisteredResourceTypes() []string {
	return []string{
		v1alpha1.PluralUsers,
		v1alpha1.PluralGroups,
		v1alpha1.PluralAccessRoles,
	}
}

var resourceRegistry = map[string]ResourceOps{
	v1alpha1.PluralUsers: {
		Finalizer:       finalizers.UserCleanup,
		List:            listUsers,
		Patch:           patchUser,
		AddFinalizer:    addUserFinalizer,
		RemoveFinalizer: removeUserFinalizer,
	},
	v1alpha1.PluralGroups: {
		Finalizer:       finalizers.GroupCleanup,
		List:            listGroups,
		Patch:           patchGroup,
		AddFinalizer:    addGroupFinalizer,
		RemoveFinalizer: removeGroupFinalizer,
	},
	v1alpha1.PluralAccessRoles: {
		Finalizer:       finalizers.RoleCleanup,
		List:            listAccessRoles,
		Patch:           patchAccessRole,
		AddFinalizer:    addAccessRoleFinalizer,
		RemoveFinalizer: removeAccessRoleFinalizer,
	},
}

func listUsers(_ context.Context) ([]*finalizers.CleanupView, error) {
	return authclients.GetUserClient().ListCleanupViews()
}

func listGroups(_ context.Context) ([]*finalizers.CleanupView, error) {
	return authclients.GetGroupClient().ListCleanupViews()
}

func listAccessRoles(_ context.Context) ([]*finalizers.CleanupView, error) {
	return authclients.GetAccessRoleClient().ListCleanupViews()
}

func patchUser(_ context.Context, id string, body map[string]any) *response.GenericResponse {
	return authclients.GetUserClient().PatchUserByID(id, body)
}

func patchGroup(_ context.Context, id string, body map[string]any) *response.GenericResponse {
	return authclients.GetGroupClient().PatchGroupByID(id, body)
}

func patchAccessRole(_ context.Context, id string, body map[string]any) *response.GenericResponse {
	return authclients.GetAccessRoleClient().PatchAccessRoleByID(id, body)
}

func addUserFinalizer(_ context.Context, id, name string) *response.GenericResponse {
	return authclients.GetUserClient().AddFinalizer(id, name)
}

func addGroupFinalizer(_ context.Context, id, name string) *response.GenericResponse {
	return authclients.GetGroupClient().AddFinalizer(id, name)
}

func addAccessRoleFinalizer(_ context.Context, id, name string) *response.GenericResponse {
	return authclients.GetAccessRoleClient().AddFinalizer(id, name)
}

func removeUserFinalizer(_ context.Context, id, name string) *response.GenericResponse {
	return authclients.GetUserClient().RemoveFinalizer(id, name)
}

func removeGroupFinalizer(_ context.Context, id, name string) *response.GenericResponse {
	return authclients.GetGroupClient().RemoveFinalizer(id, name)
}

func removeAccessRoleFinalizer(_ context.Context, id, name string) *response.GenericResponse {
	return authclients.GetAccessRoleClient().RemoveFinalizer(id, name)
}

// A session already gone counts as purged; any other failure requeues the job.
func purgeUserSessions(userID string) error {
	client := authclients.GetSessionClient()
	refs, err := client.ListSessionRefsByUser(userID)
	if err != nil {
		return fmt.Errorf(string(constants.ErrCleanupListSessionsFailed), userID, err)
	}
	for _, ref := range refs {
		resp := client.DeleteSessionByToken(ref)
		if resp == nil || (resp.Status != http.StatusOK && resp.Status != http.StatusNotFound) {
			status := constants.DefaultInitValue
			if resp != nil {
				status = resp.Status
			}
			return fmt.Errorf(string(constants.ErrCleanupDeleteSessionFailed), userID, ref, status)
		}
	}
	return nil
}

// Passkeys go with the account; one already gone counts as purged, any other failure requeues.
func purgeUserPasskeys(userID string) error {
	client := authclients.GetPasskeyClient()
	passkeys, err := client.GetAllPasskeysByUser(userID)
	if err != nil {
		return fmt.Errorf(string(constants.ErrCleanupListPasskeysFailed), userID, err)
	}
	for _, passkey := range passkeys {
		if passkey == nil {
			continue
		}
		resp := client.DeletePasskeyByUserAndCredentialID(userID, passkey.CredentialID, true)
		if resp == nil || (resp.Status != http.StatusOK && resp.Status != http.StatusNotFound) {
			status := constants.DefaultInitValue
			if resp != nil {
				status = resp.Status
			}
			return fmt.Errorf(string(constants.ErrCleanupDeletePasskeyFailed), userID, status)
		}
	}
	return nil
}

func purgeUser(userID string) error {
	if err := purgeUserSessions(userID); err != nil {
		return err
	}
	if err := authhelper.DropInviteKeys(userID); err != nil {
		return fmt.Errorf(string(constants.ErrCleanupDropInviteFailed), userID, err)
	}
	return purgeUserPasskeys(userID)
}

func purgeUserNotifications(userID string) error {
	resp := authclients.GetNotificationsClient().Clear(context.Background(), userID)
	if resp == nil || resp.Status != http.StatusOK {
		status := constants.DefaultInitValue
		if resp != nil {
			status = resp.Status
		}
		return fmt.Errorf(string(constants.ErrCleanupClearNoticesFailed), userID, status)
	}
	return nil
}
