package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	goredis "github.com/redis/go-redis/v9"
	dataerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/router"
	restserver "github.com/telark/telark/internal/api/server"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/internal/x-ware/cors"
	"github.com/telark/telark/services/auth/internal/authrequest"
	authauthz "github.com/telark/telark/services/auth/internal/authz"
	"github.com/telark/telark/services/auth/internal/config"
	"github.com/telark/telark/services/auth/internal/constants"
	cleanupctrl "github.com/telark/telark/services/auth/internal/controllers/cleanup"
	coordcleanup "github.com/telark/telark/services/auth/internal/coordination/cleanup"
	cleanuphandler "github.com/telark/telark/services/auth/internal/handlers/cleanup"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	oidchelper "github.com/telark/telark/services/auth/internal/helpers/oidc"
	redishelper "github.com/telark/telark/services/auth/internal/helpers/redis"
	"github.com/telark/telark/services/auth/internal/helpers/webauthn"
	"github.com/telark/telark/services/auth/internal/ratelimit"
	"github.com/telark/telark/services/auth/internal/routes"
)

var (
	server         *http.Server
	serverMutex    sync.RWMutex
	getQuitChannel = restserver.SignalQuit()
	lg             = logger.GetLogger(constants.LoggerPrefixAuthService)
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrFailedLoadConfig), err))
		os.Exit(constants.ExitCodeError)
	}

	if err := config.LoadCapabilities(); err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrFailedLoadConfig), err))
		os.Exit(constants.ExitCodeError)
	}
	rbacEnabled := config.GetCapabilities().RBAC

	if rbacEnabled {
		if _, err := config.LoadBootstrapConfig(); err != nil {
			lg.Error(fmt.Sprintf(string(constants.ErrFailedLoadBootstrapConfig), err))
			os.Exit(constants.ExitCodeError)
		}
		if !oidchelper.TrustFilePresent() {
			lg.Info(fmt.Sprintf(string(constants.InfOIDCTrustFileMissing), config.OIDCTrustFile()))
		}
	}

	if err := webauthn.InitWebAuthn(&cfg.WebAuthn); err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrWebAuthnSetupFailed), err))
		os.Exit(constants.ExitCodeError)
	}

	rdb := redishelper.NewRedisClientWithRetry(context.Background())
	if rdb == nil {
		lg.Error(string(constants.ErrRedisClientUnavailable))
		os.Exit(constants.ExitCodeError)
	}
	lg.Info(string(constants.SuccessRedisConnected))
	authhelper.InitAsyncWorker()

	requestsCtx, stopRequests := context.WithCancel(context.Background())
	if rbacEnabled {
		startCleanupSystem(rdb)
		go authrequest.Start(requestsCtx)
	}

	// No service calls auth, so it verifies no service token and refuses each one.
	authzMiddleware, err := xauthz.NewFromEnv(authauthz.NewResolver(), authauthz.Requirements(rbacEnabled), nil, nil)
	if err != nil {
		lg.Error(fmt.Sprintf(string(dataerrors.ErrAuthzInitFailed), err))
		os.Exit(constants.ExitCodeError)
	}

	startMainService(cfg, authzMiddleware)

	<-getQuitChannel()
	lg.Info(string(constants.SuccessServiceShuttingDown))
	stopRequests()

	gracefulShutdown(cfg)
}

func startMainService(cfg *config.Config, authzMiddleware func(http.Handler) http.Handler) {
	newRouter := router.NewRouter(routes.Routes)

	// Registered on the router: mux middleware runs after route matching, which
	// is what makes the matched path template available to find the rule.
	newRouter.Use(authzMiddleware)
	// After authz, so a start authz refuses (a cross-site form, for one) spends no client's attempts.
	newRouter.Use(ratelimit.New())

	corsHandler := cors.NewCORS()
	handler := corsHandler(newRouter)

	srv := &http.Server{
		Addr:              constants.ColonSeparator + cfg.Service.Port,
		Handler:           handler,
		ReadHeaderTimeout: cfg.Service.ReadHeaderTimeout,
		ReadTimeout:       cfg.Service.ReadTimeout,
		WriteTimeout:      cfg.Service.WriteTimeout,
		IdleTimeout:       cfg.Service.IdleTimeout,
	}

	serverMutex.Lock()
	server = srv
	serverMutex.Unlock()

	go startServerWithRecovery(srv, cfg.Service.Port)
}

var panicRecoveryAttempts int

func startServerWithRecovery(server *http.Server, port string) {
	defer func() {
		if r := recover(); r != nil {
			panicRecoveryAttempts++
			if panicRecoveryAttempts >= constants.MaxPanicRecoveryAttempts {
				lg.Error(fmt.Sprintf(
					string(constants.ErrMaxPanicRecoveryAttemptsReached), constants.MaxPanicRecoveryAttempts,
				))
				quit := getQuitChannel()
				if quit != nil {
					select {
					case quit <- syscall.SIGTERM:
					default:
					}
				}
				return
			}
			lg.Error(fmt.Sprintf(string(constants.ErrServerPanicRecovered), r, debug.Stack()))
			time.Sleep(constants.PanicRecoveryDelay)
			go startServerWithRecovery(server, port)
		}
	}()

	lg.Info(fmt.Sprintf(string(constants.SuccessServiceStarted), port))
	restserver.ListenAndSignal(server, getQuitChannel, lg)
}

func gracefulShutdown(cfg *config.Config) {
	if getQuitChannel() == nil {
		lg.Error(string(constants.ErrQuitChannelNotAvailable))
		return
	}

	serverMutex.RLock()
	srv := server
	serverMutex.RUnlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), cfg.Service.ShutdownTimeout)
		defer cancel()

		if err := srv.Shutdown(ctx); err != nil {
			lg.Error(fmt.Sprintf(string(constants.ErrFailedShutdownHTTPServer), err))
		} else {
			lg.Info(string(constants.LogHTTPServerShutdownSuccess))
		}
	}

	oidchelper.StopJWKSRefresh()
	authhelper.DrainAsyncWorker()
	if cleanupSystemCancel != nil {
		cleanupSystemCancel()
	}
}

var cleanupSystemCancel context.CancelFunc

func startCleanupSystem(rdb *goredis.Client) {
	if rdb == nil {
		lg.Error(string(constants.ErrRedisClientUnavailable))
		return
	}
	cfg := config.LoadCleanupConfig()
	targets := cleanupctrl.DefaultTargets()
	reconciler := cleanupctrl.NewReconciler(cfg, targets, logger.GetLogger(constants.LoggerPrefixCleanup))

	ctx, cancel := context.WithCancel(context.Background())
	cleanupSystemCancel = cancel

	system, err := coordcleanup.Bootstrap(ctx, rdb, cfg, reconciler, nil, replicaID(), cfg.ReconcileTick)
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrCleanupBootstrapFailed), err))
		return
	}
	cleanuphandler.InitIngress(system.Ingress)
	go system.LeaderLoop.Run(ctx)
}

func replicaID() string {
	if id := os.Getenv(constants.EnvReplicaID); id != constants.EmptyString {
		return id
	}
	return constants.StandaloneReplicaID
}
