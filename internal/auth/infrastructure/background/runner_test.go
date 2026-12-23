package background

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx/fxtest"
)

func TestRunner_FinishesAcceptedTasksOnStop(t *testing.T) {
	lifecycle := fxtest.NewLifecycle(t)
	runner := NewRunner(lifecycle)
	lifecycle.RequireStart()

	var ran atomic.Int32
	for range 20 {
		require.True(t, runner.Run(func(ctx context.Context) {
			_, limited := ctx.Deadline()
			require.True(t, limited)
			time.Sleep(time.Millisecond)
			ran.Add(1)
		}))
	}
	lifecycle.RequireStop()
	require.EqualValues(t, 20, ran.Load())
	require.False(t, runner.Run(func(context.Context) {}))
}

func TestRunner_RefusesWhenFull(t *testing.T) {
	runner := NewRunner(fxtest.NewLifecycle(t)) // Not started: nothing leaves the queue.
	for range queueSize {
		require.True(t, runner.Run(func(context.Context) {}))
	}
	require.False(t, runner.Run(func(context.Context) {}))
}
