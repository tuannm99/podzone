// Package background runs work that a request does not wait for.
package background

import (
	"context"
	"sync"
	"time"

	"go.uber.org/fx"

	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
)

const (
	workers     = 4
	queueSize   = 100
	taskTimeout = 30 * time.Second
)

var _ outputport.BackgroundRunner = (*Runner)(nil)

// Runner has a bounded queue, so a flood of requests cannot use up memory or
// connections.
type Runner struct {
	mu     sync.RWMutex
	closed bool
	tasks  chan func(context.Context)
	done   sync.WaitGroup
}

func NewRunner(lifecycle fx.Lifecycle) *Runner {
	r := &Runner{tasks: make(chan func(context.Context), queueSize)}
	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			for range workers {
				r.done.Go(r.work)
			}
			return nil
		},
		OnStop: r.stop,
	})
	return r
}

func (r *Runner) Run(task func(context.Context)) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return false
	}
	select {
	case r.tasks <- task:
		return true
	default:
		return false
	}
}

func (r *Runner) work() {
	for task := range r.tasks {
		ctx, cancel := context.WithTimeout(context.Background(), taskTimeout)
		task(ctx)
		cancel()
	}
}

// stop finishes the accepted tasks, as long as ctx allows.
func (r *Runner) stop(ctx context.Context) error {
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		close(r.tasks)
	}
	r.mu.Unlock()

	finished := make(chan struct{})
	go func() {
		r.done.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
