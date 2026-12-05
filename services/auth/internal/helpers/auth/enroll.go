package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/messages"
	userresource "github.com/telark/telark/internal/data/resources/user"
	bootstrapclient "github.com/telark/telark/internal/rest/clients/bootstrap"
	notificationsclient "github.com/telark/telark/internal/rest/clients/notifications"
	"github.com/telark/telark/internal/rest/response"
	"github.com/telark/telark/services/auth/internal/clients"
	"github.com/telark/telark/services/auth/internal/constants"
	redishelper "github.com/telark/telark/services/auth/internal/helpers/redis"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
)

var (
	issueInviteScript      = redis.NewScript(constants.ScriptIssueInvite)
	revokeInviteScript     = redis.NewScript(constants.ScriptRevokeInvite)
	consumeEnrollScript    = redis.NewScript(constants.ScriptConsumeEnrollToken)
	dropEnrollTokensScript = redis.NewScript(constants.ScriptDropEnrollTokens)
	extendRunScript        = redis.NewScript(constants.ScriptExtendRun)
	releaseRunScript       = redis.NewScript(constants.ScriptReleaseRun)

	ErrRunBusy = errors.New(string(constants.ErrAuthRequestRunBusy))
)

// Redis is untrusted, so it holds only the digest: a key read from it opens no registration.
func tokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// An enrollment token lets a browser on another host open a registration for
// the signed-in user: random, bound to that user, short-lived and single use.
func CreateEnrollToken(userID string) (token string, expiresAt time.Time, err error) {
	if err := RefuseFrozen(userID, constants.EmptyString); err != nil {
		return constants.EmptyString, time.Time{}, err
	}
	rdb := redishelper.GetClient()
	if rdb == nil {
		return constants.EmptyString, time.Time{}, errors.New(string(constants.ErrRedisClientUnavailable))
	}
	token, err = shared.GenerateSessionToken()
	if err != nil {
		return constants.EmptyString, time.Time{}, err
	}
	ttl := time.Duration(constants.RedisTTLEnrollToken) * time.Second
	key := constants.RedisKeyPrefixEnrollToken + tokenDigest(token)
	entry, err := redishelper.SignEntry(key, userID, ttl)
	if err != nil {
		return constants.EmptyString, time.Time{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()

	// Indexed by user, so an auth request recovery can drop the links a session minted (DropLinks).
	ownedBy := constants.RedisKeyPrefixEnrollTokensOf + userID
	_, err = rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, key, entry, ttl)
		pipe.SAdd(ctx, ownedBy, tokenDigest(token))
		pipe.Expire(ctx, ownedBy, ttl)
		return nil
	})
	if err != nil {
		return constants.EmptyString, time.Time{}, fmt.Errorf(string(constants.ErrFailedStoreEnrollToken), err.Error())
	}
	return token, time.Now().UTC().Add(ttl), nil
}

// Every link of the account: the invite (an auth request's) and the links its own sessions minted.
func DropLinks(userID string) error {
	if err := DropInviteKeys(userID); err != nil {
		return err
	}
	rdb := redishelper.GetClient()
	if rdb == nil {
		return errors.New(string(constants.ErrRedisClientUnavailable))
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()

	keys := []string{constants.RedisKeyPrefixEnrollTokensOf + userID}
	if err := dropEnrollTokensScript.Run(ctx, rdb, keys, constants.RedisKeyPrefixEnrollToken).Err(); err != nil {
		return fmt.Errorf(string(constants.ErrFailedDropEnrollTokens), err)
	}
	return nil
}

// An invite is an enrollment token another user, or an auth request, issues for targetID. Each
// user has at most one live link, so issuing replaces the previous one in the same step.
func IssueInvite(targetID, issuerID string, ttl time.Duration) (token string, expiresAt time.Time, err error) {
	rdb := redishelper.GetClient()
	if rdb == nil {
		return constants.EmptyString, time.Time{}, errors.New(string(constants.ErrRedisClientUnavailable))
	}
	token, err = shared.GenerateSessionToken()
	if err != nil {
		return constants.EmptyString, time.Time{}, err
	}
	issuedAt := time.Now().UTC()
	digest := tokenDigest(token)
	inviteKey := constants.RedisKeyPrefixInvite + digest
	entry, err := redishelper.SignEntry(inviteKey, targetID, ttl)
	if err != nil {
		return constants.EmptyString, time.Time{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()

	keys := []string{constants.RedisKeyPrefixInviteOf + targetID, inviteKey}
	if err := issueInviteScript.Run(ctx, rdb, keys, constants.RedisKeyPrefixInvite, entry, digest, int64(ttl/time.Second)).Err(); err != nil {
		return constants.EmptyString, time.Time{}, fmt.Errorf(string(constants.ErrFailedStoreEnrollToken), err.Error())
	}
	// A failed write answers without the token, so the digest just stored opens nothing.
	expiresAt = issuedAt.Add(ttl)
	invite := &userresource.Invite{
		IssuedAt:  issuedAt.Format(constants.TimeFormatRFC3339),
		ExpiresAt: expiresAt.Format(constants.TimeFormatRFC3339),
		IssuedBy:  issuerID,
	}
	if err := setInvite(targetID, invite, constants.EmptyString); err != nil {
		return constants.EmptyString, time.Time{}, err
	}
	if hasPasskeys, _ := CheckUserHasExistingPasskeys(targetID); hasPasskeys {
		notifyTarget(targetID, notificationsclient.TypeEnrollLinkCreated, constants.NoticeEnrollLinkCreatedTitle,
			fmt.Sprintf(string(constants.NoticeEnrollLinkCreatedMessage), issuerName(issuerID, targetID)))
	}
	return token, expiresAt, nil
}

func RevokeInvite(targetID string) error {
	return closeInvite(targetID, constants.EmptyString)
}

// acceptedAt, when set, is stored in the same write that clears the invite.
func closeInvite(targetID, acceptedAt string) error {
	if err := DropInviteKeys(targetID); err != nil {
		return err
	}
	return setInvite(targetID, nil, acceptedAt)
}

// The exporter holds the pinned account frozen while an auth request recovers it, and writes no passkey, identity or
// session for it but through the run's link. The generation names the freeze, which lapses if the run stops halfway.
func Freeze(requestID string) (int64, error) {
	frozen, err := bootstrapclient.FreezeResult(clients.GetBootstrapClient().Freeze(requestID))
	if err != nil {
		return constants.DefaultInitValue, err
	}
	return frozen.Generation, nil
}

// Extends the freeze, and fails if it lapsed or another replaced it: a recovery whose freeze had a gap can't promise
// what it revoked.
func Refreeze(generation int64) error {
	return kept(clients.GetBootstrapClient().ExtendFreeze(generation, constants.EmptyString, constants.DefaultInitValue))
}

// The exporter leaves a freeze that is no longer this one alone, so a run that lost its turn thaws nothing.
func Unfreeze(generation int64) error {
	_, err := bootstrapclient.FreezeResult(clients.GetBootstrapClient().Thaw(generation))
	return err
}

// While a recovery waits for its link, the freeze holds that link's digest for the link's window, and only the
// registration the link opened gets past it. Fails if the freeze lapsed, like Refreeze.
func FreezeForLink(generation int64, token string, window time.Duration) error {
	return kept(clients.GetBootstrapClient().ExtendFreeze(generation, tokenDigest(token), window))
}

func kept(resp *response.GenericResponse) error {
	if resp.Status == http.StatusConflict {
		return errors.New(string(constants.ErrRecoveryFreezeLost))
	}
	_, err := bootstrapclient.FreezeResult(resp)
	return err
}

// False once the link's window ended: the freeze lapsed, or holds something else.
func FrozenForLink(userID, token string) (bool, error) {
	status, err := clients.GetBootstrapClient().Status()
	if err != nil {
		return false, fmt.Errorf(string(constants.ErrBootstrapStatusFailed), err)
	}
	return status.UserID == userID && status.FrozenFor(time.Now(), tokenDigest(token)), nil
}

// enrollDigest names the link a registration was opened with, if any.
func RefuseFrozen(userID, enrollDigest string) error {
	_, err := Stamp(userID, enrollDigest)
	return err
}

// What each passkey, session or identity write of a ceremony beginning now carries. Only the pinned account is fenced,
// so any other gets no stamp, and an exporter that can't answer refuses every account.
func Stamp(userID, enrollDigest string) (authdata.Stamp, error) {
	status, err := clients.GetBootstrapClient().Status()
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrBootstrapStatusFailed), err))
		return authdata.Stamp{}, shared.ErrBackendUnavailable
	}
	if !status.Pinned() || status.UserID != userID {
		return authdata.Stamp{}, nil
	}
	if at := time.Now(); status.Frozen(at) && !status.FrozenFor(at, enrollDigest) {
		return authdata.Stamp{}, errors.New(string(constants.ErrAccountRecovering))
	}
	return authdata.Stamp{Generation: status.Stamp(), Link: enrollDigest}, nil
}

// One auth request run at a time: another run's freeze would replace this one's. The value is the run's own, so a run
// whose lock lapsed neither extends nor releases the next one's.
func LockRun() (string, error) {
	rdb := redishelper.GetClient()
	if rdb == nil {
		return constants.EmptyString, errors.New(string(constants.ErrRedisClientUnavailable))
	}
	lock, err := shared.GenerateSessionToken()
	if err != nil {
		return constants.EmptyString, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()
	taken, err := rdb.SetNX(ctx, constants.RedisKeyAuthRequestRun, lock, time.Duration(constants.RedisTTLAuthRequestRun)*time.Second).Result()
	if err == nil && !taken {
		err = ErrRunBusy
	}
	return lock, err
}

// Fails once the lock is no longer the run's.
func ExtendRun(lock string) error {
	kept, err := runScript(extendRunScript, lock)
	if err == nil && kept == constants.DefaultInitValue {
		err = errors.New(string(constants.ErrAuthRequestRunLost))
	}
	return err
}

func UnlockRun(lock string) error {
	_, err := runScript(releaseRunScript, lock)
	return err
}

func runScript(script *redis.Script, lock string) (int, error) {
	rdb := redishelper.GetClient()
	if rdb == nil {
		return constants.DefaultInitValue, errors.New(string(constants.ErrRedisClientUnavailable))
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()
	return script.Run(ctx, rdb, []string{constants.RedisKeyAuthRequestRun}, lock, constants.RedisTTLAuthRequestRun).Int()
}

// The link alone, without the record: a user being deleted keeps no invite to clear.
func DropInviteKeys(targetID string) error {
	rdb := redishelper.GetClient()
	if rdb == nil {
		return errors.New(string(constants.ErrRedisClientUnavailable))
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()

	keys := []string{constants.RedisKeyPrefixInviteOf + targetID}
	if err := revokeInviteScript.Run(ctx, rdb, keys, constants.RedisKeyPrefixInvite).Err(); err != nil {
		return fmt.Errorf(string(constants.ErrFailedRevokeInvite), err.Error())
	}
	return nil
}

// A stored passkey ends a pending invite however it was enrolled (a link issued while the account had
// none must not add another later) and records when. Its owner hears about a passkey added through a link.
func CompleteInvite(user *userresource.User, enrolled bool) {
	if user.Status.Invite == nil {
		return
	}
	if err := closeInvite(user.ID, time.Now().UTC().Format(constants.TimeFormatRFC3339)); err != nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnInviteCloseFailed), shared.IdentityHash(user.ID), err))
	}
	if !enrolled {
		return
	}
	passkeys, err := clients.GetPasskeyClient().GetAllPasskeysByUser(user.ID)
	if err != nil || len(passkeys) > constants.DefaultIncrementValue {
		notifyTarget(user.ID, notificationsclient.TypeEnrollLinkUsed, constants.NoticeEnrollLinkUsedTitle,
			string(constants.NoticeEnrollLinkUsedMessage))
	}
}

// Opening a registration only reads the token: a canceled or failed ceremony leaves the link usable.
func ResolveEnrollToken(token string) (userID, digest string, err error) {
	rdb := redishelper.GetClient()
	if rdb == nil {
		return constants.EmptyString, constants.EmptyString, errors.New(string(constants.ErrRedisClientUnavailable))
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()

	digest = tokenDigest(token)
	key := constants.RedisKeyPrefixEnrollToken + digest
	entry, err := rdb.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		key = constants.RedisKeyPrefixInvite + digest
		entry, err = rdb.Get(ctx, key).Result()
	}
	if errors.Is(err, redis.Nil) {
		return constants.EmptyString, constants.EmptyString, errors.New(string(constants.ErrEnrollTokenInvalid))
	}
	if err != nil {
		return constants.EmptyString, constants.EmptyString, fmt.Errorf(string(constants.ErrFailedGetEnrollToken), err.Error())
	}
	userID, ok := redishelper.VerifyEntry(key, entry)
	if !ok {
		return constants.EmptyString, constants.EmptyString, errors.New(string(constants.ErrEnrollTokenInvalid))
	}
	return userID, digest, nil
}

// The finish that saves a passkey spends the token atomically, so of the ceremonies one link
// opened only one saves a passkey with it, and only for the account the token names.
func SpendEnrollToken(userID, digest string) error {
	// No link opened the ceremony.
	if digest == constants.EmptyString {
		return nil
	}
	rdb := redishelper.GetClient()
	if rdb == nil {
		return errors.New(string(constants.ErrRedisClientUnavailable))
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.RedisChallengeOpTimeout)
	defer cancel()

	keys := []string{constants.RedisKeyPrefixEnrollToken + digest, constants.RedisKeyPrefixInvite + digest}
	spent, err := consumeEnrollScript.Run(ctx, rdb, keys, constants.RedisKeyPrefixInviteOf, digest, userID).StringSlice()
	if errors.Is(err, redis.Nil) {
		return errors.New(string(constants.ErrEnrollTokenInvalid))
	}
	if err != nil {
		return fmt.Errorf(string(constants.ErrFailedGetEnrollToken), err.Error())
	}
	entry, key := spent[constants.DefaultInitValue], spent[constants.DefaultIncrementValue]
	if owner, ok := redishelper.VerifyEntry(key, entry); !ok || owner != userID {
		return errors.New(string(constants.ErrEnrollTokenInvalid))
	}
	return nil
}

// No phase in the status: the exporter merges it, so phase and lastLoginAt stay as stored.
func setInvite(userID string, invite *userresource.Invite, acceptedAt string) error {
	status := map[string]any{constants.UserStatusFieldInvite: invite}
	if acceptedAt != constants.EmptyString {
		status[constants.UserStatusFieldInviteAccepted] = acceptedAt
	}
	resp := clients.GetUserClient().PatchUserByID(userID, map[string]any{constants.UserFieldStatus: status})
	if resp.Status == http.StatusOK {
		return nil
	}
	// A record deleted (404) or being deleted (410) has no invite left to clear.
	if invite == nil && (resp.Status == http.StatusNotFound || resp.Status == http.StatusGone) {
		return nil
	}
	return fmt.Errorf(string(constants.ErrFailedSetInvite), shared.IdentityHash(userID), resp.Status)
}

// A failed notice never fails the link it reports.
func notifyTarget(userID, notificationType string, title messages.Message, message string) {
	resp := clients.GetNotificationsClient().Emit(context.Background(), notificationsclient.Notification{
		UserID:   userID,
		Type:     notificationType,
		Title:    string(title),
		Message:  message,
		Severity: notificationsclient.SeverityWarning,
	})
	if resp.Status >= http.StatusBadRequest {
		lg.Warn(fmt.Sprintf(string(constants.WarnEnrollNoticeFailed), shared.IdentityHash(userID)))
	}
}

// Only the bootstrap account itself reads its own name.
func issuerName(issuerID, targetID string) string {
	// An auth request passes no issuer: an operator ran it, not a user.
	if issuerID == constants.EmptyString {
		return string(constants.NoticeIssuerAuthRequest)
	}
	issuer, err := clients.GetUserClient().GetUserByID(issuerID)
	switch {
	case err != nil || issuer.Fullname == constants.EmptyString:
		return string(constants.NoticeIssuerUnknown)
	case issuer.Bootstrap && issuerID != targetID:
		return string(constants.NoticeIssuerBootstrap)
	}
	return issuer.Fullname
}
