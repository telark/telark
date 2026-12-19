package protection

import (
	"context"
	"os"
	"slices"
	"strconv"

	"github.com/redis/go-redis/v9"
	kcorek8s "github.com/telark/telark/internal/kcore/k8sclient"
	kcorecore "github.com/telark/telark/internal/kcore/resources/core"
	xwareredis "github.com/telark/telark/internal/x-ware/redis/stream"
	discoveryauthz "github.com/telark/telark/services/discovery/internal/authz"
	"github.com/telark/telark/services/discovery/internal/clients"
	dconfig "github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/applications"
	protpolicies "github.com/telark/telark/services/discovery/internal/core/plans/protection/policies"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection/reports"
	"k8s.io/client-go/kubernetes"
)

func BuildService(kubeClient *kubernetes.Clientset, rdb *redis.Client, logger Logger, rbacEnabled bool) (*Service, error) {
	dyn, err := kcorek8s.InitDynamicClient()
	if err != nil {
		return nil, err
	}
	mapper := kcorek8s.NewDeferredRESTMapper(kubeClient)
	applier := protpolicies.NewApplier(dyn, mapper)
	resolver := applications.NewRedisResolver(rdb, applications.NewClusterClaimReader(dyn))
	exporter := clients.NewProtectionPlanClient()

	// Own client budget: the checkpoint burst on leadership must never starve the applier.
	reportsDyn, err := kcorek8s.NewDynamicClientWithRateLimit(constants.RollbackK8sClientQPS, constants.RollbackK8sClientBurst)
	if err != nil {
		return nil, err
	}
	checkpointEvery, _ := dconfig.ReportCheckpointInterval()
	gen := reports.NewGenerator(
		clients.NewReportClient(), reportsDyn, resolver, rdb, logger, reportMaxViolations(), checkpointEvery,
	)
	notifier := &ApprovalNotifier{
		ListUsers:   clients.NewAuthzClient().GetAllUsers,
		Grants:      discoveryauthz.NewResolver().GrantsForUser,
		Emit:        clients.NewNotificationClient().Emit,
		Requirement: discoveryauthz.ApprovePlanRequirement(),
		Logger:      logger,
	}
	svc := NewService(ServiceDeps{
		Applier:        applier,
		ResolveApps:    resolver,
		Exporter:       exporter,
		Dyn:            dyn,
		ListNamespaces: ListClusterNamespaces,
		Reports:        gen,
		Logger:         logger,
		Notifier:       notifier,
		Presence:       protpolicies.NewPresence(kubeClient.Discovery()),
		SingleAdmin:    !rbacEnabled,
	})
	svc.environments = clients.NewCategoryClient().PlanEnvironmentRefs
	if rdb != nil {
		svc.names = NewNameLocks(xwareredis.NewLockClient(rdb))
	}
	return svc, nil
}

func reportMaxViolations() int {
	n, err := strconv.Atoi(os.Getenv(constants.EnvReportMaxViolations))
	if err != nil || n <= constants.DefaultInitValue {
		return constants.DefaultReportMaxViolations
	}
	return n
}

func ListClusterNamespaces(context.Context) ([]string, error) {
	list, err := kcorecore.GetAllNamespaces()
	if err != nil {
		return nil, err
	}
	out := make([]string, constants.DefaultInitValue, len(list))
	for i := range list {
		out = append(out, list[i].Name)
	}
	slices.Sort(out)
	return out, nil
}
