package audit

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// Sink returns once the events are durable. After any error the sender is asked to send them again.
type Sink interface {
	Take(ctx context.Context, events []model.Event) error
}

// Server is started with ListenAndServeTLS and no file names: it loads its own certificate.
type Server struct {
	*http.Server
	truncated atomic.Uint64
	skipped   atomic.Uint64
}

type Config struct {
	Addr             string
	CertFile         string
	KeyFile          string
	WebhookTokenFile string
	ImportTokenFile  string
}

type collector struct {
	input    string
	importer string
	events   []model.Event
	skipped  int
}

// The bodies stay raw until the event is known to be kept, and only their metadata is ever decoded.
type rawEvent struct {
	Level            string            `json:"level"`
	AuditID          string            `json:"auditID"`
	Stage            string            `json:"stage"`
	RequestURI       string            `json:"requestURI"`
	Verb             string            `json:"verb"`
	User             rawUser           `json:"user"`
	ImpersonatedUser rawUser           `json:"impersonatedUser"`
	UserAgent        string            `json:"userAgent"`
	ObjectRef        rawRef            `json:"objectRef"`
	ResponseStatus   rawCode           `json:"responseStatus"`
	RequestObject    json.RawMessage   `json:"requestObject"`
	ResponseObject   json.RawMessage   `json:"responseObject"`
	Received         time.Time         `json:"requestReceivedTimestamp"`
	StageTimestamp   time.Time         `json:"stageTimestamp"`
	Annotations      map[string]string `json:"annotations"`
}

type rawUser struct {
	Username string `json:"username"`
}

type rawCode struct {
	Code int `json:"code"`
}

type rawRef struct {
	Group           string `json:"apiGroup"`
	Resource        string `json:"resource"`
	Subresource     string `json:"subresource"`
	Namespace       string `json:"namespace"`
	Name            string `json:"name"`
	UID             string `json:"uid"`
	ResourceVersion string `json:"resourceVersion"`
}

type rawMeta struct {
	Name              string    `json:"name"`
	UID               string    `json:"uid"`
	ResourceVersion   string    `json:"resourceVersion"`
	DeletionTimestamp time.Time `json:"deletionTimestamp"`
	Finalizers        []string  `json:"finalizers"`
}

type rawDetails struct {
	UID string `json:"uid"`
}

type shallow struct {
	source  io.Reader
	lines   bool
	depth   int
	quoted  bool
	escaped bool
}

type handler struct {
	server *Server
	sink   Sink
	route  route
	slots  chan struct{}
}

type route struct {
	input     string
	mediaType string
	decode    func(r io.Reader, input, importer string) ([]model.Event, int, error)
}

type token [sha256.Size]byte

type certificate struct {
	certFile string
	keyFile  string

	mutex  sync.Mutex
	loaded *tls.Certificate
	seen   stamps
}

// The change times of the certificate and key files.
type stamps [pairFiles]time.Time
