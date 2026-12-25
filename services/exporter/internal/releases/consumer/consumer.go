package consumer

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
	"github.com/telark/telark/services/exporter/internal/releases/restore"
)

var lg = logger.NewCustomLogger(logPrefix)

// Open goes on where the last consumer stopped. The ledger, the values and the client stay the caller's to close.
func Open(cfg Config, now time.Time) (*Consumer, error) {
	j, err := openJournal(cfg.Dir, cfg.JournalBytes)
	if err != nil {
		return nil, err
	}
	c := &Consumer{
		cfg: cfg, journal: j, takes: make(chan *take), erases: make(chan *erasure), stopped: make(chan struct{}),
		indexed: now, amended: now,
	}
	err = c.mend(now)
	if err == nil {
		err = c.restore(now)
	}
	if err == nil {
		err = c.eraseAgain()
	}
	if err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return c, nil
}

func (c *Consumer) restore(now time.Time) error {
	from := c.journal.held.Resume
	if from == nil {
		from = &pairing.Resume{}
	}
	e, err := restore.Engine(c.cfg.Ledger, c.cfg.Dir, c.cfg.Pairing, from, c.journal.held.Journal, now)
	if err != nil {
		return err
	}
	c.engine = e
	if !c.cfg.Pairing.Live {
		return nil
	}
	down, err := c.lastSeen()
	if err == nil && !down.IsZero() {
		c.missed = append(c.missed, &model.Gap{Kind: model.GapDowntime, Start: down, End: now})
	}
	return err
}

// lastSeen is when the last consumer surely still took events. It is zero if there never was one.
func (c *Consumer) lastSeen() (time.Time, error) {
	if c.journal.held.Resume != nil {
		return c.journal.held.At, nil
	}
	return c.lastEntry()
}

func (c *Consumer) lastEntry() (time.Time, error) {
	var last time.Time
	head, _ := c.cfg.Ledger.Head()
	err := c.cfg.Ledger.Scan(head, func(entry model.Entry) error {
		if entry.Type != model.EntryGenesis {
			last = entry.At
		}
		return nil
	})
	return last, err
}

func (c *Consumer) Close() error { return c.journal.file.Close() }

// Refused counts the stream entries that were no signed record.
func (c *Consumer) Refused() uint64 { return c.refused.Load() }

// Foreign counts the stream entries of another contract version. Each one is a gap in the ledger.
func (c *Consumer) Foreign() uint64 { return c.foreign.Load() }

// Writes counts the writes in the ledger, without those that changed only a status.
func (c *Consumer) Writes() uint64 { return c.writes.Load() }

// Gaps counts the gap entries in the ledger.
func (c *Consumer) Gaps() uint64 { return c.gaps.Load() }

// Take returns once the events are durable. After any error the source has to send them again.
func (c *Consumer) Take(ctx context.Context, events []model.Event) error {
	t := &take{events: events, done: make(chan struct{})}
	select {
	case c.takes <- t:
	case <-c.stopped:
		return ErrStopped
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-t.done:
		return nil
	case <-c.stopped:
		return ErrStopped
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run ends with ctx, or with an error only a restart can mend.
func (c *Consumer) Run(ctx context.Context) error {
	defer close(c.stopped)
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	for ctx.Err() == nil {
		if err := c.Cycle(ctx, time.Now()); err != nil {
			return err
		}
		takes := c.takes
		if c.work != nil {
			// The disk is full: what a source still holds is safer there.
			takes = nil
		} else if c.more {
			continue
		}
		select {
		case <-ctx.Done():
		case <-poll.C:
		case t := <-takes:
			c.waiting = append(c.waiting, t)
		case e := <-c.erases:
			c.answer(ctx, time.Now(), e)
		}
	}
	return nil
}

// Cycle moves what has come in to the ledger, and lets go of it at its source only then. A crash at any point repeats records.
func (c *Consumer) Cycle(ctx context.Context, now time.Time) error {
	if err := c.eraseNext(ctx, now); err != nil {
		return err
	}
	if c.work == nil {
		c.work = c.collect(ctx, now)
	}
	b := c.work
	b.now = now
	steps := []func(*batch) error{c.keepValues, c.appendInputs, c.judge, c.appendOutput, c.amend, c.appendOutput, c.save}
	for ; b.step < len(steps); b.step++ {
		if err := steps[b.step](b); err != nil {
			return c.stall(err)
		}
	}
	for _, t := range b.takes {
		close(t.done)
	}
	c.release(b.periods)
	c.gone, c.work = append(c.gone, b.ids...), nil
	if !now.Before(c.retryAt) {
		if err := c.discard(ctx); err != nil {
			c.failed(ctx, now, err)
		}
	}
	c.index(now)
	return nil
}

// stall keeps the batch for the next cycle if the disk is full. Any other error leaves in doubt what was stored.
func (c *Consumer) stall(err error) error {
	if !errors.Is(err, ledger.ErrFull) && !errors.Is(err, syscall.ENOSPC) {
		return err
	}
	for _, g := range c.missed {
		if g.Kind == model.GapLedgerFull {
			return nil
		}
	}
	start := c.journal.held.At
	if start.IsZero() {
		start = c.work.now
	}
	c.missed = append(c.missed, &model.Gap{Kind: model.GapLedgerFull, Start: start})
	lg.Error(fmt.Sprintf(logFull, err.Error()))
	return nil
}

func (c *Consumer) collect(ctx context.Context, now time.Time) *batch {
	b := &batch{now: now, newest: map[string]uint64{}, told: map[writeKey]pairing.Telling{}, heard: map[string]struct{}{}}
	c.more = false
	if !now.Before(c.retryAt) {
		if err := c.read(ctx, b); err != nil {
			c.failed(ctx, now, err)
		} else {
			c.delay = none
		}
	}
	b.takes, c.waiting = c.waiting, nil
	for count := none; ; {
		for _, t := range b.takes[count:] {
			writes, sessions := pairing.Split(t.events)
			for i := range writes {
				c.hear(b, &writes[i])
			}
			for i := range sessions {
				c.enter(b, &sessions[i])
			}
		}
		count = len(b.takes)
		if len(b.heard)+len(b.sessions) >= cycleEvents {
			return b
		}
		select {
		case t := <-c.takes:
			b.takes = append(b.takes, t)
		default:
			return b
		}
	}
}

// read always starts at the oldest entry: what was stored is deleted, so all that is left is still to do.
func (c *Consumer) read(ctx context.Context, b *batch) error {
	if err := c.discard(ctx); err != nil {
		return err
	}
	found, err := c.cfg.Valkey.XRangeN(ctx, releases.Stream, streamStart, streamEnd, streamPage).Result()
	if err != nil {
		return err
	}
	c.more = len(found) == streamPage
	refused := none
	for _, message := range found {
		b.ids = append(b.ids, message.ID)
		rec, err := c.open(message)
		switch {
		case errors.Is(err, releases.ErrContract):
			b.gaps = append(b.gaps, unread(&rec, b.now))
		case err != nil:
			refused++
		default:
			c.add(ctx, b, &rec)
		}
	}
	if foreign := len(b.gaps); foreign > none {
		c.foreign.Add(uint64(foreign))
		lg.Warn(fmt.Sprintf(logForeign, foreign, releases.Contract))
	}
	if refused > none {
		c.refused.Add(uint64(refused))
		lg.Warn(fmt.Sprintf(logRefused, refused))
	}
	return nil
}

func (c *Consumer) open(message redis.XMessage) (releases.Record, error) {
	raw, ok := message.Values[releases.FieldRec].(string)
	if !ok {
		return releases.Record{}, releases.ErrMalformed
	}
	rec, err := releases.Decode(c.cfg.SigningKey, raw)
	if err == nil && !valid(&rec) {
		err = releases.ErrMalformed
	}
	return rec, err
}

// unread stands for a record of another contract version, whose content nobody here can judge.
func unread(rec *releases.Record, now time.Time) model.Entry {
	at := rec.At
	if at.IsZero() {
		at = now
	}
	return model.Entry{Type: model.EntryGap, Gap: &model.Gap{
		Kind: model.GapContract, Producer: rec.Producer, Record: rec.Seq, Group: rec.Group, Resource: rec.Resource,
		Namespace: rec.Namespace, Start: at, End: at, Lost: one,
	}}
}

func (c *Consumer) discard(ctx context.Context) error {
	if len(c.gone) == none {
		return nil
	}
	if err := c.cfg.Valkey.XDel(ctx, releases.Stream, c.gone...).Err(); err != nil {
		return err
	}
	c.gone = nil
	return nil
}

func (c *Consumer) failed(ctx context.Context, now time.Time, err error) {
	c.more = false
	c.delay = min(max(c.delay*retryGrowth, retryDelay), maxRetryDelay)
	c.retryAt = now.Add(c.delay)
	if ctx.Err() == nil {
		lg.Warn(fmt.Sprintf(logValkey, c.delay, err.Error()))
	}
}

// index saves a restart most of the reading, so a failure only costs time. Pruning waits for it, since it may hold what goes.
func (c *Consumer) index(now time.Time) {
	if now.Sub(c.indexed) < indexInterval {
		return
	}
	c.indexed = now
	if err := restore.SaveIndex(c.cfg.Ledger, c.cfg.Dir, c.journal.held.Resume.Floor); err != nil {
		lg.Warn(fmt.Sprintf(logIndex, err.Error()))
		return
	}
	if _, err := c.cfg.Ledger.Prune(now); err != nil {
		lg.Warn(fmt.Sprintf(logPrune, err.Error()))
	}
}
