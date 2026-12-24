package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	// The image is FROM scratch, and repeating plans name IANA zones: the zone data ships in the binary.
	_ "time/tzdata"

	goredis "github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/api/clients/scanner"
	"github.com/telark/telark/internal/api/connectivity"
	dataerrors "github.com/telark/telark/internal/api/errors"
	imagedata "github.com/telark/telark/internal/api/images"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/plans"
	"github.com/telark/telark/internal/api/router"
	restserver "github.com/telark/telark/internal/api/server"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/internal/kcore/kubelet"
	kcoremetrics "github.com/telark/telark/internal/kcore/metrics"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/x-ware/async"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/internal/x-ware/cors"
	xwareredis "github.com/telark/telark/internal/x-ware/redis/stream"
	discoveryauthz "github.com/telark/telark/services/discovery/internal/authz"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	protectionctrl "github.com/telark/telark/services/discovery/internal/controllers/plans/protection"
	"github.com/telark/telark/services/discovery/internal/coordination"
	"github.com/telark/telark/services/discovery/internal/coordination/leadergate"
	"github.com/telark/telark/services/discovery/internal/core/applications/insights"
	"github.com/telark/telark/services/discovery/internal/core/images"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
	"github.com/telark/telark/services/discovery/internal/core/insightsindex"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection"
	"github.com/telark/telark/services/discovery/internal/discovery/listing"
	"github.com/telark/telark/services/discovery/internal/discovery/prewarm"
	"github.com/telark/telark/services/discovery/internal/handlers/cleanup/autoclean"
	imageshandler "github.com/telark/telark/services/discovery/internal/handlers/images"
	insightshandler "github.com/telark/telark/services/discovery/internal/handlers/insights"
	protectionhandler "github.com/telark/telark/services/discovery/internal/handlers/plans/protection"
	applicationhandler "github.com/telark/telark/services/discovery/internal/handlers/resources/applications"
	redishelper "github.com/telark/telark/services/discovery/internal/helpers/redis"
	sharedhelper "github.com/telark/telark/services/discovery/internal/helpers/shared"
	tcfghelper "github.com/telark/telark/services/discovery/internal/helpers/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/informers"
	"github.com/telark/telark/services/discovery/internal/queues"
	"github.com/telark/telark/services/discovery/internal/routes"
	"github.com/telark/telark/services/discovery/internal/startup"
	"github.com/telark/telark/services/discovery/internal/state"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

var (
	server          *http.Server
	lg              = logger.GetLogger(constants.LoggerPrefixDiscoveryManager)
	authzMiddleware func(http.Handler) http.Handler
	// Read once at startup; the plan engine, its routes and the insights plan list follow it.
	protectionPlansEnabled bool
	rbacEnabled            bool
	releasesEnabled        bool
	releaseValues          bool
	releaseHiding          *releases.Hiding
)

var (
	serviceCtx     context.Context
	serviceCancel  context.CancelFunc
	coordMu        sync.RWMutex
	coordBundle    *coordination.CoordinationBundle
	coordReplica   string
	queueConsumers queues.Consumers
)

func main() {
	if msg := startup.ValidateRendererRegistry(); msg != constants.EmptyString {
		lg.Error(msg)
		os.Exit(constants.ExitCodeFatal)
	}
	if err := readFeatures(); err != nil {
		lg.Error(err.Error())
		os.Exit(constants.ExitCodeFatal)
	}
	// A misconfigured authz layer must never degrade into an open API, so this
	// stops the process rather than serving without it.
	mw, err := newAuthzMiddleware()
	if err != nil {
		lg.Error(fmt.Sprintf(string(dataerrors.ErrAuthzInitFailed), err))
		os.Exit(constants.ExitCodeFatal)
	}
	authzMiddleware = mw

	async.Init()
	supervisorCtx, supervisorCancel := context.WithCancel(context.Background())
	defer supervisorCancel()
	go startSupervisor(supervisorCtx)
	startMainService()

	<-getQuitChannel()
	lg.Info(string(constants.SuccessServiceShuttingDown))

	waitForQueues := queueConsumers.Stop(constants.ApplyDrainTimeout)
	resignLeaderOnShutdown()
	async.Drain()
	cleanupConsumerOnShutdown()
	waitForQueues()
	if serviceCancel != nil {
		serviceCancel()
	}

	quit := getQuitChannel()
	if quit == nil {
		lg.Error(string(constants.ErrQuitChannelNotAvailable))
		lg.Error(string(constants.ErrGracefulShutdownFailed))
		return
	}

	select {
	case quit <- syscall.SIGTERM:
		lg.Info(string(constants.SuccessShutdownSignalSent))
	default:
		lg.Error(string(constants.ErrFailedSendShutdownSignal))
		lg.Error(string(constants.ErrGracefulShutdownFailed))
	}
}

func readFeatures() (err error) {
	if protectionPlansEnabled, err = config.ProtectionPlansEnabled(); err != nil {
		return err
	}
	if rbacEnabled, err = config.RBACEnabled(); err != nil {
		return err
	}
	releasesEnabled, err = config.ReleasesEnabled()
	if err != nil || !releasesEnabled {
		return err
	}
	releaseValues, err = config.ReleaseValuesStored()
	if err != nil {
		return err
	}
	releaseHiding, err = config.ReleaseHiding()
	return err
}

func newAuthzMiddleware() (func(http.Handler) http.Handler, error) {
	kube, err := k8sclient.InitKubernetesClient()
	if err != nil {
		return nil, err
	}
	// Another replica forwards a reset to the leader with its ServiceAccount token, which the API server judges.
	services, err := xauthz.NewServiceVerifierFromEnv(kube.AuthenticationV1().TokenReviews())
	if err != nil {
		return nil, err
	}
	return xauthz.NewFromEnv(discoveryauthz.NewResolver(), discoveryauthz.Requirements(rbacEnabled, protectionPlansEnabled),
		services, discoveryauthz.Callers())
}

func startMainService() {
	serviceCtx, serviceCancel = context.WithCancel(context.Background())
	redishelper.ResetBootstrapReady()
	newRouter := router.NewRouter(routes.Routes)
	// Registered on the router: mux middleware runs after route matching, which
	// is what makes the matched path template available to find the rule.
	newRouter.Use(authzMiddleware)
	corsHandler := cors.NewCORS()
	handler := corsHandler(newRouter)

	server = &http.Server{
		Addr:              constants.ColonSeparator + state.HealthCheckPort,
		Handler:           handler,
		ReadHeaderTimeout: constants.DefaultReadHeaderTimeout,
		ReadTimeout:       constants.DefaultReadTimeout,
		WriteTimeout:      constants.DefaultWriteTimeout,
		IdleTimeout:       constants.DefaultIdleTimeout,
	}

	go startServerWithRecovery(server)
	go startBootstrapWithRecovery()
	startup.EnsureTelarkConfigReadyAsync(serviceCtx)
	startup.PatchClusterVersionAsync(serviceCtx)
	tcfghelper.StartExcludedNamespacesSync(serviceCtx)
}

func startServerWithRecovery(server *http.Server) {
	defer func() {
		if r := recover(); r != nil {
			lg.Info(fmt.Sprintf(string(constants.SuccessServerRecovered), r, debug.Stack()))
			time.Sleep(constants.PanicRecoveryDelay)
			go startServerWithRecovery(server)
		}
	}()

	restserver.ListenAndSignal(server, getQuitChannel, lg)
}

func startBootstrapWithRecovery() {
	config.ApplyKubernetesRESTRateLimit()
	redishelper.ResetBootstrapReady()
	defer func() {
		if r := recover(); r != nil {
			lg.Error(fmt.Sprintf(string(constants.ErrBootstrapPanicRecovered), r))
			time.Sleep(constants.PanicRecoveryDelay)
			go startBootstrapWithRecovery()
		}
	}()

	ctx := bootstrapContext()
	rdb := redishelper.NewRedisClientWithRetry(ctx)
	if rdb == nil {
		return
	}
	conn := initConnectivity(rdb)
	replicaID := os.Getenv(constants.EnvReplicaID)
	queueConsumers.Start(rdb, replicaID)
	if strings.TrimSpace(replicaID) == constants.EmptyString {
		runStandaloneBootstrap(ctx, rdb, conn)
		return
	}
	startCoordinationBootstrap(ctx, rdb, conn, replicaID)
}

func startAutoCleanupIfEnabled(ctx context.Context, rdb *goredis.Client) {
	cfg := config.LoadAutoCleanupConfig()
	if !cfg.Enabled {
		return
	}
	kubeClient, err := k8sclient.InitKubernetesClient()
	if err != nil || kubeClient == nil {
		lg.Error(fmt.Sprintf(string(constants.ErrKubeClientInitFailed), err))
		return
	}
	detector := autoclean.NewDetector(cfg, rdb, clients.NewExporterClient(), kubeClient, leaderElectionForInformers)
	go detector.Run(ctx)
}

func startProtectionPlanLeaderGated(ctx context.Context, rdb *goredis.Client) {
	if !protectionPlansEnabled {
		return
	}
	kubeClient, err := k8sclient.InitKubernetesClient()
	if err != nil || kubeClient == nil {
		lg.Error(fmt.Sprintf(string(constants.ErrKubeClientInitFailed), err))
		return
	}
	svc, err := protection.BuildService(kubeClient, rdb, lg, rbacEnabled)
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrKubeClientInitFailed), err))
		return
	}
	protectionhandler.InitService(svc)
	ctrl := protectionctrl.NewController(svc, lg)
	leadergate.Start(ctx, ctrl, leaderElectionForInformers)
	interval, clamped := config.ReportCheckpointInterval()
	if clamped {
		lg.Warn(fmt.Sprintf(string(constants.WarnReportCheckpointClamped),
			constants.ReportCheckpointMinSec, constants.ReportCheckpointMaxSec))
	}
	lg.Info(fmt.Sprintf(string(constants.InfReportCheckpointInterval), interval))
	leadergate.Start(ctx, protectionctrl.NewCheckpointController(svc, lg, interval), leaderElectionForInformers)
}

func bootstrapContext() context.Context {
	if serviceCtx != nil {
		return serviceCtx
	}
	return context.Background()
}

func initConnectivity(rdb *goredis.Client) *connectivity.ConnectivityManager {
	conn := connectivity.New(rdb)
	connectivity.SetGlobal(conn)
	conn.Register(constants.ServiceIDDiscovery)
	return conn
}

func startDiscoveryWatchers(ctx context.Context, rdb *goredis.Client, replicaID string) {
	listing.InformersCache = informers.TryListResourcesInNamespaces
	listing.AppNamespacesCache = informers.AppNamespaces
	insights.Init(rdb, lg)
	startInsightsIndex(ctx, rdb)
	startImageInventory(ctx, rdb)
	startImageUsage(ctx, rdb)
	prewarm.PrewarmDiscovery(ctx, rdb)
	go informers.Run(ctx, informers.Config{
		RDB:          rdb,
		LeaderFn:     leaderElectionForInformers,
		ReplicaID:    replicaID,
		DiscoverApps: coordination.DiscoverApplications,
		RunPrewarmNS: coordination.RunPrewarmForNamespace,
		Releases:     releaseRecording(rdb, replicaID),
	})
}

// A missing signing key stops the recording alone: discovery goes on without it.
func releaseRecording(rdb *goredis.Client, replicaID string) *informers.Recording {
	if !releasesEnabled {
		return nil
	}
	recording, err := informers.NewRecording(rdb, replicaID, releaseHiding, releaseValues)
	if err != nil {
		lg.Error(err.Error())
	}
	return recording
}

func startInsightsIndex(ctx context.Context, rdb *goredis.Client) {
	idx := insightsindex.New(insightsindex.Settings{
		Refresh:    constants.InsightsIndexRefreshSec * time.Second,
		Resync:     constants.InsightsIndexResyncSec * time.Second,
		StaleAfter: constants.InsightsStaleAfterSec * time.Second,
		Notifier: &insightsindex.CriticalNotifier{
			ListUsers: clients.NewAuthzClient().GetAllUsers,
			Grants:    discoveryauthz.NewResolver().GrantsForUser,
			Excluded:  tcfghelper.ExcludedNamespaces,
			Emit:      clients.NewNotificationClient().Emit,
		},
	})
	insightshandler.InitIndex(idx)
	listPlans := noProtectionPlans
	if protectionPlansEnabled {
		listPlans = clients.NewProtectionPlanClient().List
	}
	go idx.Run(ctx, rdb, listPlans)
}

func noProtectionPlans() ([]plans.ProtectionPlan, error) {
	return nil, nil
}

func startImageInventory(ctx context.Context, rdb *goredis.Client) {
	kubeClient, err := k8sclient.InitKubernetesClient()
	if err != nil || kubeClient == nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnImagesKubeClient), err))
		return
	}
	interval, intervalClamped := config.ImagesInterval()
	retention, retentionClamped := config.ImagesRetention()
	settings := images.Settings{
		Kube: kubeClient, Redis: rdb, Excluded: tcfghelper.ExcludedNamespaces, Logger: lg, Interval: interval, Retention: retention,
		RegistrySecret: tcfghelper.RegistrySecret, ReaderAccount: config.RegistryReaderAccount(),
		Namespace: tcfghelper.OwnNamespace(), Applications: clients.NewExporterClient().GetAllApplications,
		Application: clients.NewExporterClient().GetApplicationByName,
	}
	if metrics, err := kcoremetrics.InitMetricsClient(); err == nil {
		settings.Metrics = metrics.Client
	}
	if config.ScannerEnabled() {
		settings.Scanning = tcfghelper.ImagesScanning
		settings.Scanner = clients.NewScannerClient(scanner.URL(), os.Getenv(imagedata.EnvScannerSigningKey))
	}
	collector := images.New(settings)
	imageshandler.InitService(collector)
	if interval == constants.ImagesIntervalOff {
		lg.Info(string(constants.InfImagesOff))
		return
	}
	if intervalClamped {
		lg.Warn(fmt.Sprintf(string(constants.WarnImagesIntervalClamped), constants.ImagesIntervalMinSec, constants.ImagesIntervalMaxSec))
	}
	if retentionClamped {
		lg.Warn(fmt.Sprintf(string(constants.WarnImagesRetentionClamped), constants.ImagesRetentionMinHours, constants.ImagesRetentionMaxHours))
	}
	lg.Info(fmt.Sprintf(string(constants.InfImagesSettings), interval, retention))
	leadergate.Start(ctx, collector, leaderElectionForInformers)
}

func startImageUsage(ctx context.Context, rdb *goredis.Client) {
	kubeClient, err := k8sclient.InitKubernetesClient()
	if err != nil || kubeClient == nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnImagesKubeClient), err))
		return
	}
	interval, clamped := config.ImagesUsageSample()
	warnUsageClamped(clamped, constants.EnvImagesUsageSampleSec, constants.ImagesUsageSampleMinSec, constants.ImagesUsageSampleMaxSec)
	hourly, clamped := config.ImagesUsageHourly()
	warnUsageClamped(clamped, constants.EnvImagesUsageHourlyDays, constants.ImagesUsageHourlyMinDays, constants.ImagesUsageHourlyMaxDays)
	daily, clamped := config.ImagesUsageDaily()
	warnUsageClamped(clamped, constants.EnvImagesUsageDailyDays, constants.ImagesUsageDailyMinDays, constants.ImagesUsageDailyMaxDays)
	series, clamped := config.ImagesUsageMaxSeries()
	warnUsageClamped(clamped, constants.EnvImagesUsageMaxSeries, constants.ImagesUsageSeriesMin, constants.ImagesUsageSeriesMax)
	settings := imageusage.Settings{
		Kube: kubeClient, Redis: rdb, Excluded: tcfghelper.ExcludedNamespaces, Logger: lg,
		Interval: interval, Hourly: hourly, Daily: daily, MaxSeries: series,
	}
	metrics, err := kcoremetrics.InitMetricsClient()
	if err != nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnImagesUsageNoMetrics), err))
		settings.Interval = constants.ImagesUsageOff
	} else {
		settings.Metrics = metrics.Client
	}
	settings.Kubelet = kubeletReader(kubeClient)
	sampler := imageusage.New(settings)
	imageshandler.InitUsage(sampler)
	if settings.Interval == constants.ImagesUsageOff {
		lg.Info(string(constants.InfImagesUsageOff))
		return
	}
	lg.Info(fmt.Sprintf(string(constants.InfImagesUsageSettings), interval, hourly, daily, series))
	leadergate.Start(ctx, sampler, leaderElectionForInformers)
}

// kubeletReader reads each kubelet with short-lived tokens of the kubelet reader ServiceAccount, never discovery's
// own, and, unless the chart turns it off, verifies its serving certificate against the cluster CA.
func kubeletReader(kube kubernetes.Interface) imageusage.Kubelet {
	account := config.KubeletReaderAccount()
	if account == constants.EmptyString {
		lg.Warn(string(constants.WarnImagesKubeletNoAccount))
		return nil
	}
	cfg, err := rest.InClusterConfig()
	if err != nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnImagesKubeletClient), err))
		return nil
	}
	insecure := config.KubeletInsecureTLS()
	if insecure {
		lg.Warn(string(constants.WarnImagesKubeletInsecure))
	}
	tokens := kubelet.NewTokens(kube, tcfghelper.OwnNamespace(), account)
	client, err := kubelet.NewClient(cfg, tokens, constants.UsageKubeletPort, insecure)
	if err != nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnImagesKubeletClient), err))
		return nil
	}
	return client
}

func warnUsageClamped(clamped bool, setting string, low, high int) {
	if clamped {
		lg.Warn(fmt.Sprintf(string(constants.WarnImagesUsageClamped), setting, low, high))
	}
}

func runStandaloneBootstrap(ctx context.Context, rdb *goredis.Client, conn *connectivity.ConnectivityManager) {
	lg.Error(string(constants.ErrHostnameNotSet))
	startDiscoveryWatchers(ctx, rdb, constants.EmptyString)
	startProtectionPlanLeaderGated(ctx, rdb)
	startAutoCleanupIfEnabled(ctx, rdb)
	conn.SetReady(constants.ServiceIDDiscovery, true)
	redishelper.SetBootstrapReady()
}

func startCoordinationBootstrap(
	ctx context.Context,
	rdb *goredis.Client,
	conn *connectivity.ConnectivityManager,
	replicaID string,
) {
	coord := coordination.NewCoordinationBundle(rdb, replicaID)

	err := coord.Stream.EnsureConsumerGroup(ctx, constants.StreamOperations, constants.ConsumerGroupName)
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrFailedEnsureConsumerGroup), err))
		startDiscoveryWatchers(ctx, rdb, replicaID)
		startProtectionPlanLeaderGated(ctx, rdb)
		redishelper.SetBootstrapReady()
		return
	}

	coordMu.Lock()
	coordBundle = coord
	coordReplica = replicaID
	coordMu.Unlock()

	startDiscoveryWatchers(ctx, rdb, replicaID)
	go coordination.RunPrewarmLeaderLoop(ctx, coord, replicaID, rdb)
	go coordination.RunConsumerWorker(ctx, coord, replicaID, rdb)
	go runReplicaHeartbeat(ctx, rdb, replicaID)

	applicationhandler.SetCoordinationBundle(coord, replicaID)
	protectionhandler.SetCoordinationBundle(coord)
	startProtectionPlanLeaderGated(ctx, rdb)
	startAutoCleanupIfEnabled(ctx, rdb)
	conn.SetReady(constants.ServiceIDDiscovery, true)
	redishelper.SetBootstrapReady()
}

func leaderElectionForInformers(ctx context.Context) bool {
	coordMu.RLock()
	bundle := coordBundle
	coordMu.RUnlock()
	if bundle == nil {
		return true
	}
	ok, err := bundle.Election.IsLeader(ctx)
	return err == nil && ok
}

var getQuitChannel = restserver.SignalQuit()

func startSupervisor(ctx context.Context) {
	ticker := time.NewTicker(state.HealthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !isServiceHealthy() {
				lg.Error(string(constants.ErrServiceHealthCheckFailed))
				restartService()
			}
		}
	}
}

func isServiceHealthy() bool {
	adr := sharedhelper.ConcatWithColon(state.HealthCheckHost, state.HealthCheckPort)
	conn, err := (&net.Dialer{Timeout: state.HealthCheckTimeout}).DialContext(context.Background(), "tcp", adr)
	if err != nil {
		return false
	}
	defer func() {
		if err := conn.Close(); err != nil {
			lg.Warn(fmt.Sprintf(string(constants.ErrFailedCloseHealthCheckConnection), err))
		}
	}()
	return true
}

var restartFailureCount = constants.DefaultInitValue

func restartService() {
	lg.Info(string(messages.SuccessStartingServer))

	if shouldSkipRestart() {
		return
	}

	shutdownExistingServices()
	time.Sleep(state.RestartDelay)
	startMainService()
}

func shouldSkipRestart() bool {
	restartFailureCount++
	if restartFailureCount > state.MaxRestartAttempts {
		lg.Error(string(constants.ErrTooManyRestartAttempts))
		return true
	}
	return false
}

func shutdownExistingServices() {
	shutdownHTTPServer()
	if serviceCancel != nil {
		serviceCancel()
	}
}

func shutdownHTTPServer() {
	if server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), state.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			lg.Error(fmt.Sprintf(string(constants.ErrFailedShutdownHTTPServer), err))
		}
	}
}

func resignLeaderOnShutdown() {
	coordMu.RLock()
	bundle := coordBundle
	coordMu.RUnlock()
	if bundle == nil || bundle.Election == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.CoordinationElectionResignTimeoutSec*time.Second)
	defer cancel()
	if err := bundle.Election.Resign(ctx); err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrElectionResignFailed), err))
		return
	}
	lg.Info(string(constants.LogElectionResignedOnShutdown))
}

func cleanupConsumerOnShutdown() {
	coordMu.RLock()
	bundle := coordBundle
	replica := coordReplica
	coordMu.RUnlock()

	if bundle == nil || replica == constants.EmptyString {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.CoordinationShutdownCleanupTimeoutSec*time.Second)
	defer cancel()

	reclaimAndRepublishPending(ctx, bundle, replica)

	err := bundle.Stream.DeleteConsumer(
		ctx,
		constants.StreamOperations,
		constants.ConsumerGroupName,
		replica,
	)
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrConsumerCleanupFailed), replica, err))
		return
	}
	lg.Info(fmt.Sprintf(string(constants.LogConsumerCleanedUp), replica))
}

func reclaimAndRepublishPending(
	ctx context.Context,
	coord *coordination.CoordinationBundle,
	replicaID string,
) {
	pending, err := coord.Stream.ClaimStale(
		ctx,
		constants.StreamOperations,
		constants.ConsumerGroupName,
		replicaID,
		constants.ZeroDuration,
		xwareredis.StreamStaleClaimMaxCount,
	)
	if err != nil || len(pending) == constants.DefaultInitValue {
		return
	}
	for _, msg := range pending {
		attempts := constants.DefaultInitValue
		if v, ok := msg.Values[constants.StreamMsgFieldAttempts]; ok {
			if s, ok := v.(string); ok {
				attempts, _ = strconv.Atoi(s)
			}
		}
		_, _ = coord.Stream.Publish(ctx, constants.StreamOperations, coordination.GenerateMsgPayload(
			coordination.MsgField(msg, constants.StreamMsgFieldAppName),
			coordination.MsgField(msg, constants.StreamMsgFieldNamespace),
			coordination.MsgField(msg, constants.StreamMsgFieldCycleID),
			coordination.MsgField(msg, constants.StreamMsgFieldOperation),
			coordination.MsgField(msg, constants.StreamMsgFieldEnqueuedAt),
			attempts+constants.DefaultAddValue,
		))
		_ = coord.Stream.Ack(ctx, constants.StreamOperations, constants.ConsumerGroupName, msg.ID)
	}
}

func runReplicaHeartbeat(ctx context.Context, rdb *goredis.Client, replicaID string) {
	addr := os.Getenv(constants.EnvPodIP)
	coordination.AdvertiseReplica(ctx, rdb, replicaID, addr)
	ticker := time.NewTicker(xwareredis.ReplicaHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			coordination.AdvertiseReplica(ctx, rdb, replicaID, addr)
		case <-ctx.Done():
			return
		}
	}
}
