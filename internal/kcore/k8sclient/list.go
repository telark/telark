package k8sclient

import (
	"context"
	"fmt"
	"time"

	dataerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/kcore/resilience"
	"k8s.io/client-go/kubernetes"
)

func List[L, T any](
	limit time.Duration,
	list func(context.Context, *kubernetes.Clientset) (L, error),
	items func(L) []T,
	errFormat dataerrors.Error,
	args ...any,
) ([]T, error) {
	client, err := InitKubernetesClient()
	if err != nil {
		return nil, err
	}

	ctx, cancel := resilience.ContextWithTimeoutCause(limit)
	defer cancel()

	result, err := list(ctx, client)
	if err != nil {
		// errFormat takes the caller's args first and the error last.
		GetLogger().Error(fmt.Sprintf(string(errFormat), append(args, err)...))
		return nil, err
	}
	return items(result), nil
}
