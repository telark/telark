package registry

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func New(settings Settings) *Reader {
	return &Reader{
		settings: settings,
		// Redirects are followed by hand, hop by hop, so none is taken with a header it must not carry.
		client: &http.Client{Transport: settings.Transport, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

func (r *Reader) Run(ctx context.Context) {
	if r.settings.Scanner != nil {
		go r.runPulls(ctx)
	}
	ticker := time.NewTicker(r.settings.Interval)
	defer ticker.Stop()
	for {
		r.Cycle(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Cycle asks discovery what to read, reads the Secret and at most one image per registry, and reports. A cycle
// with nothing to read still reports the access state, which Settings shows.
func (r *Reader) Cycle(ctx context.Context) {
	work, err := r.settings.Hub.RegistryWork()
	if err != nil || work == nil {
		r.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnRegistryWork), err))
		return
	}
	r.secret.Store(work.Secret)
	creds, access := r.credentials(ctx, work.Secret)
	report := &imagedata.RegistryReport{Access: access, Results: []imagedata.RegistryResult{}}
	for _, image := range work.Images[:min(len(work.Images), imagedata.MaxRegistryBatch)] {
		if ctx.Err() == nil && r.due(image.Repository) {
			report.Results = append(report.Results, imagedata.RegistryResult{RegistryImage: image, Meta: r.metadata(ctx, image, creds)})
		}
	}
	if err := r.settings.Hub.ReportRegistry(report); err != nil {
		r.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnRegistryReport), err))
	}
}

// Docker Hub counts every manifest read against a quota the nodes' pulls share: its images wait DockerHubGap apart.
func (r *Reader) due(repository string) bool {
	if !strings.HasPrefix(repository, constants.RegistryDockerHub+constants.RegistryPathSeparator) {
		return true
	}
	if time.Since(r.lastHub) < r.settings.DockerHubGap {
		return false
	}
	r.lastHub = time.Now()
	return true
}

// Health answers the kubelet's probes: the reader serves nothing else.
func Health() http.Handler {
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	mux.HandleFunc(constants.RegistryHealthLive, ok)
	mux.HandleFunc(constants.RegistryHealthReady, ok)
	return mux
}
