package main

import (
	"testing"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/resource"
)

func TestDesktopHeapAccountsForRuntimeAndKeepsCacheFloor(t *testing.T) {
	const m = resource.MiB
	for _, v := range []struct{ live, overhead, used, budget int64 }{
		{6, 5, 0, 128}, {8, 32, 94, 128}, {72, 36, 180, 128}, {540, 180, 10, 128},
	} {
		got := heapTarget(v.live*m, v.overhead*m, v.used*m, v.budget*m)
		if got%(8*m) != 0 || got < (136+min(v.used, v.budget))*m || got < (v.live+v.overhead)*m+max(48*m, v.live*m/3) {
			t.Fatalf("inadequate target %+v = %d MiB", v, got/m)
		}
	}
}

func TestIdleReclaimIsRequestedOnlyAfterTeardown(t *testing.T) {
	old := reclaimAfter.Swap(0)
	defer reclaimAfter.Store(old)
	deferReclaim()
	if reclaimAfter.Load() != 0 {
		t.Fatal("painting requested a collection")
	}
	requestReclaim()
	when := reclaimAfter.Load()
	if when == 0 {
		t.Fatal("missing request")
	}
	reclaimIdle(time.Unix(0, when-1))
	if reclaimAfter.Load() != when {
		t.Fatal("collected too early")
	}
	reclaimAfter.Store(1)
	deferReclaim()
	if reclaimAfter.Load() <= 1 {
		t.Fatal("continued editing should postpone the request")
	}
	reclaimAfter.Store(0)
	reclaimIdle(time.Unix(0, when+1))
	if reclaimAfter.Load() != 0 {
		t.Fatal("revived cancelled collection")
	}
}
