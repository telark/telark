package api

import (
	"context"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
)

type (
	Scans interface {
		Queue(ctx context.Context, image imagedata.RegistryImage) (bool, error)
		Config(ctx context.Context) (telarkconfig.ScanningConfig, error)
	}

	Reports interface {
		Report(digest string) (*imagedata.ScanReport, error)
	}

	Pulls interface {
		Waiting() []string
		Answer(given imagedata.ScanPullToken) bool
	}

	Settings struct {
		Scans      Scans
		Reports    Reports
		Pulls      Pulls
		SigningKey string
		Ready      func() bool
	}

	server struct {
		settings Settings
		verifier *xauthz.RequestVerifier
	}

	page struct {
		offset   int
		limit    int
		severity string
	}
)
