package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	// The image is FROM scratch, and repeating plans name IANA zones: the zone data ships in the binary.
	_ "time/tzdata"

	goredis "github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/api/connectivity"
	dataerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/router"
	restserver "github.com/telark/telark/internal/api/server"
	globalshared "github.com/telark/telark/internal/api/shared"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/internal/x-ware/async"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/internal/x-ware/cors"
	rediscore "github.com/telark/telark/internal/x-ware/redis/core"
	redisinit "github.com/telark/telark/internal/x-ware/redis/init"
	"github.com/telark/telark/services/exporter/internal/authrequests"
	exporterauthz "github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/config"
	"github.com/telark/telark/services/exporter/internal/constants"
	reportsexp "github.com/telark/telark/services/exporter/internal/exporters/reports"
	snapshotexp "github.com/telark/telark/services/exporter/internal/exporters/snapshot"
	"github.com/telark/telark/services/exporter/internal/informers"
	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
	"github.com/telark/telark/services/exporter/internal/membership"
	exprdb "github.com/telark/telark/services/exporter/internal/redis"
	notifstorage "github.com/telark/telark/services/exporter/internal/redis/notifications"
	"github.com/telark/telark/services/exporter/internal/releases/runner"
	"github.com/telark/telark/services/exporter/internal/routes"
	"github.com/telark/telark/services/exporter/internal/startup"
	"github.com/telark/telark/services/exporter/internal/utils/performance"
	snaputil "github.com/telark/telark/services/exporter/internal/utils/snapshot"
	"k8s.io/client-go/kubernetes"
)

var (
	lg = logger.GetLogger(constants.PrefixMain)
	// Package level so a failed listener can signal shutdown from the goroutine
	// serving it, rather than leaving the process alive with no listener.
	getQuitChannel = restserver.SignalQuit()
)

func main() {
	config.ApplyKubernetesRESTRateLimit()
	initSnapshotsConfig()
	initReportsConfig()
	envmanager.InitBootstrapAdmin()
	releaseSettings, err := initFeatures()
	if err != nil {
		lg.Error(err.Error())
		os.Exit(constants.ExitCodeFailure)
	}
	if !envmanager.ProtectionPlansEnabled() {
		if err := startup.RefuseLivePlans(); err != nil {
			lg.Error(err.Error())
			os.Exit(constants.ExitCodeFailure)
		}
	}
	optimizer := performance.NewOptimizer(initConnectivity())
	startup.SeedTelarkConfig()
	if err := prepareAccounts(optimizer); err != nil {
		lg.Error(err.Error())
		os.Exit(constants.ExitCodeFailure)
	}
	async.Init()
	gcCtx, stopGC := context.WithCancel(context.Background())
	go snapshotexp.StartSnapshotGC(gcCtx)
	if envmanager.ProtectionPlansEnabled() {
		go reportsexp.StartReportsGC(gcCtx)
	}
	go snaputil.StartStorageStatsRefresher(gcCtx)
	startInformers(gcCtx, optimizer)
	if envmanager.RBACEnabled() {
		go informers.StartAuthRequests(gcCtx)
		go authrequests.StartCleanup(gcCtx)
		go membership.Reconcile(gcCtx, optimizer)
	}
	notifHub := notifstorage.NewHub(exprdb.Get())
	go notifHub.Run(gcCtx)

	server, recorder, err := startServing(optimizer, notifHub, &releaseSettings)
	if err != nil {
		lg.Error(err.Error())
		os.Exit(constants.ExitCodeFailure)
	}
	waitForShutdown(server, recorder)
	stopGC()
	async.Drain()
	optimizer.Close()
	lg.Warn(string(constants.InfServerExitedGracefully))
}

func initFeatures() (envmanager.ReleaseSettings, error) {
	releaseSettings, err := envmanager.ReadReleases()
	return releaseSettings, errors.Join(err, envmanager.InitAuthRequestWait(), envmanager.InitAuthRequestRetention(),
		envmanager.InitDeviceBoundOnly(), envmanager.InitSessionExpiry(), envmanager.InitProtectionPlansEnabled(), envmanager.InitRBACEnabled())
}

// The watch-fed mirrors the exporter answers from: until one synced, its readers ask the apiserver.
func startInformers(ctx context.Context, optimizer *performance.Optimizer) {
	go informers.StartApplications(ctx, func() { optimizer.BumpListGeneration(constants.ResourceApplication) })
	go informers.StartSessions(ctx)
	go informers.StartTelarkConfig(ctx)
}

// At every start rather than as a one-time step, so a second marked account never outlives a restart.
func seedBootstrap(optimizer *performance.Optimizer) {
	if err := bootstrap.PinEnrolled(optimizer); err != nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnBootstrapReconcileFailed), err))
	}
	if err := bootstrap.SeedAnchor(); err != nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnBootstrapAnchorFailed), err))
	}
}

func newAuthzMiddleware(kube kubernetes.Interface) (func(http.Handler) http.Handler, error) {
	// The verdict on a caller's ServiceAccount token is the API server's, asked through TokenReview.
	services, err := xauthz.NewServiceVerifierFromEnv(kube.AuthenticationV1().TokenReviews())
	if err != nil {
		return nil, err
	}
	return xauthz.NewFromEnv(exporterauthz.NewResolver(), exporterauthz.Requirements(envmanager.RBACEnabled(), envmanager.ProtectionPlansEnabled()),
		services, exporterauthz.Callers())
}

func initSnapshotsConfig() {
	snapshotsPath := envmanager.InitSnapshotsPath()
	lg.Info(fmt.Sprintf(string(constants.InfSnapshotsPathConfigured), snapshotsPath))
	for _, scope := range envmanager.GetSnapshotScopes() {
		if err := os.MkdirAll(envmanager.GetSnapshotsScopeRoot(scope.Name), constants.SnapshotDirPerm); err != nil {
			lg.Error(fmt.Sprintf(string(constants.ErrSnapshotScopeRootCreateFailed), scope.Name, err))
		}
	}
	maxSnapVersions := envmanager.InitSnapshotsMaxVersions()
	lg.Info(fmt.Sprintf(string(constants.InfSnapshotsMaxVersionsConfigured), maxSnapVersions))
	lg.Info(fmt.Sprintf(string(constants.InfSnapshotGCIntervalConfigured), envmanager.InitSnapshotGCInterval()))
	lg.Info(fmt.Sprintf(string(constants.InfSnapshotStatsRefreshConfigured), envmanager.InitSnapshotStatsRefreshInterval()))
	lg.Info(fmt.Sprintf(
		string(constants.InfSnapshotsPVCConfigured),
		envmanager.GetSnapshotsPVCNamespace(),
		envmanager.GetSnapshotsPVCName(),
	))
}

func initReportsConfig() {
	reportsPath := envmanager.InitReportsPath()
	lg.Info(fmt.Sprintf(string(constants.InfReportsPathConfigured), reportsPath))
	plansRoot := filepath.Join(reportsPath, constants.ReportsPlansSubdir)
	if err := os.MkdirAll(plansRoot, constants.SnapshotDirPerm); err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrReportsRootCreateFailed), plansRoot, err))
	}
}

func initConnectivity() *goredis.Client {
	rdb := redisinit.NewClientWithRetry(
		context.Background(),
		func() (*goredis.Client, error) {
			c, err := rediscore.InitClient()
			if err != nil {
				return nil, err
			}
			return c.Client, nil
		},
		redisinit.RetryConfig{},
		lg,
	)
	if rdb == nil {
		return nil
	}
	exprdb.Set(rdb)
	conn := connectivity.New(rdb)
	connectivity.SetGlobal(conn)
	conn.Register("exporter")
	conn.SetReady("exporter", true)
	return rdb
}

func startServer(
	optimizer *performance.Optimizer,
	notifHub *notifstorage.Hub,
	authzMiddleware func(http.Handler) http.Handler,
) *http.Server {
	rt := router.NewRouter(routes.InitRoutes(optimizer, notifHub))
	// Registered on the router rather than wrapped around it: mux middleware
	// runs after route matching, which is what makes the matched path template
	// available to derive the route's requirement.
	rt.Use(authzMiddleware)
	corsHandler := cors.NewCORS()
	handler := corsHandler(rt)

	server := &http.Server{
		Addr:           fmt.Sprintf(":%d", constants.DefaultPort),
		Handler:        handler,
		ReadTimeout:    constants.ServerReadTimeout,
		WriteTimeout:   constants.ServerWriteTimeout,
		IdleTimeout:    constants.ServerIdleTimeout,
		MaxHeaderBytes: constants.MaxHeaderBytes,
	}
	// Shutdown waits for open requests, and a notification stream never ends on its own.
	server.RegisterOnShutdown(notifHub.Close)

	lg.Info(string(constants.InfServerStarting))
	go restserver.ListenAndSignal(server, getQuitChannel, lg)
	return server
}

// Without releases there is no runner, and nothing of theirs is opened.
func startServing(
	optimizer *performance.Optimizer, notifHub *notifstorage.Hub, releaseSettings *envmanager.ReleaseSettings,
) (*http.Server, *runner.Runner, error) {
	kube, err := k8sclient.InitKubernetesClient()
	if err != nil {
		return nil, nil, fmt.Errorf(string(dataerrors.ErrAuthzInitFailed), err)
	}
	authzMiddleware, err := newAuthzMiddleware(kube)
	if err != nil {
		return nil, nil, fmt.Errorf(string(dataerrors.ErrAuthzInitFailed), err)
	}
	var recorder *runner.Runner
	if releaseSettings.Enabled {
		recorder = runner.Start(releaseSettings.Runner(kube.CoreV1().Secrets(globalshared.ReleaseNamespace()), exprdb.Get()))
	}
	return startServer(optimizer, notifHub, authzMiddleware), recorder, nil
}

func stopReleases(recorder *runner.Runner) {
	if recorder == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.ReleasesStopTimeout)
	defer cancel()
	if err := recorder.Stop(ctx); err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrReleasesStopTimedOut), err))
	}
}

func waitForShutdown(server *http.Server, recorder *runner.Runner) {
	<-getQuitChannel()

	lg.Warn(string(constants.InfServerShuttingDown))
	// Next to the server: its open requests may take all of their own time.
	var stopping sync.WaitGroup
	stopping.Go(func() { stopReleases(recorder) })
	defer stopping.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), constants.ServerShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		lg.Error(fmt.Sprintf(string(constants.InfServerForcedShutdown), err))
	}
}

// RBAC mode removes the password admin before the bootstrap account starts; single-admin mode
// needs the built-in Admin role before it seeds the admin user.
func prepareAccounts(optimizer *performance.Optimizer) error {
	if !envmanager.RBACEnabled() {
		startup.SeedBuiltins()
		return startup.PrepareSingleAdmin()
	}
	if err := startup.RemoveSingleAdmin(); err != nil {
		return err
	}
	seedBootstrap(optimizer)
	startup.SeedBuiltins()
	return nil
}
