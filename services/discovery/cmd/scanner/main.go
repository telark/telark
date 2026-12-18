package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/logger"
	"github.com/telark/telark/internal/rest/connectivity"
	rediscore "github.com/telark/telark/internal/x-ware/redis/core"
	redisinit "github.com/telark/telark/internal/x-ware/redis/init"
	"github.com/telark/telark/services/discovery/internal/scanner/api"
	"github.com/telark/telark/services/discovery/internal/scanner/config"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
	"github.com/telark/telark/services/discovery/internal/scanner/engine"
	"github.com/telark/telark/services/discovery/internal/scanner/process"
	"github.com/telark/telark/services/discovery/internal/scanner/pulls"
	"github.com/telark/telark/services/discovery/internal/scanner/scan"
	"github.com/telark/telark/services/discovery/internal/scanner/store"
)

func main() {
	lg := logger.GetLogger(constants.LoggerPrefix)
	if err := process.Hide(); err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrHide), err))
		os.Exit(constants.ExitFailure)
	}
	volume, err := store.Open(constants.DataDir)
	if err != nil {
		lg.Error(err.Error())
		os.Exit(constants.ExitFailure)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	trivy := engine.New(engine.Settings{
		Binary: constants.TrivyPath, CacheDir: volume.CacheDir(), TempDir: volume.TempDir(),
		DBRepository: config.DBRepository(), JavaRepository: config.JavaDBRepository(), MaxImageMB: config.MaxImageMB(),
		ImageTimeout: config.ImageTimeout(), MatchTimeout: constants.MatchTimeout, DBTimeout: constants.DownloadTimeout,
	})
	key := os.Getenv(imagedata.EnvScannerSigningKey)
	if key == constants.EmptyString {
		lg.Warn(string(constants.WarnSigningKey))
	}
	lg.Info(fmt.Sprintf(string(constants.InfoStart), constants.TrivyName, config.MaxImageMB(), config.ImageTimeout()))

	rdb := redisinit.NewClientWithRetry(ctx, func() (*goredis.Client, error) {
		c, err := rediscore.InitClient()
		if err != nil {
			return nil, err
		}
		return c.Client, nil
	}, redisinit.RetryConfig{}, lg)
	if rdb == nil {
		return
	}
	conn := connectivity.New(rdb)
	conn.Register(constants.ServiceID)
	ready := atomic.Bool{}
	broker := pulls.New()
	service := scan.New(scan.Settings{
		Redis: rdb, Engine: trivy, Store: volume, Tokens: broker, Logger: lg, TokenWait: constants.PullTokenWait,
		Block: constants.JobBlock, EngineName: constants.TrivyName,
	})
	server := api.NewServer(api.Settings{Scans: service, Reports: volume, Pulls: broker, SigningKey: key, Ready: ready.Load})
	go func() {
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			lg.Error(fmt.Sprintf(string(constants.ErrListener), err))
			stop()
		}
	}()
	ready.Store(true)
	conn.SetReady(constants.ServiceID, true)
	service.Run(ctx)

	shutdown, cancel := context.WithTimeout(context.Background(), constants.ShutdownTimeout)
	defer cancel()
	_ = server.Shutdown(shutdown)
}
