package runner

import (
	"context"
	"net"

	"github.com/telark/telark/services/exporter/internal/releases/audit"
)

// listen keeps trying: recording goes on without audit events, and the ledger shows that they are missing.
func (r *Runner) listen(ctx context.Context, sink audit.Sink) {
	if r.cfg.Audit == nil {
		return
	}
	Retry(ctx, func() error { return r.serve(ctx, sink) }, func(err error) { r.enter(&r.listener, StateFailed, err) })
	r.enter(&r.listener, StateStopped, nil)
}

// Retry runs again what failed or panicked, after a longer wait each time, until ctx ends.
func Retry(ctx context.Context, run func() error, failed func(error)) {
	for delay := retryDelay; ; delay = min(delay*retryGrowth, maxRetry) {
		err := safely(run)
		if ctx.Err() != nil {
			return
		}
		failed(err)
		if !wait(ctx, delay) {
			return
		}
	}
}

func (r *Runner) serve(ctx context.Context, sink audit.Sink) error {
	server, err := audit.NewServer(*r.cfg.Audit, sink)
	if err != nil {
		return err
	}
	open, err := (&net.ListenConfig{}).Listen(ctx, network, server.Addr)
	if err != nil {
		return err
	}
	r.hear(server)
	r.enter(&r.listener, StateListening, nil)
	return Serve(ctx, server, open)
}

// Serve returns once the listener and its connections are closed, also if it failed by itself.
func Serve(ctx context.Context, server *audit.Server, open net.Listener) error {
	ctx, end := context.WithCancel(ctx)
	defer end()
	closed := make(chan struct{})
	context.AfterFunc(ctx, func() {
		defer close(closed)
		ending, cancel := context.WithTimeout(context.WithoutCancel(ctx), listenerStop)
		defer cancel()
		// Close cuts off what Shutdown waited for in vain.
		_ = server.Shutdown(ending)
		_ = server.Close()
	})
	err := server.ServeTLS(open, "", "")
	end()
	<-closed
	return err
}
