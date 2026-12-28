package resource

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestColdPressureAndPins(t *testing.T) {
	p := NewPool(100)
	a := Key{Pixels, 0, "a"}
	b := Key{Pixels, 0, "b"}
	c := Key{Pixels, 0, "c"}
	p.Put(a, 1, 12)
	p.Put(b, 2, 14)
	l, err := p.Acquire(a, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.Put(c, 3, 25)
	end := p.Reserve(Codec, 56)
	if _, ok := p.Lookup(b); ok {
		t.Fatal("old item not evicted")
	}
	if l.Value() != 1 {
		t.Fatal("live item lost")
	}
	if p.Snapshot().Total > 80 {
		t.Fatal(p.Snapshot())
	}
	p.Drop(a)
	p.Put(a, 7, 12)
	if l.Value() != 1 {
		t.Fatal("in-flight frame changed")
	}
	end()
	end()
	l.Release()
	l.Release()
	if v, ok := p.Lookup(a); !ok || v != 7 {
		t.Fatal(v, ok)
	}
	p.TrimIdle(time.Now().Add(time.Second))
	if s := p.Snapshot(); s.Total != 0 || s.ByKind[Pixels].Active != 0 || s.ByKind[Codec].Pending != 0 {
		t.Fatal(s)
	}
}
func TestSharedDecodeOnceAndCleanup(t *testing.T) {
	p := NewPool(200)
	var count atomic.Int32
	var wg sync.WaitGroup
	scope := NewScope()
	key := Key{Pixels, scope, "abc"}
	for range 20 {
		wg.Go(func() {
			l, err := p.Acquire(key, 50, func() (any, int64, error) { count.Add(1); time.Sleep(time.Millisecond); return 6, 35, nil })
			if err != nil {
				t.Error(err)
				return
			}
			defer l.Release()
			if l.Value().(int) != 6 {
				t.Error("corrupt pixels")
			}
		})
	}
	wg.Wait()
	if count.Load() != 1 || p.Snapshot().Total != 35 {
		t.Fatal(count.Load(), p.Snapshot())
	}
	p.Forget(scope)
	if p.Snapshot().Total != 0 {
		t.Fatal("scope leak")
	}
	_, err := p.Acquire(key, 400, func() (any, int64, error) { return nil, 0, errors.New("missing") })
	if err == nil || !p.PrefetchOK() || p.Snapshot().Total != 0 {
		t.Fatal("scratch leak", err, p.Snapshot())
	}
}
func TestPressureDefersPrefetch(t *testing.T) {
	p := NewPool(100)
	l, _ := p.Acquire(Key{Pixels, 0, 1}, 0, func() (any, int64, error) { return 9, 135, nil })
	if p.PrefetchOK() {
		t.Fatal("prefetched beyond capacity")
	}
	l.Release()
	if !p.PrefetchOK() || p.Snapshot().Total != 0 {
		t.Fatal("did not resume")
	}
	if Recommend(384*MiB, 8000000, 3, 0) > 32*MiB || Recommend(24<<30, 8000000, 3, 80) > 80*MiB {
		t.Fatal("budget")
	}
}
func TestSoftLimitAppliesBeforePoolFull(t *testing.T) {
	p := NewPool(1000)
	p.Put(Key{Pixels, 0, "one"}, 1, 320)
	p.Put(Key{Pixels, 0, "two"}, 2, 320)
	p.Put(Key{Layouts, 0, "layout"}, 3, 50)
	p.Put(Key{Pixels, 0, "three"}, 3, 100)
	if u := p.Snapshot().ByKind[Pixels]; u.Cold > u.Limit*4/5 || u.Evictions != 1 {
		t.Fatal(u)
	}
	if _, ok := p.Lookup(Key{Layouts, 0, "layout"}); !ok {
		t.Fatal("unrelated cache purged")
	}
	l, _ := p.Acquire(Key{Pixels, 0, "two"}, 0, nil)
	p.Resize(200)
	if l.Value() != 2 || p.Snapshot().Total != 320 {
		t.Fatal("live data evicted", p.Snapshot())
	}
	l.Release()
	if p.Snapshot().Total != 0 {
		t.Fatal("oversized cold entry")
	}
}

func TestSweepKeepsSharedAndPinnedBuffers(t *testing.T) {
	p := NewPool(10000)
	a, b, c := Key{Pixels, 0, 1}, Key{Pixels, 0, 2}, Key{Pixels, 0, 3}
	for _, k := range []Key{a, b, c} {
		p.Put(k, 1, 100)
	}
	p.TryLease(b).Release()
	live := p.TryLease(c)
	now := time.Now()
	p.Sweep(now.Add(5 * time.Second))
	if p.Snapshot().Total != 200 {
		t.Fatal(p.Snapshot())
	}
	p.Sweep(now.Add(11 * time.Second))
	if p.Snapshot().Total != 100 || live.Value() != 1 {
		t.Fatal("in-use resource evicted")
	}
	live.Release()
	p.Sweep(now.Add(15 * time.Second))
	if p.Snapshot().Total != 0 {
		t.Fatal("cold resource remained")
	}
}

func TestForgetDuringLoadAndEarlyRelease(t *testing.T) {
	p := NewPool(100)
	key := Key{Pixels, NewScope(), "same"}
	init, finish := make(chan struct{}), make(chan struct{})
	results := make(chan int, 2)
	load := func() (any, int64, error) { close(init); <-finish; return 1, 128, nil }
	run := func() {
		l, e := p.Acquire(key, 12, load)
		if e != nil {
			t.Error(e)
			results <- 0
			return
		}
		v := l.Value().(int)
		l.Release()
		results <- v
	}
	go run()
	<-init
	go run()
	deadline := time.Now().Add(time.Second * 5)
	for {
		p.mu.Lock()
		n := p.work[key].waiters
		p.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			close(finish)
			t.Fatal("no second reader")
		}
		time.Sleep(time.Millisecond)
	}
	p.Forget(key.Owner)
	other, _ := p.Acquire(key, 0, func() (any, int64, error) { return 2, 32, nil })
	close(finish)
	if <-results != 1 || <-results != 1 || other.Value() != 2 || !p.Contains(key) {
		t.Fatal("late load replaced a new one")
	}
	other.Release()
	u := p.Snapshot().ByKind[Pixels]
	if u.Hits != 1 || u.Misses != 2 || u.Pending != 0 || u.Active != 0 || u.Cold != 32 || p.scoped[key.Owner] != 32 {
		t.Fatal(u, p.scoped)
	}
	p.TrimScope(key.Owner, 25)
	if len(p.scoped) > 0 || p.Resident() != 0 {
		t.Fatal("scope count")
	}
}

func TestOptionalRetentionLeavesInputsInPlace(t *testing.T) {
	p := NewPool(100)
	input := Key{Traces, 0, "atlas"}
	p.Put(input, 1, 55)
	lease := p.TryLease(input)
	defer lease.Release()
	end := p.Reserve(Traces, 5)
	if !p.CanRetain(Traces, 12) || p.CanRetain(Traces, 13) || p.CanRetain(Traces, -1) {
		t.Fatal("trace budget should include active and in-flight bytes")
	}
	end()
	p.Put(Key{Pixels, 0, "background"}, 2, 41)
	if !p.CanRetain(Traces, 4) || p.CanRetain(Traces, 5) || !p.Contains(input) || p.Snapshot().Total != 96 {
		t.Fatal("admission should respect total budget without changing the cache")
	}
}

func TestVisibleOnlyDefersIdleExpiry(t *testing.T) {
	p := NewPool(100)
	scope := NewScope()
	current := Key{Traces, scope, 1}
	old := Key{Traces, scope, 2}
	other := Key{Layouts, scope, 3}
	p.Put(current, 1, 25)
	p.Put(old, 2, 12)
	p.entries[old].used = time.Now().Add(-time.Minute)
	p.BeginVisible(scope, Traces)
	p.Lookup(current)
	p.Put(other, 3, 5)
	p.Sweep(time.Now().Add(time.Minute))
	if !p.Contains(current) || p.Contains(old) || p.Contains(other) {
		t.Fatal("idle protection reached beyond the visible set")
	}
	p.Put(Key{Traces, scope, 4}, 4, 53)
	if p.Contains(current) {
		t.Fatal("visible data cannot bypass memory limits")
	}
	p.Forget(scope)
	if _, ok := p.visible[scope]; ok || p.Snapshot().Total != 0 {
		t.Fatal("visible set retained after release")
	}
}
