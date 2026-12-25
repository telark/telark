package recorder

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
)

var ErrStreamFull = errors.New("release stream is at its limit")

// NewValkey sends to the stream the exporter empties. A full stream refuses records instead of dropping its oldest:
// the recorder then keeps them, and says itself what it could not keep.
func NewValkey(client *redis.Client) *Valkey { return &Valkey{client: client} }

func (v *Valkey) Send(ctx context.Context, entries []string) error {
	if err := v.room(ctx); err != nil {
		return err
	}
	_, err := v.client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		for _, entry := range entries {
			p.XAdd(ctx, &redis.XAddArgs{Stream: releases.Stream, ID: anyID, Values: []string{releases.FieldRec, entry}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("send release records: %w", err)
	}
	return nil
}

func (v *Valkey) room(ctx context.Context) error {
	count, err := v.client.XLen(ctx, releases.Stream).Result()
	if err != nil {
		return fmt.Errorf("read release stream length: %w", err)
	}
	if count == none {
		return nil
	}
	bytes, err := v.client.MemoryUsage(ctx, releases.Stream).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("read release stream size: %w", err)
	}
	if count >= releases.StreamMaxLen || bytes >= releases.StreamMaxBytes {
		return ErrStreamFull
	}
	return nil
}

func (v *Valkey) Epoch(ctx context.Context) (string, error) {
	entry, err := v.client.Get(ctx, releases.EpochKey).Result()
	if err != nil {
		return "", fmt.Errorf("read release epoch: %w", err)
	}
	return entry, nil
}
