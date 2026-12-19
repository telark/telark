package install

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/telark/telark/cmd/telark/internal/check"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"helm.sh/helm/v4/pkg/action"
	ci "helm.sh/helm/v4/pkg/chart"
	chartv2 "helm.sh/helm/v4/pkg/chart/v2"
	"helm.sh/helm/v4/pkg/chart/v2/loader"
	"helm.sh/helm/v4/pkg/registry"
	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/errcode"
)

func newRegistry() (*registry.Client, error) {
	return registry.NewClient(registry.ClientOptEnableCache(true), registry.ClientOptWriter(io.Discard))
}

// ghcr.io refuses a stale saved login even for a public chart, so a refused client drops its login for good.
func fetch[T any](client *registry.Client, request func() (T, error)) (T, error) {
	result, err := request()
	var answer *errcode.ErrorResponse
	if !errors.As(err, &answer) || (answer.StatusCode != http.StatusUnauthorized && answer.StatusCode != http.StatusForbidden) {
		return result, err
	}
	registry.ClientOptAuthorizer(auth.Client{
		Client: &http.Client{Transport: registry.NewTransport(false)}, Cache: auth.NewCache(),
	})(client)
	result, err = request()
	if err != nil {
		return result, fmt.Errorf(constants.ErrRegistryRefused, err, answer.StatusCode)
	}
	return result, nil
}

// A registry chart is verified by the digest it was pulled at, so what runs is what was signed.
func (s source) chart(ctx context.Context) (*chartv2.Chart, check.Result, error) {
	if s.directory != constants.EmptyString {
		chart, err := loader.Load(s.directory)
		if err != nil {
			return nil, check.Result{}, fmt.Errorf(constants.ErrLoadChart, s.directory, err)
		}
		return chart, check.Warn(constants.CheckSignature, fmt.Sprintf(constants.MsgSignatureSkipped, s.directory)), dependencies(chart, s.directory)
	}
	ref := constants.ChartRepository + constants.ChartTagSeparator + s.version
	pulled, err := fetch(s.registry, func() (*registry.PullResult, error) { return s.registry.Pull(ref) })
	if err != nil {
		return nil, check.Result{}, fmt.Errorf(constants.ErrPullChart, ref, err)
	}
	chart, err := loader.LoadArchive(bytes.NewReader(pulled.Chart.Data))
	if err != nil {
		return nil, check.Result{}, fmt.Errorf(constants.ErrLoadChart, ref, err)
	}
	// The signature only proves the version inside the chart, so an older signed chart could be served under this tag.
	if chart.Metadata.Version != s.version {
		return nil, check.Result{}, fmt.Errorf(constants.ErrChartVersion, ref, chart.Metadata.Version)
	}
	return chart, verify(ctx, pulled.Manifest.Digest, s.version), nil
}

// A checkout without make deps lacks its subcharts, and installing it would delete theirs from the release.
func dependencies(chart *chartv2.Chart, directory string) error {
	required := make([]ci.Dependency, len(chart.Metadata.Dependencies))
	for i, dependency := range chart.Metadata.Dependencies {
		required[i] = dependency
	}
	if err := action.CheckDependencies(chart, required); err != nil {
		return fmt.Errorf(constants.ErrChartDependencies, directory, err)
	}
	return nil
}

// 0.2.x charts were signed from their release branch, an identity this CLI never accepts, so the CLI, signed itself, pins
// their digests instead, and no other chart from before the tag signatures passes.
var pinnedCharts = map[string]string{
	constants.PinnedChart020: constants.PinnedDigest020,
	constants.PinnedChart021: constants.PinnedDigest021,
	constants.PinnedChart022: constants.PinnedDigest022,
	constants.PinnedChart023: constants.PinnedDigest023,
}

// The release workflow signs each chart keyless from the run on its version's tag, so only that run's signature counts.
// sigstore-go would add 19 MB to the CLI, so cosign checks it.
func verify(ctx context.Context, digest, version string) check.Result {
	ref := constants.ChartRepository + constants.ChartDigestSeparator + digest
	pinned, listed := pinnedCharts[version]
	switch {
	case listed && digest == pinned:
		return check.Pass(constants.CheckSignature, fmt.Sprintf(constants.MsgSignaturePinned, version, ref))
	case listed:
		return check.Fail(constants.CheckSignature, fmt.Sprintf(constants.MsgSignatureMismatch, version, digest, pinned))
	// Helm's loader has already parsed the version with the same semver package. The bound's -0 sorts below every
	// 0.3.0 pre-release, which its own tag signs like a release.
	case semver.MustParse(version).LessThan(semver.MustParse(constants.TagSignedSince)):
		return check.Fail(constants.CheckSignature, fmt.Sprintf(constants.MsgSignatureUnpinned, version))
	}
	if _, err := exec.LookPath(constants.CosignCommand); err != nil {
		return check.Warn(constants.CheckSignature, constants.MsgSignatureNoCosign)
	}
	// The chart is public, and a stale saved login would fail the check: cosign gets an empty Docker configuration.
	noLogin, err := os.MkdirTemp(constants.EmptyString, constants.CosignConfigPattern)
	if err != nil {
		return check.Fail(constants.CheckSignature, fmt.Sprintf(constants.MsgSignatureInvalid, err))
	}
	defer func() { _ = os.RemoveAll(noLogin) }()
	var stderr bytes.Buffer
	command := exec.CommandContext(ctx, constants.CosignCommand, constants.CosignVerify, ref,
		constants.CosignIdentityFlag, fmt.Sprintf(constants.CosignIdentity, version), constants.CosignIssuerFlag, constants.CosignIssuer)
	command.Env = append(os.Environ(), constants.DockerConfigVariable+noLogin)
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return check.Fail(constants.CheckSignature, fmt.Sprintf(constants.MsgSignatureInvalid, cmp.Or(lastLine(stderr.String()), err.Error())))
	}
	return check.Pass(constants.CheckSignature, fmt.Sprintf(constants.MsgSignatureValid, ref))
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), constants.NewLine)
	return lines[len(lines)-constants.DefaultIncrementValue]
}
