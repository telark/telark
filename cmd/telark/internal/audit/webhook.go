package audit

import (
	"context"
	_ "embed" // The policy is a file, so it reads as the one it is merged into.
	"fmt"
	"io"
	"net"
	"strconv"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/internal/releases/ingest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

//go:embed policy.yaml
var policy string

func (o *options) webhookConfig(ctx context.Context, stdout, stderr io.Writer) error {
	core, err := o.kube.Clientset()
	if err != nil {
		return err
	}
	service, err := o.service(ctx, core)
	if err != nil {
		return err
	}
	address := o.address
	if address == constants.EmptyString {
		address = net.JoinHostPort(service.Spec.ClusterIP, strconv.Itoa(ingest.Port))
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf(constants.ErrAuditAddress, err)
	}
	served, err := o.certificate(ctx, core, service)
	if err != nil {
		return err
	}
	if err := served.accepts(host); err != nil {
		return err
	}
	token, err := o.token(ctx, core, service, ingest.WebhookVolume)
	if err != nil {
		return err
	}
	kubeconfig, err := clientcmd.Write(webhookKubeconfig(address, token, served.caPEM))
	if err != nil {
		return err
	}
	_, _ = fmt.Fprint(stderr, constants.MsgAuditPolicy, constants.MsgAuditToken)
	_, err = fmt.Fprintf(stdout, constants.AuditFiles, policy, constants.AuditWebhookBatch, kubeconfig)
	return err
}

func webhookKubeconfig(address, token string, caPEM []byte) clientcmdapi.Config {
	name := constants.AuditClusterName
	return clientcmdapi.Config{
		Clusters: map[string]*clientcmdapi.Cluster{
			name: {Server: constants.AuditScheme + constants.SchemeSeparator + address + ingest.PathWebhook, CertificateAuthorityData: caPEM},
		},
		AuthInfos:      map[string]*clientcmdapi.AuthInfo{constants.AuditUserName: {Token: token}},
		Contexts:       map[string]*clientcmdapi.Context{name: {Cluster: name, AuthInfo: constants.AuditUserName}},
		CurrentContext: name,
	}
}
