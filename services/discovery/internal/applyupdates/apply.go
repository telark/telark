package applyupdates

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	dataconstants "github.com/telark/telark/internal/data/constants"
	appresource "github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/internal/rest/response"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var (
	errUnsigned  = errors.New(constants.ErrUpdateEntryUnsigned)
	errMalformed = errors.New(constants.ErrUpdateMalformed)
)

// ctx only cuts the waits short: what is under way finishes and acks, and an update still failing stays pending.
func (s *Service) handle(ctx context.Context, entry redis.XMessage) {
	store := context.WithoutCancel(ctx)
	event, err := readUpdate(entry)
	if err != nil {
		s.log.Error(fmt.Sprintf(constants.ErrUpdateDropped, entry.ID, err))
		s.finish(store, constants.EmptyString, entry.ID)
		return
	}
	// A retried or reclaimed update can come after a newer one, on any replica: applying it would roll the spec back.
	applied, err := s.rdb.Get(store, constants.AppliedMarkerPrefix+event.Name).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		s.streamFailed(store, err)
		return
	}
	if compareIDs(applied, entry.ID) >= constants.DefaultInitValue {
		s.log.Debug(fmt.Sprintf(constants.LogUpdateSuperseded, event.Name, entry.ID))
		s.finish(store, constants.EmptyString, entry.ID)
		return
	}
	for attempt := constants.DefaultAddValue; attempt <= constants.ApplyAttempts; attempt++ {
		retry, err := s.apply(event)
		if err == nil {
			s.log.Debug(fmt.Sprintf(constants.LogUpdateApplied, event.Name, entry.ID))
			s.finish(store, event.Name, entry.ID)
			return
		}
		s.log.Error(fmt.Sprintf(constants.ErrUpdateFailed, event.Name, entry.ID, attempt, constants.ApplyAttempts, err))
		if !retry {
			s.finish(store, constants.EmptyString, entry.ID)
			return
		}
		if attempt == constants.ApplyAttempts {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.settings.RetryDelay):
		}
	}
}

// A panic must not take the worker down, and it is retried like an exporter that is away.
func (s *Service) apply(event appresource.UpdateEvent) (retry bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			retry, err = true, fmt.Errorf(constants.ErrUpdatePanicked, r)
		}
	}()
	answer := s.client.PatchApplicationByName(event.Name, map[string]any{constants.K8sObjectFieldSpec: event.Spec})
	if answer != nil && answer.Status == http.StatusNotFound {
		app, err := toApplication(event)
		if err != nil {
			return false, err
		}
		answer = s.client.CreateApplication(&app)
	}
	answer = cmp.Or(answer, &response.GenericResponse{})
	if answer.Status == http.StatusOK {
		return false, nil
	}
	return transient(answer.Status), fmt.Errorf(constants.ErrUpdateRefused, answer.Status, answer.Message)
}

// No HTTP answer at all, a 5xx, or a conflict on the create (the application exists after all).
func transient(status int) bool {
	return status < http.StatusOK || status >= http.StatusInternalServerError || status == http.StatusConflict
}

func toApplication(event appresource.UpdateEvent) (appresource.Application, error) {
	var app appresource.Application
	raw, err := json.Marshal(event.Spec)
	if err == nil {
		err = json.Unmarshal(raw, &app)
	}
	app.Name = cmp.Or(app.Name, event.Name)
	return app, err
}

// The marker, the ack and the delete land together; when they don't, the entry stays pending and is applied again.
func (s *Service) finish(ctx context.Context, name, id string) {
	_, err := s.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		if name != constants.EmptyString {
			pipe.Set(ctx, constants.AppliedMarkerPrefix+name, id, constants.AppliedMarkerTTL)
		}
		pipe.XAck(ctx, appresource.UpdatesStream, appresource.UpdatesGroup, id)
		pipe.XDel(ctx, appresource.UpdatesStream, id)
		return nil
	})
	if err != nil {
		s.streamFailed(ctx, err)
	}
}

// Valkey is untrusted: only an entry signed for this stream with the key discovery shares is an update.
func readUpdate(entry redis.XMessage) (appresource.UpdateEvent, error) {
	var event appresource.UpdateEvent
	raw, isString := entry.Values[appresource.UpdateField].(string)
	payload, ok := xauthz.VerifyRedisEntry(os.Getenv(dataconstants.EnvEventsSigningKey), appresource.UpdatesStream, raw)
	if !isString || !ok {
		return event, errUnsigned
	}
	if json.Unmarshal([]byte(payload), &event) != nil || event.Name == constants.EmptyString {
		return event, errMalformed
	}
	return event, nil
}

// An empty or malformed id sorts first.
func compareIDs(a, b string) int {
	aMillis, aSequence := parseID(a)
	bMillis, bSequence := parseID(b)
	return cmp.Or(cmp.Compare(aMillis, bMillis), cmp.Compare(aSequence, bSequence))
}

func parseID(id string) (millis, sequence uint64) {
	before, after, _ := strings.Cut(id, constants.DashSeparator)
	millis, err := strconv.ParseUint(before, constants.IntBase10, constants.IntBitSize64)
	if err != nil {
		return constants.DefaultInitValue, constants.DefaultInitValue
	}
	sequence, err = strconv.ParseUint(after, constants.IntBase10, constants.IntBitSize64)
	if err != nil {
		return constants.DefaultInitValue, constants.DefaultInitValue
	}
	return millis, sequence
}
