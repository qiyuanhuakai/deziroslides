// Package progress carries non-content progress counters with an operation.
// A callback belongs to a single request. No operator can see or cancel an
// unrelated desktop, MCP or command-line operation.
package progress

import (
	"context"
	"sync"
	"time"
)

type key struct{}
type callback func(string, int, int)

func With(ctx context.Context, fn func(phase string, done, total int)) context.Context {
	var mu sync.Mutex
	var last time.Time
	var prior string
	return context.WithValue(ctx, key{}, callback(func(phase string, done, total int) {
		mu.Lock()
		defer mu.Unlock()
		if prior == phase && time.Since(last) < 100*time.Millisecond && done > 0 && done != total {
			return
		}
		prior, last = phase, time.Now()
		fn(phase, done, total)
	}))
}

func Report(ctx context.Context, phase string, done, total int) {
	if send, ok := ctx.Value(key{}).(callback); ok && ctx.Err() == nil {
		send(phase, done, total)
	}
}
