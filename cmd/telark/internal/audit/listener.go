package audit

import (
	"context"
	"crypto/x509"
	"fmt"
	"strings"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/internal/releases/ingest"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/util/cert"
)

func (o *options) service(ctx context.Context, core kubernetes.Interface) (*corev1.Service, error) {
	name := constants.AppName + ingest.ServiceSuffix
	service, err := core.CoreV1().Services(o.kube.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, o.unread(constants.KindService, name, constants.HintAuditService, err)
	}
	return service, nil
}

// unread keeps an object that is missing apart from one the caller may not read, which can exist.
func (o *options) unread(kind, name, hint string, err error) error {
	switch {
	case apierrors.IsNotFound(err):
		return fmt.Errorf(constants.ErrAuditMissing, kind, name, o.kube.Namespace, hint)
	case apierrors.IsForbidden(err):
		return fmt.Errorf(constants.ErrAuditForbidden, kind, name, o.kube.Namespace, err)
	default:
		return fmt.Errorf(constants.ErrAuditRead, kind, name, o.kube.Namespace, err)
	}
}

func (o *options) pods(ctx context.Context, core kubernetes.Interface, service *corev1.Service) ([]corev1.Pod, error) {
	// An empty selector would list every pod of the namespace.
	if len(service.Spec.Selector) == constants.DefaultInitValue {
		return nil, fmt.Errorf(constants.ErrAuditNoSelector, service.Name, o.kube.Namespace)
	}
	selector := labels.SelectorFromSet(service.Spec.Selector).String()
	pods, err := core.CoreV1().Pods(o.kube.Namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, o.unread(constants.KindPod, selector, constants.HintAuditPod, err)
	}
	if len(pods.Items) == constants.DefaultInitValue {
		return nil, fmt.Errorf(constants.ErrAuditMissing, constants.KindPod, selector, o.kube.Namespace, constants.HintAuditPod)
	}
	return pods.Items, nil
}

// The operator can pick the listener's Secrets, so each name is read from the pod that mounts it.
func (o *options) mounted(ctx context.Context, core kubernetes.Interface, service *corev1.Service, name string) (string, error) {
	pods, err := o.pods(ctx, core, service)
	if err != nil {
		return constants.EmptyString, err
	}
	for i := range pods {
		for _, volume := range pods[i].Spec.Volumes {
			if volume.Name == name && volume.Secret != nil {
				return volume.Secret.SecretName, nil
			}
		}
	}
	return constants.EmptyString, fmt.Errorf(constants.ErrAuditNoVolume, o.kube.Namespace, name)
}

func (o *options) certificate(ctx context.Context, core kubernetes.Interface, service *corev1.Service) (*certificate, error) {
	name, err := o.mounted(ctx, core, service, ingest.TLSVolume)
	if err != nil {
		return nil, err
	}
	data, err := o.secret(ctx, core, name, constants.HintAuditCertificate)
	if err != nil {
		return nil, err
	}
	found := &certificate{secret: name, caPEM: data[corev1.ServiceAccountRootCAKey], roots: x509.NewCertPool()}
	if !found.roots.AppendCertsFromPEM(found.caPEM) {
		return nil, fmt.Errorf(constants.ErrAuditNoCA, name)
	}
	if found.chain, err = cert.ParseCertsPEM(data[corev1.TLSCertKey]); err != nil {
		return nil, fmt.Errorf(constants.ErrAuditCertificate, name, err)
	}
	return found, nil
}

func (o *options) token(ctx context.Context, core kubernetes.Interface, service *corev1.Service, volume string) (string, error) {
	name, err := o.mounted(ctx, core, service, volume)
	if err != nil {
		return constants.EmptyString, err
	}
	data, err := o.secret(ctx, core, name, constants.HintAuditToken)
	if err != nil {
		return constants.EmptyString, err
	}
	token := strings.TrimSpace(string(data[ingest.TokenKey]))
	if token == constants.EmptyString {
		return constants.EmptyString, fmt.Errorf(constants.ErrAuditNoToken, name)
	}
	return token, nil
}

func (o *options) secret(ctx context.Context, core kubernetes.Interface, name, hint string) (map[string][]byte, error) {
	secret, err := core.CoreV1().Secrets(o.kube.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, o.unread(constants.KindSecret, name, hint, err)
	}
	return secret.Data, nil
}

// A port-forward ends on this machine, which the certificate doesn't name: it is checked for a name it does carry.
func (c *certificate) name() (string, error) {
	leaf := c.chain[constants.DefaultInitValue]
	for _, name := range leaf.DNSNames {
		return name, nil
	}
	for _, address := range leaf.IPAddresses {
		return address.String(), nil
	}
	return constants.EmptyString, fmt.Errorf(constants.ErrAuditNoName, c.secret)
}

// accepts checks the certificate as the API server will at host.
func (c *certificate) accepts(host string) error {
	between := x509.NewCertPool()
	for _, issuer := range c.chain[constants.DefaultIncrementValue:] {
		between.AddCert(issuer)
	}
	_, err := c.chain[constants.DefaultInitValue].Verify(x509.VerifyOptions{Roots: c.roots, Intermediates: between, DNSName: host})
	if err != nil {
		return fmt.Errorf(constants.ErrAuditWrongHost, c.secret, host, err)
	}
	return nil
}
