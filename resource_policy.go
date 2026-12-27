package main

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

func noteEditorSize(w, h, scale float32, presenting bool) {
	displayPixels.Store(int64(w * h * scale * scale))
	if presenting {
		displayWindows.Store(3)
	} else {
		displayWindows.Store(1)
	}
}
func beginResourcePolicy() func() {
	previous := debug.SetMemoryLimit(-1)
	limit, _ := strconv.Atoi(os.Getenv("DZS_CACHE_MIB"))
	_, configured := os.LookupEnv("GOMEMLIMIT")
	update := func() {
		pixels := displayPixels.Load()
		if pixels == 0 {
			pixels = 1920 * 1080
		}
		budget := resource.Recommend(diagnostics.Available(), pixels, max(1, int(displayWindows.Load())), limit)
		resource.Shared.Resize(budget)
		if !configured {
			sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
			metrics.Read(sample)
			live := int64(sample[0].Value.Uint64())
			// Leave headroom for a large open document or a full-quality
			// export. Ask the pacer to return unused pages, never force GC.
			// Adapt to what the user is actually looking at, not the maximum
			// cache residency. Let the runtime reuse space during active edits.
			occupied := resource.Shared.Resident()
			goal := max(136*resource.MiB+min(occupied, budget), live+max(live/4, 36*resource.MiB))
			goal = (goal + 8*resource.MiB - 1) / (8 * resource.MiB) * (8 * resource.MiB)
			if debug.SetMemoryLimit(-1) != goal {
				debug.SetMemoryLimit(goal)
			}
		}
	}
	update()
	stop, closed := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(closed)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				resource.Shared.Sweep(now)
				update()
			}
		}
	}()
	return func() {
		close(stop)
		<-closed
		if !configured {
			debug.SetMemoryLimit(previous)
		}
	}
}
