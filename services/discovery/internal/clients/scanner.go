package clients

import (
	"context"
	"errors"
	"net/http"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/rest/clients/scanner"
	"github.com/telark/telark/internal/rest/clients/shared"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var ErrScanningPaused = errors.New(string(constants.ErrImagesScanPaused))

type ScannerClient struct {
	client *scanner.Client
}

func NewScannerClient(url, key string) *ScannerClient {
	return &ScannerClient{client: scanner.New(url, key)}
}

func (c *ScannerClient) Findings(
	ctx context.Context, digest string, query imagedata.ScanFindingsQuery,
) (*imagedata.ScanFindingsPage, error) {
	page, err := c.client.Findings(ctx, digest, query)
	return page, scannerError(err)
}

func (c *ScannerClient) Diff(ctx context.Context, a, b string) (*imagedata.ScanDiff, error) {
	diff, err := c.client.Diff(ctx, a, b)
	return diff, scannerError(err)
}

func (c *ScannerClient) Scan(ctx context.Context, image imagedata.RegistryImage) error {
	return scannerError(c.client.Scan(ctx, image))
}

// scannerError keeps only what the scanner's 404 and 409 mean: its own words never reach a caller.
func scannerError(err error) error {
	var refused *scanner.StatusError
	if errors.As(err, &refused) {
		switch refused.Status {
		case http.StatusNotFound:
			return shared.ErrNotFound
		case http.StatusConflict:
			return ErrScanningPaused
		}
	}
	return err
}
