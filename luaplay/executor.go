//go:build !js && !wasip1

package luaplay

import (
	"context"
	"slices"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

// Executor runs work already admitted by a reaction.Stream. It has no
// authority to grant permissions, retry an event or accept a reply.
// Only a superseding ticket for the same key may replace queued work.
// Result delivery occurs outside locks, on a background goroutine.
type Executor struct {
	mu      sync.Mutex
	closed  bool
	lanes   int
	wake    *sync.Cond
	queue   []*task
	active  map[string]*task
	wait    sync.WaitGroup
	deliver func(string, reaction.Answer)
}
type task struct {
	key    string
	job    reaction.Job
	cancel context.CancelFunc
	skip   bool
}

func NewExecutor(deliver func(string, reaction.Answer)) *Executor {
	e := &Executor{active: map[string]*task{}, deliver: deliver}
	e.wake = sync.NewCond(&e.mu)
	return e
}
func (e *Executor) Submit(key string, j reaction.Job) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || key == "" || e.deliver == nil {
		return false
	}
	if running := e.active[key]; running != nil {
		if running.job.Ticket == j.Ticket {
			return false
		}
		running.skip = true
	}
	for i, t := range e.queue {
		if t.key == key {
			if t.job.Ticket == j.Ticket {
				return false
			}
			e.queue[i] = &task{key: key, job: j}
			return true
		}
	}
	if len(e.queue) >= reaction.MaxHandlers {
		return false
	}
	e.queue = append(e.queue, &task{key: key, job: j})
	if e.lanes == 0 || e.lanes < 2 && e.active[key] == nil && len(e.active)+len(e.queue) > 1 {
		e.lanes++
		e.wait.Add(1)
		go e.loop()
	} else {
		e.wake.Signal()
	}
	return true
}
func (e *Executor) Cancel(key string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if a := e.active[key]; a != nil {
		a.skip = true
		a.cancel()
	}
	e.queue = slices.DeleteFunc(e.queue, func(p *task) bool { return p.key == key })
}
func (e *Executor) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	for _, a := range e.active {
		a.skip = true
		a.cancel()
	}
	e.queue = nil
	e.wake.Broadcast()
}

// Wait is for shutdown verification off the UI thread.
func (e *Executor) Wait() { e.wait.Wait() }

func (e *Executor) take() (*task, context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for !e.closed {
		for i, t := range e.queue {
			if e.active[t.key] != nil {
				continue
			}
			e.queue = slices.Delete(e.queue, i, i+1)
			ctx, cancel := context.WithCancel(context.Background())
			t.cancel = cancel
			e.active[t.key] = t
			return t, ctx
		}
		e.wake.Wait()
	}
	return nil, nil
}
func (e *Executor) loop() {
	defer e.wait.Done()
	proc := new(luahost.Worker)
	defer proc.Close()
	for {
		t, ctx := e.take()
		if t == nil {
			return
		}
		a, _ := Run(ctx, t.job, proc.Run)
		t.cancel()
		e.mu.Lock()
		delete(e.active, t.key)
		publish := !t.skip && !e.closed
		e.mu.Unlock()
		if publish {
			e.deliver(t.key, a)
		}
	}
}
