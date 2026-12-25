package startup

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	apiconstants "github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	userdata "github.com/telark/telark/internal/api/resources/user"
	globalshared "github.com/telark/telark/internal/api/shared"
	"github.com/telark/telark/internal/kcore/crds/api"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/exporter/internal/constants"
	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
	sessionutils "github.com/telark/telark/services/exporter/internal/utils/auth/session"
	userutils "github.com/telark/telark/services/exporter/internal/utils/resources/user"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
	"golang.org/x/crypto/bcrypt"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	k8smetav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var secretGVR = schema.GroupVersionResource{Version: constants.SecretVersion, Resource: constants.SecretResource}

// Single-admin mode: the credential exists before the server listens, only admin's
// sessions survive a switch from RBAC mode, and the admin user is seeded.
func PrepareSingleAdmin() error {
	credential, initial, err := envmanager.AdminSecretNames()
	if err != nil {
		return err
	}
	if err := ensureAdminCredential(credential, initial); err != nil {
		return err
	}
	if err := sweepOtherSessions(); err != nil {
		return fmt.Errorf(string(constants.ErrAdminSessionSweepFailed), err)
	}
	if err := seedAdminUser(); err != nil {
		return fmt.Errorf(string(constants.ErrAdminSeedFailed), err)
	}
	return nil
}

// RBAC mode has no password superuser: admin and its sessions go before anything else starts.
func RemoveSingleAdmin() error {
	err := sessionutils.PurgeSessionsForUser(constants.AdminUserName)
	if err == nil {
		result := api.DeleteCustomResourceByName(constants.AdminUserName, v1alpha1.UserMetadata)
		if !k8serrors.IsNotFound(result.Error) {
			err = resultError(result.Status, result.Error)
		}
	}
	if err != nil {
		return fmt.Errorf(string(constants.ErrAdminRemovalFailed), err)
	}
	return nil
}

// An existing hash is never touched; the Update's resourceVersion makes a second replica lose
// the race, and only the winner publishes the password.
func ensureAdminCredential(credential, initial string) error {
	client, err := k8sclient.InitDynamicClient()
	if err != nil {
		return fmt.Errorf(string(constants.ErrAdminCredentialClient), err)
	}
	secrets := client.Resource(secretGVR).Namespace(globalshared.ReleaseNamespace())
	ctx, cancel := context.WithTimeout(context.Background(), constants.AdminCredentialTimeout)
	defer cancel()

	secret, err := secrets.Get(ctx, credential, k8smetav1.GetOptions{})
	if err != nil {
		return fmt.Errorf(string(constants.ErrAdminCredentialRead), credential, err)
	}
	if hasHash(secret) {
		return nil
	}

	password := rand.Text()
	// The only failures are a cost out of range or a password over 72 bytes; rand.Text gives 26.
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	encoded := base64.StdEncoding.EncodeToString(hash)
	if err := unstructured.SetNestedField(secret.Object, encoded, constants.SecretDataField, constants.AdminPasswordHashKey); err != nil {
		return fmt.Errorf(string(constants.ErrAdminCredentialWrite), credential, err)
	}
	won, err := secrets.Update(ctx, secret, k8smetav1.UpdateOptions{})
	if k8serrors.IsConflict(err) {
		return confirmRaceLost(ctx, secrets, credential, err)
	}
	if err != nil {
		return fmt.Errorf(string(constants.ErrAdminCredentialWrite), credential, err)
	}

	if err := publishInitialPassword(ctx, secrets, initial, password); err != nil {
		// The publish may have spent ctx's deadline; the clear must still reach the API server.
		clearCtx, clearCancel := context.WithTimeout(context.Background(), constants.AdminCredentialTimeout)
		defer clearCancel()
		unstructured.RemoveNestedField(won.Object, constants.SecretDataField, constants.AdminPasswordHashKey)
		_, clearErr := secrets.Update(clearCtx, won, k8smetav1.UpdateOptions{})
		return fmt.Errorf(string(constants.ErrInitialAdminSecretWrite), initial, errors.Join(err, clearErr))
	}
	lg.Info(fmt.Sprintf(string(constants.InfAdminCredentialGenerated), initial))
	return nil
}

func confirmRaceLost(ctx context.Context, secrets dynamic.ResourceInterface, credential string, conflict error) error {
	secret, err := secrets.Get(ctx, credential, k8smetav1.GetOptions{})
	if err != nil {
		return fmt.Errorf(string(constants.ErrAdminCredentialRead), credential, err)
	}
	if hasHash(secret) {
		return nil
	}
	return fmt.Errorf(string(constants.ErrAdminCredentialRaceLost), credential, conflict)
}

func hasHash(secret *unstructured.Unstructured) bool {
	hash, _, _ := unstructured.NestedString(secret.Object, constants.SecretDataField, constants.AdminPasswordHashKey)
	return hash != constants.EmptyString
}

// The chart renders the Secret empty: the exporter may only update it, so it can never create a token Secret.
func publishInitialPassword(ctx context.Context, secrets dynamic.ResourceInterface, name, password string) error {
	return writeInitialData(ctx, secrets, name, map[string]any{
		constants.InitialAdminPasswordKey: base64.StdEncoding.EncodeToString([]byte(password)),
	})
}

func writeInitialData(ctx context.Context, secrets dynamic.ResourceInterface, name string, data map[string]any) error {
	secret, err := secrets.Get(ctx, name, k8smetav1.GetOptions{})
	if err != nil {
		return err
	}
	secret.Object[constants.SecretDataField] = data
	_, err = secrets.Update(ctx, secret, k8smetav1.UpdateOptions{})
	return err
}

var (
	ErrAdminPasswordWrong  = errors.New(string(constants.ErrAdminPasswordWrong))
	ErrAdminPasswordLength = errors.New(string(constants.ErrAdminPasswordLength))
	// One verification at a time bounds the bcrypt load a guessing caller can put on the exporter.
	passwordLock sync.Mutex
)

func VerifyAdminPassword(password string) error {
	passwordLock.Lock()
	defer passwordLock.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), constants.AdminCredentialTimeout)
	defer cancel()
	_, _, _, err := verifiedCredential(ctx, password)
	return err
}

// A new password ends every admin session and the published initial password.
func ChangeAdminPassword(current, next string) error {
	if len(next) < constants.AdminPasswordMinBytes || len(next) > constants.AdminPasswordMaxBytes {
		return ErrAdminPasswordLength
	}
	passwordLock.Lock()
	defer passwordLock.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), constants.AdminCredentialTimeout)
	defer cancel()
	secrets, secret, initial, err := verifiedCredential(ctx, current)
	if err != nil {
		return err
	}
	// The length is checked above, so bcrypt can't refuse it.
	hash, _ := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	// The verified hash proves data is a map, the only shape SetNestedField accepts.
	_ = unstructured.SetNestedField(secret.Object, base64.StdEncoding.EncodeToString(hash), constants.SecretDataField, constants.AdminPasswordHashKey)
	_, err = secrets.Update(ctx, secret, k8smetav1.UpdateOptions{})
	if err == nil {
		// The new hash holds whatever else fails, so the old sessions end even when the published password stays.
		clearErr := writeInitialData(ctx, secrets, initial, map[string]any{})
		if k8serrors.IsNotFound(clearErr) {
			clearErr = nil
		}
		err = errors.Join(clearErr, sessionutils.PurgeSessionsForUser(constants.AdminUserName))
	}
	if err != nil {
		return fmt.Errorf(string(constants.ErrAdminPasswordWrite), err)
	}
	return nil
}

// An empty, missing or undecodable hash matches no password.
func verifiedCredential(
	ctx context.Context, password string,
) (secrets dynamic.ResourceInterface, secret *unstructured.Unstructured, initial string, err error) {
	credential, initial, err := envmanager.AdminSecretNames()
	if err != nil {
		return nil, nil, constants.EmptyString, err
	}
	client, err := k8sclient.InitDynamicClient()
	if err == nil {
		secrets = client.Resource(secretGVR).Namespace(globalshared.ReleaseNamespace())
		secret, err = secrets.Get(ctx, credential, k8smetav1.GetOptions{})
	}
	if err != nil {
		return nil, nil, constants.EmptyString, fmt.Errorf(string(constants.ErrAdminPasswordRead), credential, err)
	}
	encoded, _, _ := unstructured.NestedString(secret.Object, constants.SecretDataField, constants.AdminPasswordHashKey)
	hash, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		return nil, nil, constants.EmptyString, ErrAdminPasswordWrong
	}
	return secrets, secret, initial, nil
}

func sweepOtherSessions() error {
	list, err := sharedutils.ListResources(v1alpha1.SessionMetadata, constants.ErrSessionListFormatInvalid)
	if err != nil {
		return err
	}
	var users []string
	for i := range list.Items {
		session, err := sessionutils.UnstructuredToSession(&list.Items[i])
		if err != nil {
			return err
		}
		if session.UserID != constants.AdminUserName && !slices.Contains(users, session.UserID) {
			users = append(users, session.UserID)
		}
	}
	errs := make([]error, constants.DefaultInitValue, len(users))
	for _, user := range users {
		errs = append(errs, sessionutils.PurgeSessionsForUser(user))
	}
	return errors.Join(errs...)
}

func seedAdminUser() error {
	admin := apiconstants.RoleIDAdmin
	spec, err := sharedutils.StructToSpecMap(userdata.User{
		ID:           constants.AdminUserName,
		Username:     constants.AdminUserName,
		Fullname:     constants.AdminFullName,
		Email:        constants.AdminEmail,
		RoleRefs:     []*string{&admin},
		CreationDate: time.Now().UTC().Format(time.RFC3339),
		Status:       userdata.UserStatus{Phase: string(userdata.AccountPhaseActive)},
	})
	if err != nil {
		return err
	}
	md := v1alpha1.UserMetadata
	result := api.CreateCustomResourceWithStatus(sharedutils.ConvertToCRDTemplate(md, constants.AdminUserName, spec), md)
	if result.Status != http.StatusConflict {
		return resultError(result.Status, result.Error)
	}
	// A stored admin with more roles or a linked login would sign in with more than the password grants.
	return verifyStoredAdmin()
}

func verifyStoredAdmin() error {
	result := api.GetCustomResourceByName(constants.AdminUserName, v1alpha1.UserMetadata)
	if result.Error != nil {
		return result.Error
	}
	item, ok := result.Data.(*unstructured.Unstructured)
	if !ok {
		return errors.New(string(constants.ErrInvalidResourceTypeReturned))
	}
	stored, err := userutils.ExtractUserFromUnstructured(item)
	if err != nil {
		return err
	}
	adminOnly := stored != nil && slices.EqualFunc(stored.RoleRefs, []string{apiconstants.RoleIDAdmin}, func(ref *string, id string) bool {
		return ref != nil && *ref == id
	})
	notPlain := fmt.Errorf(string(constants.ErrAdminUserNotPlain), constants.AdminUserName, apiconstants.RoleIDAdmin)
	if !adminOnly || stored.Bootstrap || len(stored.Identities) > constants.DefaultInitValue || len(stored.GroupRefs) > constants.DefaultInitValue {
		return notPlain
	}
	switch stored.Status.Phase {
	case string(userdata.AccountPhaseActive):
		return nil
	case constants.EmptyString:
		// A record stored without its status has no phase: give it the one the seed writes.
		return activateStoredAdmin()
	default:
		return notPlain
	}
}

func activateStoredAdmin() error {
	result := api.PatchCustomResource(v1alpha1.UserMetadata, constants.AdminUserName, map[string]any{constants.SpecField: map[string]any{
		constants.FieldStatus: map[string]any{constants.FieldPhase: string(userdata.AccountPhaseActive)},
	}})
	return resultError(result.Status, result.Error)
}
