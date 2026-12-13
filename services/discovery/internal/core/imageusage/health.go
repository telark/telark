package imageusage

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

type cost struct {
	reason string
	points int
}

var confidenceCost = map[string]int{
	constants.UsageConfidenceHigh: constants.HealthCostHigh, constants.UsageConfidenceMedium: constants.HealthCostMedium,
	constants.UsageConfidenceLow: constants.HealthCostLow,
}

// score writes the health of each version sampled this hour, over its last day and every workload that ran it, and
// each repository's lowest. The key is replaced whole, so a version no pod runs any more leaves it.
func (s *Sampler) score(ctx context.Context, now time.Time, ids []string, comparisons []Comparison) error {
	versions := map[string][]series{}
	for _, id := range ids {
		if parsed, ok := parseSeries(id); ok {
			key := imagedata.RegistryField(parsed.repository, parsed.digest)
			versions[key] = append(versions[key], parsed)
		}
	}
	hours := make([]string, constants.UsageHealthHours)
	for i := range hours {
		hours[i] = field(s.hour - int64(i))
	}
	scores, lowest := map[string]any{}, map[string]imagedata.Health{}
	for _, key := range slices.Sorted(maps.Keys(versions)) {
		side := versions[key]
		hourly, extras, _, err := s.history(ctx, side, hours)
		if err != nil {
			return err
		}
		summary := summarizeSide(attach(pick(hourly, everything), extras), len(side))
		if summary.Hours < constants.UsageHealthMinHours {
			continue
		}
		health := grade(&summary, regressions(comparisons, side[constants.DefaultInitValue]))
		health.At = now.Unix()
		health.CPU = &imagedata.Spread{Median: summary.CPU.Median, P95: summary.CPU.P95}
		health.Memory = &imagedata.Spread{Median: summary.Memory.Median, P95: summary.Memory.P95}
		scores[key] = encodeHealth(health)
		repository := side[constants.DefaultInitValue].repository
		if low, ok := lowest[repository]; !ok || health.Score < low.Score {
			lowest[repository] = health
		}
	}
	for repository, health := range lowest {
		// A repository's spread would mix its versions'.
		health.CPU, health.Memory = nil, nil
		scores[repository] = encodeHealth(health)
	}
	pipe := s.settings.Redis.TxPipeline()
	pipe.Del(ctx, imagedata.UsageHealthKey)
	if len(scores) > constants.DefaultInitValue {
		pipe.HSet(ctx, imagedata.UsageHealthKey, scores)
		pipe.Expire(ctx, imagedata.UsageHealthKey, constants.UsageHealthTTL)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf(string(constants.ErrImagesUsageStore), err)
	}
	return nil
}

func encodeHealth(health imagedata.Health) string {
	// A record of plain strings and numbers always marshals.
	text, _ := json.Marshal(health)
	return string(text)
}

// regressions are the comparisons that saw a version do worse than the one before it, weighed by their confidence.
func regressions(comparisons []Comparison, version series) []cost {
	out := []cost{}
	for _, c := range comparisons {
		if c.Repository != version.repository || c.To != version.digest {
			continue
		}
		if c.Memory.Outcome == constants.UsageOutcomeHigher {
			out = append(out, cost{reason: constants.HealthMemoryRegression, points: confidenceCost[c.Memory.Confidence]})
		}
		if c.Restarts.Outcome == constants.UsageOutcomeHigher {
			out = append(out, cost{reason: constants.HealthRestartRegress, points: confidenceCost[c.Restarts.Confidence]})
		}
	}
	return out
}

func when(applies bool, points int) int {
	if applies {
		return points
	}
	return constants.DefaultInitValue
}

// tiered costs the high points from the high mark on, and the low ones for anything above zero.
func tiered(value, high float64, highPoints, lowPoints int) int {
	if value >= high {
		return highPoints
	}
	return when(value > constants.DefaultInitValue, lowPoints)
}

func nearLimit(side *Side) int {
	if side.Memory.Limit == constants.DefaultInitValue {
		return constants.DefaultInitValue
	}
	used := side.Memory.P95 / float64(side.Memory.Limit)
	return cmp.Or(when(used >= constants.HealthLimitHigh, constants.HealthCostHigh),
		when(used >= constants.HealthLimitLow, constants.HealthCostLow))
}

func throttled(side *Side) int {
	ratio := side.Throttling.Ratio
	return cmp.Or(when(ratio >= constants.HealthThrottleHigh, constants.HealthCostHigh),
		when(ratio >= constants.HealthThrottleLow, constants.HealthCostLow))
}

func overProvisioned(side *Side) bool {
	r := side.RightSizing
	return r != nil && (float64(side.CPU.Request) > constants.HealthOverProvisionX*float64(r.CPURequest) ||
		float64(side.Memory.Request) > constants.HealthOverProvisionX*float64(r.MemoryRequest))
}

// grade starts at 100 and takes off the points of each thing that went wrong, listing them worst first.
func grade(side *Side, regressed []cost) imagedata.Health {
	costs := append([]cost{
		{constants.HealthOOMKills, when(side.OOMKillsPerPodDay > constants.DefaultInitValue, constants.HealthCostOOM)},
		{constants.HealthRestarts,
			tiered(side.RestartsPerPodDay, constants.HealthRestartsHigh, constants.HealthCostHigh, constants.HealthCostLow)},
		{constants.HealthMemoryNearLimit, nearLimit(side)},
		{constants.HealthMemoryGrowth, when(side.MemoryTrend.LikelyLeak, constants.HealthCostHigh)},
		{constants.HealthCPUThrottled, throttled(side)},
		{constants.HealthProbeFailures,
			tiered(side.Probes.PerPodHour, constants.HealthProbesHigh, constants.HealthCostMedium, constants.HealthCostMinor)},
		{constants.HealthNetworkErrors,
			when(side.Network.Errors+side.Network.Drops >= constants.HealthNetworkErrorRate, constants.HealthCostLow)},
		{constants.HealthSlowStart, when(side.Startup.ReadyP95 > constants.HealthSlowReadySec, constants.HealthCostLow)},
		{constants.HealthEphemeralGrowth, when(side.Storage.EphemeralGrowth >= constants.HealthEphemeralMiBHour, constants.HealthCostLow)},
		{constants.HealthRolloutStalled, when(side.Stalled, constants.HealthCostStalled)},
		{constants.HealthOverProvisioned, when(overProvisioned(side), constants.HealthCostLow)},
	}, regressed...)
	costs = slices.DeleteFunc(costs, func(c cost) bool { return c.points == constants.DefaultInitValue })
	slices.SortStableFunc(costs, func(a, b cost) int { return cmp.Compare(b.points, a.points) })
	health := imagedata.Health{Score: constants.UsageHealthFull, Reasons: []string{}}
	for _, c := range costs {
		health.Score -= c.points
		if !slices.Contains(health.Reasons, c.reason) {
			health.Reasons = append(health.Reasons, c.reason)
		}
	}
	health.Score = max(health.Score, constants.DefaultInitValue)
	return health
}
