package insights

import "fmt"

const (
	StreamMaxLen            int64 = 1000
	StreamJobs                    = "insights:jobs"
	FieldNamespace                = "namespace"
	FieldName                     = "name"
	FieldTrigger                  = "trigger"
	FieldGeneration               = "generation"
	DocumentKeyPrefix             = "analyzer:"
	IndexKey                      = "analyzer:index" // ZSET: member "<namespace>/<name>", score = last document write in unix ms.
	InflightKeyPrefix             = "analyzer:inflight:"
	CooldownManualKeyPrefix       = "analyzer:cooldown:manual:"
	CooldownAutoKeyPrefix         = "analyzer:cooldown:auto:"
)

func DocumentKey(namespace, name string) string {
	return fmt.Sprintf("%s%s:%s", DocumentKeyPrefix, namespace, name)
}
