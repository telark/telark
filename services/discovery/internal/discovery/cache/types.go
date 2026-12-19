package cache

// Cache log/error messages.
const (
	MsgRedisClientNil         = "insights cache: Redis client is nil, insights will be empty"
	MsgCacheGetFailed         = "insights cache MGET failed: keys=%d err=%v"
	MsgCacheDeserializeFailed = "cache deserialize failed: key=%s err=%v len=%d"
	MsgLegacyDocument         = "legacy document shape"
)
