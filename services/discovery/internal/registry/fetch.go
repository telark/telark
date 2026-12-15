package registry

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	kimages "github.com/telark/telark/internal/kcore/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var redirects = []int{
	http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
}

// metadata never returns what the registry sent beyond the fields of RegistryMeta, and a failure is only its state.
func (r *Reader) metadata(ctx context.Context, image imagedata.RegistryImage, creds map[string]credential) imagedata.RegistryMeta {
	ctx, cancel := context.WithTimeout(ctx, constants.RegistryImageTimeout)
	defer cancel()
	meta, err := r.read(ctx, image, creds)
	if err != nil {
		return imagedata.RegistryMeta{State: stateOf(err)}
	}
	return meta
}

func stateOf(err error) string {
	switch {
	case errors.Is(err, errTooLarge):
		return imagedata.RegistryTooLarge
	case errors.Is(err, errRefused):
		return imagedata.RegistryInvalid
	case errors.Is(err, errAuthentication):
		return imagedata.RegistryAuth
	case errors.Is(err, errMissing):
		return imagedata.RegistryMissing
	default:
		return imagedata.RegistryUnreachable
	}
}

func (r *Reader) read(ctx context.Context, image imagedata.RegistryImage, creds map[string]credential) (imagedata.RegistryMeta, error) {
	ref, ok := kimages.ParseReference(image.Repository)
	if !ok || ref.Repository != image.Repository || !imagedata.ValidDigest(image.Digest) {
		return imagedata.RegistryMeta{}, fmt.Errorf(string(constants.ErrRegistryContent), errRefused)
	}
	s, _ := r.session(image.Repository, creds)
	m, err := s.manifest(ctx, image.Digest)
	if err == nil && len(m.Manifests) > constants.DefaultInitValue {
		m, err = s.manifest(ctx, pick(m.Manifests))
	}
	if err != nil {
		return imagedata.RegistryMeta{}, err
	}
	size, err := m.size()
	if err != nil {
		return imagedata.RegistryMeta{}, err
	}
	raw, err := s.get(ctx, fmt.Sprintf(constants.RegistryBlobURL, s.host, s.path, m.Config.Digest), m.Config.Digest,
		constants.RegistryMaxConfigBytes)
	if err != nil {
		return imagedata.RegistryMeta{}, err
	}
	var cfg imageConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return imagedata.RegistryMeta{}, fmt.Errorf(string(constants.ErrRegistryContent), errRefused)
	}
	created, _ := time.Parse(time.RFC3339Nano, cfg.Created)
	return imagedata.RegistryMeta{
		State: imagedata.RegistryOK, Created: max(created.Unix(), constants.DefaultInitValue), SizeBytes: size,
		OS: cfg.OS, Arch: cfg.Architecture,
		Source:   cfg.Config.Labels[constants.RegistryLabelSource],
		Revision: cfg.Config.Labels[constants.RegistryLabelRevision],
		Authors:  cfg.Config.Labels[constants.RegistryLabelAuthors],
	}, nil
}

// session is one repository's, and signedIn says whether the Secret holds a credential for its registry.
func (r *Reader) session(repository string, creds map[string]credential) (s *session, signedIn bool) {
	host, path, _ := strings.Cut(repository, constants.RegistryPathSeparator)
	s = &session{client: r.client, host: host, path: path}
	if host == constants.RegistryDockerHub {
		s.host = constants.RegistryDockerHubAPI
	}
	found, held := creds[host]
	if held {
		s.credential = &found
	}
	return s, held
}

// pick prefers the reader's own platform, the nodes' in most clusters, then any Linux image, then any real platform
// (an attestation is listed as unknown/unknown). It answers no digest when the index holds none.
func pick(manifests []descriptor) string {
	best, rank := constants.EmptyString, constants.DefaultInitValue
	for _, d := range manifests {
		score := constants.RegistryRankAny
		switch {
		case d.Platform == nil || d.Platform.OS == constants.RegistryPlatformUnknown || d.Platform.OS == constants.EmptyString:
			continue
		case d.Platform.OS == constants.RegistryOSLinux && d.Platform.Architecture == runtime.GOARCH:
			score = constants.RegistryRankOwn
		case d.Platform.OS == constants.RegistryOSLinux:
			score = constants.RegistryRankLinux
		default:
		}
		if score > rank {
			best, rank = d.Digest, score
		}
	}
	return best
}

func (s *session) manifest(ctx context.Context, digest string) (*manifest, error) {
	if !imagedata.ValidDigest(digest) {
		return nil, fmt.Errorf(string(constants.ErrRegistryContent), errRefused)
	}
	raw, err := s.get(ctx, fmt.Sprintf(constants.RegistryManifestURL, s.host, s.path, digest), digest, constants.RegistryMaxManifestBytes)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf(string(constants.ErrRegistryContent), errRefused)
	}
	return &m, nil
}

// size is the compressed size the registry stores: the config and every layer. A manifest without a config
// (an index inside an index, a schema 1 manifest) is no image the reader describes.
func (m *manifest) size() (int64, error) {
	if !imagedata.ValidDigest(m.Config.Digest) || m.Config.Size < constants.DefaultInitValue {
		return constants.DefaultInitValue, fmt.Errorf(string(constants.ErrRegistryContent), errRefused)
	}
	if m.Config.Size > constants.RegistryMaxConfigBytes {
		return constants.DefaultInitValue, errTooLarge
	}
	total := m.Config.Size
	for _, layer := range m.Layers {
		if layer.Size < constants.DefaultInitValue || total > math.MaxInt64-layer.Size {
			return constants.DefaultInitValue, fmt.Errorf(string(constants.ErrRegistryContent), errRefused)
		}
		total += layer.Size
	}
	return total, nil
}

// get reads one manifest or blob and holds it to its digest, so a registry can't describe another image than the
// one the kubelet ran. It answers one authentication challenge.
func (s *session) get(ctx context.Context, target, digest string, limit int64) ([]byte, error) {
	body, err := s.fetch(ctx, target, s.host, s.authorization, limit)
	if s.authorization == constants.EmptyString && errors.Is(err, errAuthentication) {
		if err = s.authenticate(ctx, s.challenges); err == nil {
			body, err = s.fetch(ctx, target, s.host, s.authorization, limit)
		}
	}
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(body); imagedata.DigestPrefix+hex.EncodeToString(sum[:]) != digest {
		return nil, fmt.Errorf(string(constants.ErrRegistryDigest), errRefused)
	}
	return body, nil
}

func (s *session) fetch(ctx context.Context, target, authHost, authorization string, limit int64) ([]byte, error) {
	resp, err := s.send(ctx, target, authHost, authorization)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		s.challenges = resp.Header.Values(constants.RegistryHeaderAuthenticate)
		return nil, errAuthentication
	case http.StatusNotFound:
		return nil, errMissing
	default:
		return nil, errUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+constants.DefaultAddValue))
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrRegistryRequest), err)
	}
	if int64(len(body)) > limit {
		return nil, errTooLarge
	}
	return body, nil
}

// authenticate answers Basic with the registry's credential, and Bearer by asking the realm for a pull token. The
// realm comes from the registry, so it gets the credential only over https and inside the registry's own domain.
func (s *session) authenticate(ctx context.Context, headers []string) error {
	asked, ok := parseChallenge(headers)
	if !ok || (asked.basic && s.credential == nil) {
		return errAuthentication
	}
	if asked.basic {
		s.authorization = s.basic()
		return nil
	}
	realm, err := url.Parse(asked.realm)
	if err != nil || !sameDomain(realm.Hostname(), hostname(s.host)) {
		return fmt.Errorf(string(constants.ErrRegistryRealm), errRefused)
	}
	query := realm.Query()
	query.Set(constants.RegistryParamService, asked.service)
	query.Set(constants.RegistryParamScope, fmt.Sprintf(constants.RegistryScope, s.path))
	realm.RawQuery = query.Encode()
	body, err := s.fetch(ctx, realm.String(), realm.Host, s.basic(), constants.RegistryMaxTokenBytes)
	if err != nil {
		return err
	}
	var issued token
	if err := json.Unmarshal(body, &issued); err != nil || cmp.Or(issued.Token, issued.AccessToken) == constants.EmptyString {
		return errAuthentication
	}
	s.authorization = constants.RegistryBearer + constants.SpaceSeparator + cmp.Or(issued.Token, issued.AccessToken)
	return nil
}

func hostname(host string) string {
	return (&url.URL{Host: host}).Hostname()
}

func (s *session) basic() string {
	if s.credential == nil {
		return constants.EmptyString
	}
	pair := s.credential.username + constants.RegistryCredentialSeparator + s.credential.password
	return constants.RegistryBasic + constants.SpaceSeparator + base64.StdEncoding.EncodeToString([]byte(pair))
}

// send follows redirects itself (a blob often lives on a CDN): each hop must be https, and only authHost ever
// gets the Authorization header.
func (s *session) send(ctx context.Context, target, authHost, authorization string) (*http.Response, error) {
	for s.requests < constants.RegistryMaxRequests {
		s.requests++
		at, err := url.Parse(target)
		if err != nil || at.Scheme != constants.RegistryScheme {
			return nil, fmt.Errorf(string(constants.ErrRegistryNotHTTPS), errRefused)
		}
		if err := safeHost(at.Hostname()); err != nil {
			return nil, err
		}
		req := (&http.Request{Method: http.MethodGet, URL: at, Host: at.Host, Header: http.Header{}}).WithContext(ctx)
		req.Header.Set(constants.RegistryHeaderAccept, constants.RegistryAccept)
		if authorization != constants.EmptyString && at.Host == authHost {
			req.Header.Set(constants.RegistryHeaderAuthorization, authorization)
		}
		resp, err := s.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf(string(constants.ErrRegistryRequest), err)
		}
		if !slices.Contains(redirects, resp.StatusCode) {
			return resp, nil
		}
		_ = resp.Body.Close()
		// The client refuses a Location that does not parse before it hands the redirect over.
		next, _ := at.Parse(resp.Header.Get(constants.RegistryHeaderLocation))
		target = next.String()
	}
	return nil, fmt.Errorf(string(constants.ErrRegistryRequests), errRefused, constants.RegistryMaxRequests)
}
