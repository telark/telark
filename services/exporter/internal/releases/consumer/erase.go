package consumer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// Erase returns how many values it removed, once they are gone. The consumer sets the epoch of the markers.
func (c *Consumer) Erase(ctx context.Context, order model.Erase) (int, error) {
	unnamed := func(m releases.Marker) bool { return m.Resource == noText || m.Name == noText }
	if len(order.Markers) == none || slices.ContainsFunc(order.Markers, unnamed) {
		return none, ErrMarkers
	}
	order.Markers = slices.Clone(order.Markers)
	e := &erasure{order: order, done: make(chan erased, one)}
	select {
	case c.erases <- e:
	case <-c.stopped:
		return none, ErrStopped
	case <-ctx.Done():
		return none, ctx.Err()
	}
	select {
	case got := <-e.done:
		return got.count, got.err
	case <-ctx.Done():
		return none, ctx.Err()
	}
}

// eraseAgain needs no Valkey: a crash may have come before the wipe, and an older volume can hold values erased since.
func (c *Consumer) eraseAgain() error {
	c.markers, c.epoch = c.cfg.Ledger.Erased()
	if len(c.markers) == none {
		return nil
	}
	_, err := c.wipe()
	return err
}

func (c *Consumer) eraseNext(ctx context.Context, now time.Time) error {
	select {
	case e := <-c.erases:
		c.answer(ctx, now, e)
	default:
	}
	return c.settle(ctx, now)
}

func (c *Consumer) answer(ctx context.Context, now time.Time, e *erasure) {
	count, err := c.carryOut(ctx, now, e.order)
	e.done <- erased{count: count, err: err}
}

// carryOut follows the order of the contract. Once the ledger has the markers, settle or the next start can finish alone.
func (c *Consumer) carryOut(ctx context.Context, now time.Time, order model.Erase) (int, error) {
	if err := c.publish(ctx); err != nil {
		return none, err
	}
	epoch, asked := releases.NextEpoch(now, c.epoch), ledger.Markers{}
	for _, m := range order.Markers {
		m.Epoch = epoch
		asked.Add(m)
	}
	order.Markers, order.Values = asked.All(), none
	_, err := c.cfg.Values.Erase(func(v *releases.Sealed) bool {
		if asked.Covers(&v.Place) {
			order.Values++
		}
		return false
	})
	if err != nil {
		return none, err
	}
	if _, err := c.cfg.Ledger.Append(now, []model.Entry{{Type: model.EntryErase, Erase: &order}}); err != nil {
		return none, err
	}
	c.markers.Add(order.Markers...)
	c.epoch, c.unwiped = epoch, true
	if err := c.publish(ctx); err != nil {
		return none, fmt.Errorf(wrapFormat, ErrUnfinished, err)
	}
	count, err := c.wipe()
	if err != nil {
		return none, fmt.Errorf(wrapFormat, ErrUnfinished, err)
	}
	return count, nil
}

// settle finishes what an erase could not. The epoch is published before the first read, and then again and again: an old
// Valkey file can come back at any time.
func (c *Consumer) settle(ctx context.Context, now time.Time) error {
	if now.Before(c.retryAt) || !c.unwiped && now.Sub(c.published) < epochInterval {
		return nil
	}
	if err := c.publish(ctx); err != nil {
		c.failed(ctx, now, err)
		return nil
	}
	c.published = now
	if !c.unwiped {
		return nil
	}
	_, err := c.wipe()
	return err
}

// publish never lowers the epoch. What Valkey holds counts only if it is signed.
func (c *Consumer) publish(ctx context.Context) error {
	entry, err := c.cfg.Valkey.Get(ctx, releases.EpochKey).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	held, err := releases.DecodeEpoch(c.cfg.SigningKey, entry)
	if err == nil {
		c.epoch = max(c.epoch, held)
	}
	if held == c.epoch {
		return nil
	}
	entry, err = releases.EncodeEpoch(c.cfg.SigningKey, c.epoch)
	if err != nil {
		return err
	}
	return c.cfg.Valkey.Set(ctx, releases.EpochKey, entry, none).Err()
}

func (c *Consumer) wipe() (int, error) {
	count, err := c.cfg.Values.Erase(func(v *releases.Sealed) bool { return c.markers.Covers(&v.Place) })
	c.unwiped = err != nil
	return count, err
}
