package testutil

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"helm.sh/helm/v4/pkg/chart/v2/loader"
	chartutil "helm.sh/helm/v4/pkg/chart/v2/util"
	"helm.sh/helm/v4/pkg/registry"
)

const (
	registryAddress = "ghcr.io:443"
	manifestType    = "application/vnd.oci.image.manifest.v1+json"
	digestHeader    = "Docker-Content-Digest"
	lengthHeader    = "Content-Length"
	digestPrefix    = "sha256:"
	tagsResource    = "tags"
	schemaVersion   = 2
	chartDirPrefix  = "telark-test-chart"
	notAChart       = "not a chart archive"
	tokenPath       = "/token"
	tokenChallenge  = `Bearer realm="https://ghcr.io/token",service="ghcr.io"`
	tokenAnswer     = `{"token":"test","errors":[{"code":"DENIED","message":"denied"}]}`
)

const (
	authorizationHeader = "Authorization"
	challengeHeader     = "WWW-Authenticate"
)

// It swaps a process-wide transport, so only a TestMain may call it. Helm ignores one that is no *http.Transport, so
// the fake sits behind the dial, which returns a connection the transport takes as already past the TLS handshake.
func InstallRegistry() *Registry {
	fake := &Registry{tagsStatus: http.StatusOK, blobs: map[string]registryBlob{}, tags: map[string]string{}}
	address := httptest.NewServer(fake).Listener.Addr()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialTLSContext = func(ctx context.Context, network, target string) (net.Conn, error) {
		if target == registryAddress {
			return new(net.Dialer).DialContext(ctx, address.Network(), address.String())
		}
		return new(tls.Dialer).DialContext(ctx, network, target)
	}
	http.DefaultTransport = transport
	return fake
}

func (r *Registry) Publish(directory string, versions ...string) {
	scratch := must(os.MkdirTemp("", chartDirPrefix))
	defer func() { _ = os.RemoveAll(scratch) }()
	for _, version := range versions {
		chart := must(loader.LoadDir(directory))
		chart.Metadata.Version = version
		archive := must(os.ReadFile(must(chartutil.Save(chart, scratch))))
		r.push(version, must(json.Marshal(chart.Metadata)), archive)
	}
}

func (r *Registry) PublishBroken(tag string) {
	r.push(tag, []byte("{}"), []byte(notAChart))
}

func (r *Registry) Retag(tag, version string) {
	r.tags[tag] = r.tags[version]
}

func (r *Registry) push(tag string, config, archive []byte) {
	manifest := must(json.Marshal(ociManifest{
		SchemaVersion: schemaVersion, MediaType: manifestType,
		Config: r.store(registry.ConfigMediaType, config), Layers: []ociDescriptor{r.store(registry.ChartLayerMediaType, archive)},
	}))
	r.tags[tag] = r.store(manifestType, manifest).Digest
}

func (r *Registry) store(mediaType string, content []byte) ociDescriptor {
	sum := sha256.Sum256(content)
	digest := digestPrefix + hex.EncodeToString(sum[:])
	r.blobs[digest] = registryBlob{mediaType: mediaType, content: content}
	return ociDescriptor{MediaType: mediaType, Digest: digest, Size: len(content)}
}

func (r *Registry) Digest(tag string) string {
	return r.tags[tag]
}

func (r *Registry) FailTags(t testing.TB) {
	r.tagsStatus = http.StatusForbidden
	t.Cleanup(func() { r.tagsStatus = http.StatusOK })
}

// Like ghcr.io, every read then needs a token, and the token endpoint answers a saved login and none each with its status.
func (r *Registry) RequireToken(t testing.TB, login, anonymous int) {
	r.tokenStatus = map[bool]int{true: login, false: anonymous}
	t.Cleanup(func() { r.tokenStatus = nil })
}

func (r *Registry) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if r.tokenStatus != nil && request.URL.Path == tokenPath {
		_, _, login := request.BasicAuth()
		answer(w, r.tokenStatus[login], jsonType, []byte(tokenAnswer))
		return
	}
	if r.tokenStatus != nil && request.Header.Get(authorizationHeader) == "" {
		w.Header().Set(challengeHeader, tokenChallenge)
		answer(w, http.StatusUnauthorized, jsonType, nil)
		return
	}
	parts := strings.Split(request.URL.Path, pathSeparator)
	kind, reference := parts[len(parts)-coreSkip], parts[len(parts)-second]
	if kind == tagsResource {
		answer(w, r.tagsStatus, jsonType, must(json.Marshal(ociTags{Tags: slices.Sorted(maps.Keys(r.tags))})))
		return
	}
	digest := cmp.Or(r.tags[reference], reference)
	blob, found := r.blobs[digest]
	if !found {
		answer(w, http.StatusNotFound, jsonType, nil)
		return
	}
	w.Header().Set(digestHeader, digest)
	answer(w, http.StatusOK, blob.mediaType, blob.content)
}

func answer(w http.ResponseWriter, status int, mediaType string, body []byte) {
	w.Header().Set(contentType, mediaType)
	w.Header().Set(lengthHeader, strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
