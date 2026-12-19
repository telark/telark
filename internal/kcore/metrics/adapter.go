package metrics

import (
	"fmt"

	"github.com/telark/telark/internal/kcore/constants"
)

func NewMetricsAdapter() (*MetricsAdapter, error) {
	client, err := InitMetricsClient()
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrFailedToInitializeMetricsClient), err)
	}

	return &MetricsAdapter{
		Client: client,
	}, nil
}

func GetAllPodMetrics(
	ma *MetricsAdapter,
	namespace, selector string,
	owned map[string]struct{},
) ([]*PodMetrics, error) {
	matchingPods, err := matchingPodMetrics(ma, namespace, selector, owned)
	if err != nil {
		return nil, err
	}

	if len(matchingPods) == constants.EmptySliceLength {
		return nil, fmt.Errorf(constants.ErrorFormatString,
			constants.ErrNoPodsFoundMatchingSelectors)
	}

	return matchingPods, nil
}

func matchingPodMetrics(
	ma *MetricsAdapter,
	namespace, selector string,
	owned map[string]struct{},
) ([]*PodMetrics, error) {
	if ma == nil || ma.Client == nil {
		return nil, fmt.Errorf(constants.ErrorFormatString, constants.ErrMetricsAdapterOrClientNil)
	}
	if !IsClientAvailable(ma.Client) {
		return nil, fmt.Errorf(constants.ErrorFormatString, constants.InfoMetricsAPIUnavailable)
	}

	podMetrics, err := ListPodMetrics(ma.Client, namespace, selector)
	if err != nil {
		return nil, fmt.Errorf(string(constants.InfoFailedToListPodMetrics), err)
	}

	var matchingPods []*PodMetrics
	for _, pm := range podMetrics {
		if _, ok := owned[pm.PodName]; ok {
			matchingPods = append(matchingPods, pm)
		}
	}
	return matchingPods, nil
}

func IsMetricsAvailable(ma *MetricsAdapter) bool {
	return IsClientAvailable(ma.Client)
}
