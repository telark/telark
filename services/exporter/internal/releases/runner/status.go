package runner

import (
	"fmt"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
)

func (r *Runner) Status() Status {
	r.mu.Lock()
	p, keeper := r.parts, r.keeper
	now := Status{Recorder: r.recorder.public(), Counters: r.counted(), Keys: []KeyProblem{}, DiskLimit: r.cfg.MaxBytes}
	if r.cfg.Audit != nil {
		listener := r.listener.public()
		now.Listener = &listener
	}
	r.mu.Unlock()
	if p.ledger != nil {
		now.DiskBytes = p.ledger.Size() + p.values.Size()
	}
	if keeper != nil {
		for _, problem := range keeper.Status() {
			now.Keys = append(now.Keys, public(&problem))
		}
	}
	return now
}

func public(p *keys.Problem) KeyProblem {
	return KeyProblem{
		Key: p.Key, State: p.State, Secret: p.Secret, KnownID: p.KnownID, FoundID: p.FoundID, Since: p.Since, Exact: p.Exact,
	}
}

func (p *phase) public() Phase {
	return Phase{State: p.state, Since: p.since, LastError: p.failure, LastErrorAt: p.failedAt}
}

func (r *Runner) counted() Counters {
	sum := r.past
	if c := r.parts.consumer; c != nil {
		sum.Writes += c.Writes()
		sum.Gaps += c.Gaps()
		sum.Foreign += c.Foreign()
		sum.Refused += c.Refused()
	}
	if r.server != nil {
		sum.Truncated += r.server.Truncated()
		sum.Skipped += r.server.Skipped()
	}
	return sum
}

func (r *Runner) adopt(p parts) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.past = r.counted()
	r.parts, r.server = p, nil
}

func (r *Runner) hear(server *audit.Server) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sum := r.counted()
	r.past.Truncated, r.past.Skipped = sum.Truncated, sum.Skipped
	r.server = server
}

// enter logs only what is new, so a failure that repeats is logged once.
func (r *Runner) enter(p *phase, state string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p == &r.recorder {
		waiting.Store(state == StateWaiting)
	}
	cause := ""
	if err != nil {
		cause = err.Error()
	}
	known := p.state == state && (cause == "" || p.failure == cause)
	if p.state != state {
		p.state, p.since = state, time.Now()
	}
	if cause != "" {
		p.failure, p.failedAt = cause, time.Now()
	}
	switch {
	case known:
	case state == StateFailed:
		lg.Error(fmt.Sprintf(logCause, p.name, state, cause))
	case cause != "":
		lg.Warn(fmt.Sprintf(logCause, p.name, state, cause))
	default:
		lg.Info(fmt.Sprintf(logState, p.name, state))
	}
}
