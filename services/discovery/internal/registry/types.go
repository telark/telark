package registry

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"k8s.io/client-go/kubernetes"
)

type (
	Logger interface {
		Info(msg string)
		Warn(msg string)
	}

	// Hub is discovery: it says what to read and stores what was read.
	Hub interface {
		RegistryWork() (*imagedata.RegistryWork, error)
		RegistryPulls(repositories []string) (*imagedata.ScanPulls, error)
		ReportRegistry(report *imagedata.RegistryReport) error
	}

	// Scanner is the vulnerability scanner, which holds no credential: it names the repositories it was refused.
	Scanner interface {
		Pulls(ctx context.Context) ([]string, error)
		AnswerPull(ctx context.Context, token imagedata.ScanPullToken) error
	}

	Settings struct {
		Kube kubernetes.Interface
		Hub  Hub
		// Nil while the chart runs no scanner.
		Scanner      Scanner
		PullInterval time.Duration
		Transport    http.RoundTripper
		Logger       Logger
		Interval     time.Duration
		DockerHubGap time.Duration
	}

	Reader struct {
		settings Settings
		client   *http.Client
		lastHub  time.Time
		// The reference of the last work list, for the pull tokens: asking for another list would replace the issued one.
		secret atomic.Pointer[telarkconfig.SecretRef]
	}

	credential struct {
		username string
		password string
	}

	dockerConfig struct {
		Auths map[string]dockerAuth `json:"auths"`
	}

	dockerAuth struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Auth     string `json:"auth"`
	}

	challenge struct {
		basic   bool
		realm   string
		service string
	}

	// One image's requests: its credential goes to host alone, and to the token realm host accepted for it.
	session struct {
		client        *http.Client
		host          string
		path          string
		credential    *credential
		authorization string
		challenges    []string
		requests      int
	}

	platform struct {
		OS           string `json:"os"`
		Architecture string `json:"architecture"`
	}

	descriptor struct {
		Digest   string    `json:"digest"`
		Size     int64     `json:"size"`
		Platform *platform `json:"platform"`
	}

	manifest struct {
		Manifests []descriptor `json:"manifests"`
		Config    descriptor   `json:"config"`
		Layers    []descriptor `json:"layers"`
	}

	imageConfig struct {
		Created      string        `json:"created"`
		OS           string        `json:"os"`
		Architecture string        `json:"architecture"`
		Config       imageSettings `json:"config"`
	}

	imageSettings struct {
		Labels map[string]string `json:"Labels"`
	}

	token struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
)
