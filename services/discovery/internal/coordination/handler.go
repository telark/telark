package coordination

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/redis/go-redis/v9"
	applicationmodel "github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/services/discovery/internal/constants"
	serviceapp "github.com/telark/telark/services/discovery/internal/core/applications/core"
	"github.com/telark/telark/services/discovery/internal/discovery/listing"
	"github.com/telark/telark/services/discovery/internal/discovery/prewarm"
	discoveryshared "github.com/telark/telark/services/discovery/internal/discovery/shared"
	tcfghelper "github.com/telark/telark/services/discovery/internal/helpers/telarkconfig"
)

var errUnexpectedResponseData = errors.New("unexpected response data type")

func executeHandler(
	ctx context.Context,
	rdb *redis.Client,
	namespace string,
	appName string,
	operation string,
) error {
	switch operation {
	case constants.OperationTypePrewarm:
		return executePrewarmHandler(ctx, rdb, namespace, appName)
	default:
		return fmt.Errorf(string(constants.ErrUnknownOperation), operation)
	}
}

func RunPrewarmForNamespace(ctx context.Context, rdb *redis.Client, namespace string) error {
	return executePrewarmHandler(ctx, rdb, namespace, constants.EmptyString)
}

func executePrewarmHandler(ctx context.Context, rdb *redis.Client, namespace string, appName string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if isNamespaceExcluded(namespace, tcfghelper.FetchExcludedNamespaces(ctx)) {
		return nil
	}

	namespaces := []string{namespace}
	if appName != constants.EmptyString {
		namespaces = listing.AppNamespaces(ctx, appName, namespaces)
	}
	resources, err := listing.Resources(ctx, namespaces)
	if err != nil {
		return err
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	inputs := discoveryshared.ToDerivationInputs(resources)
	opts := prewarm.BuildPrewarmApplicationOptions()
	if appName != constants.EmptyString {
		opts = prewarm.BuildPrewarmApplicationOptionsForApp(appName)
	} else {
		opts.GetStoredApplication = storedIfOnlyIn(ctx, namespace, opts.GetStoredApplication)
	}
	resp := serviceapp.GetApplications(ctx, rdb, inputs, opts)

	if _, ok := resp.Data.(applicationmodel.ResponseData); !ok {
		return errUnexpectedResponseData
	}
	return nil
}

// An app with objects in other namespaces is left to its per-app job, which lists
// them all; decided once per app so the build and diff lookups cannot disagree.
func storedIfOnlyIn(
	ctx context.Context,
	namespace string,
	lookup func(string) (*applicationmodel.Application, error),
) func(string) (*applicationmodel.Application, error) {
	spans := make(map[string]bool)
	return func(name string) (*applicationmodel.Application, error) {
		elsewhere, decided := spans[name]
		if !decided {
			elsewhere = len(listing.AppNamespaces(ctx, name, []string{namespace})) > constants.DefaultAddValue
			spans[name] = elsewhere
		}
		if elsewhere {
			return nil, serviceapp.ErrNotJobTarget
		}
		return lookup(name)
	}
}

func isNamespaceExcluded(ns string, excluded []string) bool {
	return slices.Contains(excluded, ns)
}
