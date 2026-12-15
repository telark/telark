package images

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	imagedata "github.com/telark/telark/internal/data/images"
	restshared "github.com/telark/telark/internal/rest/clients/shared"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var (
	ErrScannerOff    = errors.New(string(constants.ErrImagesScannerOff))
	ErrNoScanVersion = errors.New(string(constants.ErrImagesScanNoVersion))
	ErrNotScanned    = errors.New(string(constants.ErrImagesNotScanned))
	ErrScanSkipped   = errors.New(string(constants.ErrImagesScanSkipped))
	ErrScannerFailed = errors.New(string(constants.InfoImagesScannerDown))
)

// askable lets a call through to the scanner, which knows digests alone, only for versions the inventory shows.
func (c *Collector) askable(ctx context.Context, repository string, digests ...string) error {
	if c.settings.Scanner == nil {
		return ErrScannerOff
	}
	held, err := c.held(ctx, repository, digests...)
	if err != nil {
		return err
	}
	if slices.Contains(held, false) {
		return ErrNoScanVersion
	}
	return nil
}

func scanFailure(err, missing error) error {
	switch {
	case errors.Is(err, restshared.ErrNotFound):
		return missing
	case errors.Is(err, clients.ErrScanningPaused):
		return err
	}
	return fmt.Errorf(string(constants.ErrImagesScannerFailed), ErrScannerFailed, err)
}

// dropLinks keeps only https links, which a page renders: the scanner parses untrusted images, so its answer is untrusted too.
func dropLinks(findings []imagedata.ScanFinding) {
	for i := range findings {
		if !strings.HasPrefix(findings[i].URL, constants.RegistryScheme+constants.RegistryURLSchemeSeparator) {
			findings[i].URL = constants.EmptyString
		}
	}
}

func (c *Collector) Findings(
	ctx context.Context, image imagedata.RegistryImage, query imagedata.ScanFindingsQuery,
) (*imagedata.ScanFindingsPage, error) {
	if err := c.askable(ctx, image.Repository, image.Digest); err != nil {
		return nil, err
	}
	page, err := c.settings.Scanner.Findings(ctx, image.Digest, query)
	if err != nil {
		return nil, scanFailure(err, ErrNotScanned)
	}
	// An empty page of a failed or unsupported version would read as no findings.
	if page.Summary.State != imagedata.ScanScanned {
		return nil, ErrNotScanned
	}
	page.Digest, page.Summary.Repository = image.Digest, image.Repository
	dropLinks(page.Items)
	return page, nil
}

func (c *Collector) ScanDiff(ctx context.Context, repository, a, b string) (*imagedata.ScanDiff, error) {
	if err := c.askable(ctx, repository, a, b); err != nil {
		return nil, err
	}
	diff, err := c.settings.Scanner.Diff(ctx, a, b)
	if err != nil {
		return nil, scanFailure(err, ErrNotScanned)
	}
	for _, group := range []*imagedata.ScanDiffGroup{&diff.Introduced, &diff.Resolved, &diff.Unchanged} {
		dropLinks(group.Items)
	}
	return diff, nil
}

// RequestScan reads the settings themselves, not their copy in Valkey: the scanner doesn't apply skipRegistries.
func (c *Collector) RequestScan(ctx context.Context, image imagedata.RegistryImage) error {
	if err := c.askable(ctx, image.Repository, image.Digest); err != nil {
		return err
	}
	conf, err := c.settings.Scanning(ctx)
	if err != nil {
		return fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	if !conf.Enabled {
		return clients.ErrScanningPaused
	}
	if skips(conf, image.Repository) {
		return ErrScanSkipped
	}
	if err := c.settings.Scanner.Scan(ctx, image); err != nil {
		return scanFailure(err, ErrNoScanVersion)
	}
	return nil
}
