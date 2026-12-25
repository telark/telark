package audit

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/kube"
	"github.com/telark/telark/internal/releases/ingest"
	"k8s.io/client-go/kubernetes"
)

func (o *options) importFile(ctx context.Context, stdout, stderr io.Writer, path string) error {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	sender, err := o.sender(ctx, stderr)
	if err != nil {
		return err
	}
	defer sender.Close()
	if err := sender.Reach(ctx); err != nil {
		return fmt.Errorf(constants.ErrAuditReach, err)
	}
	counts, err := sender.Import(ctx, file)
	_, _ = fmt.Fprintf(stdout, constants.MsgAuditCounts, counts.Accepted, counts.Skipped, counts.Refused, counts.Cut)
	if counts.Cut > constants.DefaultInitValue {
		_, _ = fmt.Fprint(stdout, constants.MsgAuditCut)
	}
	if err != nil {
		return fmt.Errorf(constants.ErrAuditStopped, err)
	}
	if counts.Refused > constants.DefaultInitValue {
		return fmt.Errorf(constants.ErrAuditRefused, counts.Refused, path, counts.FirstRefused)
	}
	return nil
}

func (o *options) sender(ctx context.Context, stderr io.Writer) (*Sender, error) {
	config, err := o.kube.RESTConfig()
	if err != nil {
		return nil, err
	}
	core, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	service, err := o.service(ctx, core)
	if err != nil {
		return nil, err
	}
	served, err := o.certificate(ctx, core, service)
	if err != nil {
		return nil, err
	}
	host, err := served.name()
	if err != nil {
		return nil, err
	}
	token, err := o.token(ctx, core, service, ingest.ImportVolume)
	if err != nil {
		return nil, err
	}
	importer, err := kube.Username(ctx, core)
	if err != nil {
		return nil, err
	}
	trust := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: served.roots, ServerName: host}
	return NewSender(o.forward(core, config, service), trust, token, importer, stderr), nil
}
