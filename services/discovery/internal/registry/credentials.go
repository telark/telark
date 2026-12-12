package registry

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/constants"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// credentials reads the referenced Secret in place, on every cycle: nothing of it is kept between cycles, written
// anywhere or logged. The access state says only whether the read worked.
func (r *Reader) credentials(ctx context.Context, ref *telarkconfig.SecretRef) (map[string]credential, imagedata.RegistryAccess) {
	if ref == nil {
		return nil, imagedata.RegistryAccess{State: imagedata.AccessUnset}
	}
	access := imagedata.RegistryAccess{State: imagedata.AccessError, Namespace: ref.Namespace, Name: ref.Name}
	ctx, cancel := context.WithTimeout(ctx, constants.RegistrySecretTimeout)
	defer cancel()
	secret, err := r.settings.Kube.CoreV1().Secrets(ref.Namespace).Get(ctx, ref.Name, metav1.GetOptions{})
	var creds map[string]credential
	switch {
	case apierrors.IsForbidden(err):
		access.State = imagedata.AccessNotGranted
	case apierrors.IsNotFound(err):
		access.State = imagedata.AccessNotFound
	case err != nil:
	default:
		access.State = imagedata.AccessInvalid
		if found, ok := dockerCredentials(secret); ok {
			creds, access.State = found, imagedata.AccessGranted
		}
	}
	return creds, access
}

// Only a kubernetes.io/dockerconfigjson Secret is parsed: a reference to any other kind reads as invalid.
func dockerCredentials(secret *corev1.Secret) (map[string]credential, bool) {
	raw := secret.Data[corev1.DockerConfigJsonKey]
	if secret.Type != corev1.SecretTypeDockerConfigJson || len(raw) > constants.RegistryMaxSecretBytes {
		return nil, false
	}
	var cfg dockerConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, false
	}
	creds := make(map[string]credential, len(cfg.Auths))
	for server, auth := range cfg.Auths {
		username, password := auth.Username, auth.Password
		if username == constants.EmptyString {
			decoded, _ := base64.StdEncoding.DecodeString(auth.Auth)
			username, password, _ = strings.Cut(string(decoded), constants.RegistryCredentialSeparator)
		}
		if username != constants.EmptyString && password != constants.EmptyString {
			creds[serverHost(server)] = credential{username: username, password: password}
		}
	}
	return creds, true
}

// serverHost turns a docker config key (`https://index.docker.io/v1/`, `ghcr.io`) into the host a repository starts with.
func serverHost(server string) string {
	if _, after, found := strings.Cut(server, constants.RegistryURLSchemeSeparator); found {
		server = after
	}
	host, _, _ := strings.Cut(server, constants.RegistryPathSeparator)
	if host == constants.RegistryDockerHubIndex || host == constants.RegistryDockerHubAPI {
		return constants.RegistryDockerHub
	}
	return host
}
