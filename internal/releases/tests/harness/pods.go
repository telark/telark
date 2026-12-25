package harness

import (
	"os"
	"path/filepath"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (e *Env) variables(deployment string) map[string]string {
	e.t.Helper()
	pod := e.pods[deployment]
	if pod == nil {
		e.t.Fatalf("the chart renders no Deployment %s", deployment)
	}
	env := map[string]string{}
	for _, from := range pod.Containers[none].EnvFrom {
		for key, value := range e.files[from.ConfigMapRef.Name] {
			env[key] = value
		}
	}
	for _, v := range pod.Containers[none].Env {
		switch from := v.ValueFrom; {
		case from == nil:
			env[v.Name] = v.Value
		case from.SecretKeyRef != nil:
			env[v.Name] = e.files[from.SecretKeyRef.Name][from.SecretKeyRef.Key]
		case from.FieldRef != nil && from.FieldRef.FieldPath == "metadata.namespace":
			env[v.Name] = Namespace
		default:
			// The pod's address, which nothing here asks for.
		}
	}
	return env
}

// secrets are the Secrets a pod mounts, by folder.
func (e *Env) secrets(deployment string) map[string]string {
	pod, out := e.pods[deployment], map[string]string{}
	for _, mount := range pod.Containers[none].VolumeMounts {
		for _, v := range pod.Volumes {
			if v.Name == mount.Name && v.Secret != nil {
				out[mount.MountPath] = v.Secret.SecretName
			}
		}
	}
	return out
}

func (e *Env) mountedSecret(dir string) string {
	e.t.Helper()
	name := e.secrets(discoveryService)[dir]
	if name == "" {
		e.t.Fatalf("the chart mounts no Secret at %s", dir)
	}
	return name
}

// SetSecret writes the Secret, or deletes it without data, and then the files of the pods, for which a kubelet needs up to
// about a minute and a half more.
func (e *Env) SetSecret(t testing.TB, name string, data map[string]string) {
	t.Helper()
	client := e.Kube.CoreV1().Secrets(Namespace)
	err := client.Delete(t.Context(), name, metav1.DeleteOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		t.Fatal(err)
	}
	if data != nil {
		secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name}, StringData: data}
		must(client.Create(t.Context(), secret, metav1.CreateOptions{}))(t)
	}
	e.sync(t, name)
}

// sync brings the mounted files up to date, as a kubelet does. All of the chart's key volumes are optional, so a Secret that
// is gone leaves an empty folder. There are no links like a kubelet's: after a swap, Docker Desktop answers with an error
// no node gives.
func (e *Env) sync(t testing.TB, name string) string {
	t.Helper()
	secret, err := e.Kube.CoreV1().Secrets(Namespace).Get(t.Context(), name, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		t.Fatal(err)
	}
	dir, next := e.mkdir(filepath.Join("mounts", name)), filepath.Join(e.mkdir("mounts"), "next")
	for key, value := range secret.Data {
		check(t, os.WriteFile(next, value, private))
		check(t, os.Rename(next, filepath.Join(dir, key)))
	}
	for _, entry := range must(os.ReadDir(dir))(t) {
		if _, kept := secret.Data[entry.Name()]; !kept {
			check(t, os.Remove(filepath.Join(dir, entry.Name())))
		}
	}
	return dir
}

func check(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
