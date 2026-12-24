package redis

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	notifclient "github.com/telark/telark/internal/api/clients/notifications"
	"github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/images"
	"github.com/telark/telark/internal/api/insights"
	"github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/x-ware/redis/stream"
	"sigs.k8s.io/yaml"
)

const (
	chartValues   = "../../../../charts/telark/values.yaml"
	probeUser     = "default"
	probeRules    = "resetchannels -@all +ping"
	keyRule       = "~"
	readKeyRule   = "%R~"
	writeKeyRule  = "%W~"
	selectorRule  = "%"
	prefixSuffix  = "*"
	globChars     = "?[\\"
	userAuth      = "auth"
	userDiscover  = "discovery"
	userExporter  = "exporter"
	userAnalyzer  = "analyzer"
	userScanner   = "scanner"
	insightApp    = "billing:invoices"
	streamClients = 3
)

type (
	chartACL struct {
		Valkey chartValkey `json:"valkey"`
	}
	chartValkey struct {
		Auth chartAuth `json:"auth"`
	}
	chartAuth struct {
		ACLUsers map[string]chartUser `json:"aclUsers"`
	}
	chartUser struct {
		Permissions string `json:"permissions"`
	}
)

// Every key a service builds, by the users that may touch it: a new key prefix gets a row here and a pattern in the chart.
// A key with a constant or builder outside a service's internal tree comes from it, so a renamed prefix fails here.
func keyOwners(t *testing.T) map[string][]string {
	t.Helper()
	goServices := []string{userAuth, userDiscover, userExporter, userScanner}
	insightUsers := []string{userAnalyzer, userDiscover}
	owners := map[string][]string{
		"health_check": goServices,
		constants.ConnectivityKeyPrefix + userExporter: goServices,
		"auth:webauthn:challenge:u-1:abc":              {userAuth},
		"auth:bootstrap:passkey:cred":                  {userAuth},
		"auth:cleanup:users":                           {userAuth},
		"auth:ratelimit:POST /api/v1/auth/login/start": {userAuth},
		insights.DocumentKeyPrefix + insightApp:        insightUsers,
		insights.IndexKey:                              insightUsers,
		insights.InflightKeyPrefix + insightApp:        insightUsers,
		insights.CooldownManualKeyPrefix + insightApp:  insightUsers,
		insights.CooldownAutoKeyPrefix + insightApp:    insightUsers,
		insights.StreamJobs:                            insightUsers,
		"insights:notified:billing/invoices":           {userDiscover},
		"insights:notified-seeded":                     {userDiscover},
		notifclient.EventsStream:                       {userDiscover, userExporter},
		releases.Stream:                                {userDiscover, userExporter},
		releases.EpochKey:                              {userDiscover, userExporter},
		"notif:user:u-1:items":                         {userExporter},
		"notif:changed":                                {userExporter},
		"exporter:snapshot:gc":                         {userExporter},
		"authz:generation":                             {userExporter},
		"cache:list:generation:users":                  {userExporter},
		"get:users:u-1":                                {userExporter},
		"list:users:3:user:u-1":                        {userExporter},
		"webhook:retry-after:ops:1-0":                  {userDiscover},
		application.UpdatesStream:                      {userDiscover},
		"apps:applied:invoices":                        {userDiscover},
		"config":                                       nil,
		"session:u-1":                                  nil,
	}
	discovery := []string{"lock:app:invoices", "ops:invoices:1", "replica:pod-1:addr",
		"election:prewarm", "prewarm:cycle", "reset:cooldown:invoices",
		"cleanup:empty_streak:invoices", "incident:state:invoices", "coalesce:buf:invoices", "history:floor:invoices",
		"snap:pending:invoices", "streams:discovery:operations"}
	for _, key := range append(discovery, streamKeys(t)...) {
		owners[key] = []string{userDiscover}
	}
	for _, key := range imageKeys() {
		owners[key] = insightUsers
	}
	for _, key := range append(scanWrites(), scanReads()...) {
		owners[key] = append([]string{userScanner}, insightUsers...)
	}
	return owners
}

// Discovery's image inventory, which the analyzer only reads.
func imageKeys() []string {
	const repository, namespace, kind, name = "docker.io/library/nginx", "billing", "deployment", "invoices"
	usageSeries := images.SeriesID(repository, "sha256:ab", namespace, kind, name, "app")
	return []string{
		images.WorkloadKey(namespace, kind, name), images.RepositoryKey(repository),
		images.HistoryKey(repository), images.SummaryKey, images.MovedKey, images.MetaKey,
		images.UsageHourlyKey(usageSeries), images.UsageDailyKey(usageSeries), images.UsageRepositoryKey(repository),
		images.UsageIndexKey, images.UsageMetaKey, images.ComparisonKey(namespace, kind, name),
		images.UsageExtraKey(usageSeries), images.UsageHealthKey,
		images.RegistryKey, images.RegistryAccessKey, images.RegistryIssuedKey,
	}
}

func scanWrites() []string {
	return []string{images.ScanStream, images.ScanSummaryKey, images.ScanMetaKey}
}

// What the scanner reads of discovery's: the inventory decides what it may pull.
func scanReads() []string {
	return []string{images.ScanSettingsKey, images.MetaKey, images.RepositoryKey("docker.io/library/nginx")}
}

// The keys of x-ware's operation state, dedup and scale grace clients, which only discovery uses, as their commands name them.
func streamKeys(t *testing.T) []string {
	t.Helper()
	hook := &recordingHook{}
	client := hookedClient(t, hook)
	ctx := t.Context()
	_ = stream.NewStateClient(client).Set(ctx, stream.OperationState{ID: insightApp})
	_ = stream.NewDedupClient(client).Release(ctx, insightApp, insightApp)
	_, _ = stream.NewGraceClient(client).GetScaleGrace(ctx, insightApp)
	keys := make([]string, none, len(hook.commands))
	for _, command := range hook.commands {
		keys = append(keys, command[keyArg])
	}
	if len(keys) != streamClients {
		t.Fatalf("stream client commands = %v, want %d", hook.commands, streamClients)
	}
	return keys
}

func loadACL(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(chartValues)
	if err != nil {
		t.Fatalf("read the chart's values: %v", err)
	}
	var values chartACL
	if err := yaml.Unmarshal(raw, &values); err != nil {
		t.Fatalf("parse the chart's values: %v", err)
	}
	rules := map[string][]string{}
	for user, acl := range values.Valkey.Auth.ACLUsers {
		rules[user] = strings.Fields(acl.Permissions)
	}
	return rules
}

// A key rule is `~pattern` (read and write), `%R~pattern` (read only) or `%W~pattern` (write only).
func keyPattern(rule string) (pattern string, isKey bool) {
	for _, prefix := range []string{readKeyRule, writeKeyRule} {
		if pattern, isKey = strings.CutPrefix(rule, prefix); isKey {
			return pattern, true
		}
	}
	return strings.CutPrefix(rule, keyRule)
}

func allows(rules []string, key string) bool {
	return slices.ContainsFunc(rules, func(rule string) bool {
		pattern, isKey := keyPattern(rule)
		prefix, isPrefix := strings.CutSuffix(pattern, prefixSuffix)
		return isKey && (pattern == key || isPrefix && strings.HasPrefix(key, prefix))
	})
}

func writeRules(rules []string) []string {
	return slices.DeleteFunc(slices.Clone(rules), func(rule string) bool { return strings.HasPrefix(rule, readKeyRule) })
}

func TestChartACLUsers_EachServiceReachesOnlyItsKeys(t *testing.T) {
	rules := loadACL(t)
	users := slices.Sorted(maps.Keys(rules))
	want := []string{userAnalyzer, userAuth, probeUser, userDiscover, userExporter, userScanner}
	if !slices.Equal(users, want) {
		t.Fatalf("users = %v, want %v", users, want)
	}
	for key, owners := range keyOwners(t) {
		for _, user := range users {
			if got, allowed := allows(rules[user], key), slices.Contains(owners, user); got != allowed {
				t.Errorf("user %s on key %q: allowed = %t, want %t", user, key, got, allowed)
			}
		}
	}
}

func TestChartACLUsers_EveryPatternIsChecked(t *testing.T) {
	keys := slices.Collect(maps.Keys(keyOwners(t)))
	for user, userRules := range loadACL(t) {
		for _, rule := range userRules {
			pattern, isKey := keyPattern(rule)
			if !isKey {
				continue
			}
			if strings.ContainsAny(rule, globChars) || strings.Count(rule, prefixSuffix) > one || pattern == prefixSuffix {
				t.Errorf("user %s: %s is wider than one key or one prefix", user, rule)
			}
			if !slices.ContainsFunc(keys, func(key string) bool { return allows([]string{rule}, key) }) {
				t.Errorf("user %s: no key of keyOwners checks %s", user, rule)
			}
		}
	}
}

func TestChartACLUsers_NoUserAdministersTheServer(t *testing.T) {
	for user, userRules := range loadACL(t) {
		if user == probeUser {
			if got := strings.Join(userRules, " "); got != probeRules {
				t.Errorf("the probe user's rules = %q, want %q", got, probeRules)
			}
			continue
		}
		checkServiceUserRules(t, user, userRules)
	}
}

func checkServiceUserRules(t *testing.T, user string, userRules []string) {
	t.Helper()
	for _, required := range []string{"resetchannels", "+@all", "-@admin", "-@dangerous"} {
		if !slices.Contains(userRules, required) {
			t.Errorf("user %s lacks %s", user, required)
		}
	}
	for _, rule := range userRules {
		if slices.Contains([]string{"allkeys", "allchannels", "allcommands", "nopass", "+@admin", "+@dangerous"}, rule) ||
			strings.HasPrefix(rule, "&") ||
			strings.HasPrefix(rule, selectorRule) && !strings.HasPrefix(rule, readKeyRule) && !strings.HasPrefix(rule, writeKeyRule) {
			t.Errorf("user %s holds %s", user, rule)
		}
	}
}

func TestChartACLUsers_ScannerOnlyReadsTheInventory(t *testing.T) {
	rules := loadACL(t)[userScanner]
	for _, key := range scanReads() {
		if !allows(rules, key) || allows(writeRules(rules), key) {
			t.Errorf("scanner on key %q: want a read-only rule and no write rule", key)
		}
	}
}

// Discovery stamps its records with the erase epoch: one it could write would let it get past an erase.
func TestChartACLUsers_OnlyTheExporterWritesTheEraseEpoch(t *testing.T) {
	for user, userRules := range loadACL(t) {
		if got, want := allows(writeRules(userRules), releases.EpochKey), user == userExporter; got != want {
			t.Errorf("user %s writes %s = %t, want %t", user, releases.EpochKey, got, want)
		}
	}
}

// Only discovery writes the image inventory: the analyzer's rule is the read-only form.
func TestChartACLUsers_AnalyzerOnlyReadsImages(t *testing.T) {
	readOnlyRules := map[string][]string{
		userAnalyzer: {"%R~images:*"}, userDiscover: {readKeyRule + releases.EpochKey},
		userScanner: {"%R~images:scanconf", "%R~images:repo:*", "%R~images:meta"},
	}
	rules := loadACL(t)
	for _, key := range imageKeys() {
		if !allows(rules[userAnalyzer], key) || allows(writeRules(rules[userAnalyzer]), key) {
			t.Errorf("analyzer on key %q: want a read-only rule and no write rule", key)
		}
		if !allows(writeRules(rules[userDiscover]), key) {
			t.Errorf("discovery on key %q: want a write rule", key)
		}
	}
	for user, userRules := range rules {
		for _, rule := range userRules {
			if strings.HasPrefix(rule, readKeyRule) && !slices.Contains(readOnlyRules[user], rule) {
				t.Errorf("user %s holds the read-only rule %s, want %v", user, rule, readOnlyRules[user])
			}
		}
	}
}
