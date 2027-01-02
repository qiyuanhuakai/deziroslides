package app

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

func TestIdleReclaimDefersDuringActivityAndOnlyRunsOnce(t *testing.T) {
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

func TestIdleReclaimDoesNotRearmOnSteadyWork(t *testing.T) {
	const m = resource.MiB
	var w idleWatermark
	for i, r := range []struct {
		heap, retired int64
		want          bool
	}{
		{12, 0, false}, {20, 0, false}, {27, 0, false}, {28, 0, true}, {30, 0, false},
		{29, 0, false}, {28, 0, false}, {28, 12, true}, {28, 0, false},
		{10, 0, false}, {12, 0, false}, {26, 0, true},
	} {
		if got := w.burst(r.heap*m, r.retired*m); got != r.want {
			t.Errorf("step %d got %v", i, got)
		}
	}
	for i := 0; i < 3600; i++ {
		if w.burst(int64(15+i%4)*m, 0) {
			t.Fatal("steady sampling requested another GC")
		}
	}
}
