package scan

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/x-ware/redis/stream"
	"github.com/telark/telark/services/discovery/internal/scanner/engine"
	"github.com/telark/telark/services/discovery/internal/scanner/store"
)

type (
	Logger interface {
		Info(msg string)
		Warn(msg string)
	}

	// Engine is all the scanner asks of a vulnerability scanner, so another one can replace Trivy.
	Engine interface {
		SBOM(ctx context.Context, image imagedata.RegistryImage, token, out string) error
		Match(ctx context.Context, sbom string) (*engine.Result, error)
		Refresh(ctx context.Context) error
		DatabaseAt() int64
	}

	Tokens interface {
		Ask(ctx context.Context, repository string, wait time.Duration) string
	}

	Settings struct {
		Redis     *goredis.Client
		Engine    Engine
		Store     *store.Store
		Tokens    Tokens
		Logger    Logger
		TokenWait time.Duration
		// How long one read of the stream blocks, and the pause after a Valkey failure.
		Block time.Duration
		// The engine's name and version, for images:scanmeta.
		EngineName string
	}

	Service struct {
		settings Settings
		stream   *stream.StreamClient
		nextAt   time.Time
	}
)
