package harness

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type Leak struct {
	Marker string
	Form   string
	Where  string
}

// Env is one real API server and one Docker network, for one test.
type Env struct {
	Kube    kubernetes.Interface
	Dynamic dynamic.Interface
	// Writer is another user, whose name the audit log has.
	Writer kubernetes.Interface
	// Users are the clients of both, by the name the audit log has.
	Users map[string]dynamic.Interface
	Keys  Keys
	// ValueSecret and HashSecret are the Secrets the chart mounts for the two keys.
	ValueSecret string
	HashSecret  string

	t           testing.TB
	config      *rest.Config
	dir         string
	binaries    string
	network     string
	address     string
	hostEntry   string
	port        string
	ca          []byte
	password    string
	writerToken string
	audit       string
	// server starts the API server, with these arguments on top.
	server func(more ...string)
	// auditPort is where the exporter takes audit events, if it does.
	auditPort string

	// What the chart puts in its ConfigMaps and Secrets, by object name.
	files map[string]map[string]string
	// The pods of the chart's Deployments, by the Deployment's name.
	pods   map[string]*corev1.PodSpec
	labels map[string]map[string]string
}

// Keys are the secrets that Telark's processes share. None of them may show up anywhere.
type Keys struct {
	Signing string
	Value   string
	Hash    string
}

type Container struct {
	name  string
	ready func(t testing.TB) bool
}

type Valkey struct {
	*Container

	Client *redis.Client
	Disk   string
}

type Exporter struct {
	*Container

	Ledger    string
	Snapshots string
	Reports   string

	downs []Downtime
}

// Downtime is from the stop of the exporter until it was ready again.
type Downtime struct{ From, To time.Time }

// Entry is what these tests read of a ledger entry. The exporter's own types cannot be imported here.
type Entry struct {
	Seq     uint64           `json:"seq"`
	Type    string           `json:"t"`
	Record  *releases.Record `json:"rec"`
	Gap     *Gap             `json:"gap"`
	Period  *Period          `json:"pd"`
	Verdict *Verdict         `json:"vd"`
	Access  *Access          `json:"ac"`
	Event   *Event           `json:"ev"`
}

type Gap struct {
	Kind      string    `json:"k"`
	Producer  string    `json:"p"`
	Resource  string    `json:"r"`
	Namespace string    `json:"ns"`
	Name      string    `json:"n"`
	UID       string    `json:"u"`
	From      string    `json:"fv"`
	To        string    `json:"tv"`
	Start     time.Time `json:"s"`
	End       time.Time `json:"e"`
}

// Period is a time without stored values.
type Period struct {
	ID    string    `json:"id"`
	Key   string    `json:"key"`
	State string    `json:"why"`
	Start time.Time `json:"s"`
	End   time.Time `json:"e"`
}

// Event is an audit event as the ledger holds it.
type Event struct {
	ID        string `json:"id"`
	Verb      string `json:"vb"`
	User      string `json:"us"`
	Resource  string `json:"r"`
	Namespace string `json:"ns"`
	Name      string `json:"n"`
}

// Verdict is what the exporter says of a write or of an audit event.
type Verdict struct {
	Row       string `json:"row"`
	Audit     string `json:"a"`
	Outcome   string `json:"o"`
	Author    string `json:"by"`
	Requester string `json:"req"`
	// Candidates are the users of whom one made the write, if it is not sure which.
	Candidates []string `json:"c"`
	Notes      []string `json:"nt"`
}

type Access struct {
	User        string    `json:"us"`
	Subresource string    `json:"sub"`
	Namespace   string    `json:"ns"`
	Pod         string    `json:"p"`
	Start       time.Time `json:"s"`
	End         time.Time `json:"e"`
}

type process struct {
	*os.Process

	stopped chan struct{}
}

// Change is one write as the API server announced it to a watch of the test.
type Change struct {
	Resource string
	Name     string
	UID      string
	Version  uint64
	Event    string
	At       time.Time
	Hands
}

// Hands are the users of a write. Requester is set only for the end of an object that a finalizer had kept.
type Hands struct {
	Author, Requester string
	// Sure is false for a patch and for a deletion that a finalizer holds back: without the admission policy, the audit log
	// can't always tell either from a request that changed nothing.
	Sure bool
}

// Truth is every write in one namespace, whatever happens to Telark meanwhile.
type Truth struct {
	mu      sync.Mutex
	changes []Change
	hands   map[string]Hands
	failed  error
}

// Frame is one line of the exporter's journal, which holds the status-only writes until their hour is counted.
type Frame struct {
	Resume Resume             `json:"r"`
	Writes []*releases.Record `json:"w"`
}

// Resume says how far each producer was taken, and which lists the exporter has not compared yet.
type Resume struct {
	Producers []Position `json:"p"`
	Opens     []Open     `json:"o"`
}

type Position struct {
	Producer string               `json:"p"`
	Seq      uint64               `json:"s"`
	At       time.Time            `json:"at"`
	Through  []releases.StreamPos `json:"thru"`
}

type Open struct {
	Producer  string `json:"p"`
	Resource  string `json:"r"`
	Namespace string `json:"ns"`
}

// History is what the exporter's volume says of one namespace.
type History struct {
	Entries []Entry
	Frames  []Frame
	Downs   []Downtime
}

type objectGap struct {
	*Gap

	from, to uint64
	missed   int
}
