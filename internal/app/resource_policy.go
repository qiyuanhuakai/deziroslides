package app

import (
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/diagnostics"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
)

// Desktop-only soft targets. Keep the CLI's and the caller's own runtime
// settings intact. Physical buffers and driver allocations are not Go heap.
var displayPixels atomic.Int64
var displayWindows atomic.Int32

// A burst of work, a retired set of decoded resources or a workspace
// transition arms one quiet-period check. No UI objects are retained, and
// painting an unchanged window cannot start a new collection.
var reclaimAfter atomic.Int64

const quietPeriod = time.Second

func requestReclaim() { reclaimAfter.Store(time.Now().Add(quietPeriod).UnixNano()) }

func deferReclaim() {
	if pending := reclaimAfter.Load(); pending != 0 {
		reclaimAfter.CompareAndSwap(pending, time.Now().Add(quietPeriod).UnixNano())
	}
}

// Only count growth in physical heap pages, not cumulative bytes
// allocated. A clock or a blinking caret can run for hours without
// crossing a new high water mark. Sweep can unlink large buffers without
// causing any new allocations (including the next natural GC trigger).
type idleWatermark struct {
	floor int64
	seen  bool
}

func (w *idleWatermark) burst(heap, retired int64) bool {
	if !w.seen || heap < w.floor {
		w.seen, w.floor = true, heap
	}
	if heap-w.floor < 16*resource.MiB && retired < 4*resource.MiB {
		return false
	}
	w.floor = heap
	return true
}

func reclaimIdle(now time.Time) bool {
	pending := reclaimAfter.Load()
	if pending == 0 || now.UnixNano() < pending || !reclaimAfter.CompareAndSwap(pending, 0) {
		return false
	}
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}, {Name: "/gc/heap/live:bytes"}}
	metrics.Read(samples)
	reserved := int64(samples[0].Value.Uint64()) - int64(samples[1].Value.Uint64())
	live := int64(samples[2].Value.Uint64())
	// Live is measured at the last GC, so it can still include the
	// discarded deck. Also handle launch scratch in a small, blank editor.
	if reserved >= 48*resource.MiB || reserved-live >= 12*resource.MiB {
		debug.FreeOSMemory()
	}
	return true
}

func noteEditorSize(w, h, scale float32, presenting bool) {
	deferReclaim()
	displayPixels.Store(int64(w * h * scale * scale))
	if presenting {
		displayWindows.Store(3)
	} else {
		displayWindows.Store(1)
	}
}

// The Go memory limit covers stacks, runtime metadata and fragmentation in
// addition to live objects. Counting only live bytes can leave the collector
// with no allocation runway while opening a large deck.
func heapTarget(live, overhead, occupied, budget int64) int64 {
	const unit = 8 * resource.MiB
	floor := 136*resource.MiB + min(occupied, budget)
	target := max(floor, overhead+live+max(48*resource.MiB, live/3))
	return (target + unit - 1) / unit * unit
}

func beginResourcePolicy() func() {
	previous := debug.SetMemoryLimit(-1)
	limit, _ := strconv.Atoi(os.Getenv("DZS_CACHE_MIB"))
	_, configured := os.LookupEnv("GOMEMLIMIT")
	var budget int64
	update := func() {
		pixels := displayPixels.Load()
		if pixels == 0 {
			pixels = 1920 * 1080
		}
		budget = resource.Recommend(diagnostics.Available(), pixels, max(1, int(displayWindows.Load())), limit)
		resource.Shared.Resize(budget)
	}
	samples := []metrics.Sample{
		{Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
	}
	current := previous
	var watermark idleWatermark
	adjust := func(retired int64) {
		metrics.Read(samples)
		v := func(i int) int64 { return int64(samples[i].Value.Uint64()) }
		if watermark.burst(v(2)+v(3), retired) {
			requestReclaim()
		}
		if configured {
			return
		}
		overhead := max(0, v(1)-v(2)-v(3)-v(4))
		goal := heapTarget(v(0), overhead, resource.Shared.Resident(), budget)
		if goal != current {
			debug.SetMemoryLimit(goal)
			current = goal
		}
	}
	update()
	adjust(0)
	stop, closed := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(closed)
		// React to heap growth during indexing without sweeping the cache
		// or polling the OS more frequently.
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		last := time.Now()
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				var retired int64
				if now.Sub(last) >= 2*time.Second {
					before := resource.Shared.Resident()
					resource.Shared.Sweep(now)
					update()
					retired = before - resource.Shared.Resident()
					last = now
				}
				adjust(retired)
				if reclaimIdle(now) {
					watermark = idleWatermark{}
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-closed
		reclaimAfter.Store(0)
		if !configured {
			debug.SetMemoryLimit(previous)
		}
	}
}
