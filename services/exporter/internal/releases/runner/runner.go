package runner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/services/exporter/internal/releases/consumer"
	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
	"github.com/telark/telark/services/exporter/internal/releases/values"
)

var (
	lg      = logger.NewCustomLogger(logPrefix)
	waiting atomic.Bool
)

// Waiting is the only state that takes the exporter out of service: the old pod still holds the ledger.
func Waiting() bool { return waiting.Load() }

// Start returns at once, and no failure of the feature ends the process.
func Start(cfg Config) *Runner {
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	r := &Runner{cfg: cfg, cancel: cancel, done: make(chan struct{}),
		recorder: phase{name: partRecorder, state: StateStarting, since: now},
		listener: phase{name: partListener, state: StateStarting, since: now}}
	go r.run(ctx)
	return r
}

// Stop lets a running cycle finish. The ledger recovers at its next start if ctx ends before that.
func (r *Runner) Stop(ctx context.Context) error {
	r.cancel()
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) run(ctx context.Context) {
	defer close(r.done)
	for delay := retryDelay; ; {
		began := time.Now()
		err := r.session(ctx)
		if ctx.Err() != nil {
			r.enter(&r.recorder, StateStopped, err)
			return
		}
		pause := lockDelay
		if errors.Is(err, durable.ErrLocked) && errors.Is(err, syscall.EWOULDBLOCK) {
			r.enter(&r.recorder, StateWaiting, err)
		} else {
			// A session that ran long earns the short wait back.
			pause, delay = delay, max(retryDelay, min(delay*retryGrowth, maxRetry)-time.Since(began))
			r.enter(&r.recorder, StateFailed, err)
		}
		if !wait(ctx, pause) {
			r.enter(&r.recorder, StateStopped, nil)
			return
		}
	}
}

// wait is false if ctx ended first.
func wait(ctx context.Context, pause time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(pause):
		return true
	}
}

// session runs until ctx ends or the consumer fails. What a source was not told is stored, it sends again.
func (r *Runner) session(ctx context.Context) (err error) {
	p := parts{}
	defer func() { err = errors.Join(err, p.close()) }()
	if err := safely(func() error { return r.open(ctx, &p) }); err != nil {
		return err
	}
	r.adopt(p)
	// The consumer outlives ctx, so that the listener can finish what it has taken.
	inner, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	listening, silence := context.WithCancel(ctx)
	defer silence()
	ended := make(chan struct{})
	var failure error
	var keeping, hearing sync.WaitGroup
	r.enter(&r.recorder, StateRunning, nil)
	go func() {
		defer close(ended)
		failure = safely(func() error { return p.consumer.Run(inner) })
	}()
	keeping.Go(func() { r.keep(inner) })
	hearing.Go(func() { r.listen(listening, p.consumer) })
	select {
	case <-ctx.Done():
	case <-ended:
	}
	silence()
	hearing.Wait()
	stop()
	<-ended
	keeping.Wait()
	return failure
}

func (r *Runner) open(ctx context.Context, p *parts) error {
	var err error
	if p.values, err = values.Open(filepath.Join(r.cfg.Dir, valuesDir)); err != nil {
		return err
	}
	p.ledger, err = ledger.Open(r.cfg.Dir, ledger.Options{
		MaxBytes: r.cfg.MaxBytes, Retention: r.cfg.Retention, Floor: historyFloor, Extra: p.values.Size, Drop: p.values.Drop,
	})
	if err != nil {
		return err
	}
	if Waiting() {
		// The lock is ours: reading a long history back is no reason to stay out of service.
		r.enter(&r.recorder, StateStarting, nil)
	}
	if r.keeper == nil {
		cfg := r.cfg.Keys
		cfg.Dir = filepath.Join(r.cfg.Dir, keysDir)
		keeper := keys.Open(ctx, cfg)
		r.mu.Lock()
		r.keeper = keeper
		r.mu.Unlock()
	}
	p.consumer, err = consumer.Open(consumer.Config{
		Dir: filepath.Join(r.cfg.Dir, pairingDir), Ledger: p.ledger, Values: p.values, Keys: r.keeper, Valkey: r.cfg.Valkey,
		SigningKey: r.cfg.Keys.SigningKey, Pairing: pairing.Defaults(r.cfg.Audit != nil),
	}, time.Now())
	return err
}

// keep starts again after a panic, at the pace of the keeper's own timer.
func (r *Runner) keep(ctx context.Context) {
	for ctx.Err() == nil {
		_ = safely(func() error {
			r.keeper.Run(ctx)
			return nil
		})
	}
}

// close ends with the ledger, whose lock lets the next exporter in.
func (p *parts) close() error {
	var errs []error
	if p.consumer != nil {
		errs = append(errs, p.consumer.Close())
	}
	if p.values != nil {
		errs = append(errs, p.values.Close())
	}
	if p.ledger != nil {
		errs = append(errs, p.ledger.Close())
	}
	return errors.Join(errs...)
}

func safely(run func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			lg.Error(fmt.Sprintf(logTrace, p, debug.Stack()))
			err = fmt.Errorf(errPanic, p)
		}
	}()
	return run()
}
