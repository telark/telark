package audit

import (
	"context"
	"crypto/x509"
	"io"
	"net"
	"net/http"

	"github.com/telark/telark/cmd/telark/internal/kube"
)

// Dial opens a connection to the audit listener, whatever the address asked for.
type Dial func(ctx context.Context, network, address string) (net.Conn, error)

type Sender struct {
	client *http.Client
	header http.Header
	stderr io.Writer
}

type batch struct {
	sender *Sender
	body   []byte
	events int
	cut    int
	line   int
	counts Counts
}

type Counts struct {
	Accepted     int
	Skipped      int
	Refused      int
	Cut          int
	FirstRefused int
}

type options struct {
	kube    *kube.Flags
	address string
}

type certificate struct {
	secret string
	caPEM  []byte
	roots  *x509.CertPool
	chain  []*x509.Certificate
}

type tunnel struct {
	net.Conn
	stop context.CancelFunc
}

type auditEvent struct {
	Kind        string            `json:"kind"`
	APIVersion  string            `json:"apiVersion"`
	AuditID     string            `json:"auditID"`
	Annotations map[string]string `json:"annotations"`
}
