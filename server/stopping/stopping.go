// Package stopping tells a job that its worker was told to stop. The queue
// worker lets running jobs finish, so a long one that can go on later has to
// ask, stop where that's safe, and put itself back on the queue.
package stopping

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

type key struct{}

// With is ctx with stop, closed when the worker is told to stop, in place of
// the process's signals.
func With(ctx context.Context, stop <-chan struct{}) context.Context {
	return context.WithValue(ctx, key{}, stop)
}

// Done is closed once the process gets SIGINT or SIGTERM.
func Done(ctx context.Context) <-chan struct{} {
	if stop, ok := ctx.Value(key{}).(<-chan struct{}); ok {
		return stop
	}
	return signalled()
}

// Told says whether the worker was told to stop.
func Told(ctx context.Context) bool {
	select {
	case <-Done(ctx):
		return true
	default:
		return false
	}
}

// signalled listens from the first job that asks, when the worker's own
// handling of the signals is in place, and lets go at the first signal, so a
// second one still ends the process at once.
var signalled = sync.OnceValue(func() <-chan struct{} {
	ctx, release := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, release)
	return ctx.Done()
})
