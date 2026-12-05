package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	authdata "github.com/telark/telark/internal/data/auth"
	eps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/internal/rest/response"
	"github.com/telark/telark/services/auth/internal/clients"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	redishelper "github.com/telark/telark/services/auth/internal/helpers/redis"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
)

var ErrNotHeld = errors.New(string(constants.ErrBootstrapNotHeld))

// Holds a passkey the exporter would refuse unsigned: the pinned account's once it has an anchor, but the one a
// recovery's link registers. The entry is signed, so whoever writes Redis can't change what gets signed for.
func Hold(passkey *authdata.Passkey, stamp authdata.Stamp) (bool, error) {
	status, err := clients.GetBootstrapClient().Status()
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrBootstrapStatusFailed), err))
		return false, shared.ErrBackendUnavailable
	}
	at := time.Now().UTC()
	if !status.Pinned() || status.UserID != passkey.UserID || len(status.Passkeys) == constants.InitialCapacity ||
		status.FrozenFor(at, stamp.Link) {
		return false, nil
	}
	held := heldPasskey{Passkey: *passkey, Stamp: stamp, IssuedAt: at.Format(constants.TimeFormatRFC3339)}
	if err := held.store(); err != nil {
		return false, unavailable(err)
	}
	return true, nil
}

func unavailable(err error) error {
	lg.Error(fmt.Sprintf(string(constants.ErrHeldPasskeyFailed), err))
	return shared.ErrBackendUnavailable
}

func heldKey(credentialID string) string {
	return constants.RedisKeyPrefixHeldPasskey + credentialID
}

func onRedis(run func(context.Context, *redis.Client) error) error {
	rdb := redishelper.GetClient()
	if rdb == nil {
		return errors.New(string(constants.ErrRedisClientUnavailable))
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()
	return run(ctx, rdb)
}

func (h heldPasskey) store() error {
	// Strings and booleans only: the encoding can't fail.
	raw, _ := json.Marshal(h)
	key, ttl := heldKey(h.Passkey.CredentialID), time.Duration(constants.RedisTTLHeldPasskey)*time.Second
	entry, err := redishelper.SignEntry(key, string(raw), ttl)
	if err != nil {
		return err
	}
	return onRedis(func(ctx context.Context, rdb *redis.Client) error { return rdb.Set(ctx, key, entry, ttl).Err() })
}

// An entry that is gone, doesn't verify or holds another account's passkey is no held passkey. The start reads it, and
// the finish spends it once the assertion verified, so nobody without a passkey of the account can use it up.
func heldFor(userID, credentialID string, spend bool) (*heldPasskey, error) {
	key, entry := heldKey(credentialID), constants.EmptyString
	err := onRedis(func(ctx context.Context, rdb *redis.Client) (err error) {
		if spend {
			entry, err = rdb.GetDel(ctx, key).Result()
			return err
		}
		entry, err = rdb.Get(ctx, key).Result()
		return err
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, unavailable(err)
	}
	raw, _ := redishelper.VerifyEntry(key, entry)
	var held heldPasskey
	if json.Unmarshal([]byte(raw), &held) != nil || held.Passkey.UserID != userID {
		return nil, ErrNotHeld
	}
	return &held, nil
}

// The id, the key and the issue time are what the exporter derives the binding from again.
func (h *heldPasskey) binding() [sha256.Size]byte {
	return authdata.BindingOf(h.Passkey.CredentialID, eps.ActionAddPasskey, h.Passkey.PublicKey, h.IssuedAt)
}

// Spent first, so one co-sign adds one passkey, and only for the passkey its challenge was bound to; then the identity
// and the passkey, like any registration. The exporter checks the co-sign itself, and its answer is relayed.
func addHeld(userID, credentialID, challenge string, assertion []byte) (*response.GenericResponse, error) {
	held, err := heldFor(userID, credentialID, true)
	if err == nil && !authdata.Bound(challenge, held.binding()) {
		err = errors.New(string(constants.ErrChallengeNotFound))
	}
	if err != nil {
		return nil, err
	}
	user, err := authhelper.GetUserByIDWithErrorHandling(userID)
	if err == nil {
		err = authhelper.AttachPasskeyIdentity(userID, user, credentialID, held.Stamp)
	}
	if err != nil {
		return nil, unavailable(err)
	}
	resp := clients.GetBootstrapClient().AddPasskey(
		eps.AddPasskeyBody{Passkey: held.Passkey, IssuedAt: held.IssuedAt, Assertion: assertion}, held.Stamp)
	if resp.Status == http.StatusOK {
		authhelper.CompleteInvite(user, held.Stamp.Link != constants.EmptyString)
	}
	return resp, nil
}
