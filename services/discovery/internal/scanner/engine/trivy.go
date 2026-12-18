package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	kimages "github.com/telark/telark/internal/kcore/images"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
)

func New(settings Settings) *Trivy {
	return &Trivy{settings: settings}
}

// SBOM pulls the image by digest and writes its CycloneDX SBOM to out. No vulnerability is matched, so it needs no
// database; a jar needs the java index, which is downloaded the first time one is met.
func (t *Trivy) SBOM(ctx context.Context, image imagedata.RegistryImage, token, out string) error {
	ref, ok := kimages.ParseReference(image.Repository)
	if !ok || ref.Repository != image.Repository || !imagedata.ValidDigest(image.Digest) {
		return fmt.Errorf(string(constants.ErrReference), image.Repository)
	}
	build := func() error {
		return t.run(ctx, t.settings.ImageTimeout, token,
			commandImage, flagRemote, flagCycloneDX, flagMemoryCache, flagOffline, flagSkipDB, flagSkipJavaDB,
			flagPlatform+runtime.GOARCH, fmt.Sprintf(flagMaxSize, t.settings.MaxImageMB), flagOutput, out,
			endOfFlags, image.Repository+digestSeparator+image.Digest)
	}
	err := build()
	if errors.Is(err, errNoJavaDatabase) {
		if err = t.download(ctx, flagJavaDBOnly, flagJavaRepository, t.settings.JavaRepository); err == nil {
			err = build()
		}
	}
	return err
}

// Match reads a stored SBOM against the local database, with no network request.
func (t *Trivy) Match(ctx context.Context, sbom string) (*Result, error) {
	dir, err := os.MkdirTemp(t.settings.TempDir, tempPattern)
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrEngineStart), err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	out := filepath.Join(dir, outputFile)
	err = t.run(ctx, t.settings.MatchTimeout, constants.EmptyString,
		commandSBOM, flagJSON, flagVulnOnly, flagFindingsOnly, flagMemoryCache, flagOffline, flagSkipDB, flagSkipJavaDB,
		flagOutput, out, endOfFlags, sbom)
	if err != nil {
		return nil, err
	}
	return parse(dir)
}

// Refresh updates the database, and the java index once an image needed it. Trivy downloads only what is out of date.
func (t *Trivy) Refresh(ctx context.Context) error {
	err := t.download(ctx, flagDBOnly, flagDBRepository, t.settings.DBRepository)
	if err != nil || t.updatedAt(javaDBMetadata) == none {
		return err
	}
	return t.download(ctx, flagJavaDBOnly, flagJavaRepository, t.settings.JavaRepository)
}

// DatabaseAt is when the local database was built, 0 without one.
func (t *Trivy) DatabaseAt() int64 {
	return t.updatedAt(dbMetadata)
}

func (t *Trivy) updatedAt(file string) int64 {
	root, err := os.OpenRoot(t.settings.CacheDir)
	if err != nil {
		return none
	}
	defer func() { _ = root.Close() }()
	raw, err := root.ReadFile(file)
	if err != nil {
		return none
	}
	var m metadata
	if err := json.Unmarshal(raw, &m); err != nil || m.UpdatedAt.IsZero() {
		return none
	}
	return m.UpdatedAt.Unix()
}

func (t *Trivy) download(ctx context.Context, what, repositoryFlag, repository string) error {
	args := []string{what}
	if repository != constants.EmptyString {
		args = append(args, repositoryFlag+repository)
	}
	return t.run(ctx, t.settings.DBTimeout, constants.EmptyString, commandImage, args...)
}

// run gives Trivy an environment of its own: the pod's holds the Valkey password and the signing key. The pull token
// goes in there too, never on the command line.
func (t *Trivy) run(ctx context.Context, limit time.Duration, token, command string, args ...string) error {
	dir, err := os.MkdirTemp(t.settings.TempDir, tempPattern)
	if err != nil {
		return fmt.Errorf(string(constants.ErrEngineStart), err)
	}
	// A killed Trivy leaves the layers it was reading behind.
	defer func() { _ = os.RemoveAll(dir) }()
	bounded, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	all := append([]string{command, flagCacheDir, t.settings.CacheDir, flagNoTelemetry, flagNoVersionCheck, flagNoProgress,
		flagConfig, flagIgnoreFile, fmt.Sprintf(flagTimeout, limit)}, args...)
	cmd := exec.CommandContext(bounded, t.settings.Binary, all...)
	cmd.Dir = dir
	cmd.Env = environment(dir, token)
	cmd.WaitDelay = waitDelay
	stderr := &tail{}
	cmd.Stderr = stderr
	err = cmd.Run()
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case bounded.Err() != nil:
		return errTimeout
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return fmt.Errorf(string(constants.ErrEngineStart), err)
	}
	// Nothing here signals it once the limits above are ruled out: the kernel did, for memory.
	if exit.ExitCode() == killedExitCode {
		return errTooLarge
	}
	return classify(stderr.String())
}

func environment(dir, token string) []string {
	env := []string{envHome + dir, envTemp + dir, envMemory}
	for _, key := range []string{envCertFile, envCertDir} {
		if value := os.Getenv(key); value != constants.EmptyString {
			env = append(env, key+envSeparator+value)
		}
	}
	if token != constants.EmptyString {
		env = append(env, envToken+token)
	}
	return env
}
