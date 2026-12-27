//go:build e2e

package main

import (
	"encoding/json"
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"os"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func init() {
	ready = append(ready, func(h *host) {
		if os.Getenv("SLIDES_BENCH") != "pages" {
			return
		}
		go func() {
			defer mygo.App.Quit()
			r := desktopRun{h, ""}
			r.wait("100-page fixture", func() bool {
				v := h.doc.Visible()
				return v.Book != nil && len(v.Book.Pages) == 100 && h.editor.frame != nil && h.editor.frame.ByID("marker") != nil
			})
			checkDesktop(json.NewEncoder(os.Stdout).Encode(r.pageBenchmark()))
		}()
	})
}

// AfterFrame marks the first layout where the canvas and its thumbnail
// both agree. Also record the round trip including full-window readback
// and PNG encoding; the hidden window needs a capture to force a frame.
func (r desktopRun) pageBenchmark() O {
	var peak uint64
	thumbs := 0
	env := O{"renderer": "MyGo", "agent": runtime.GOOS + "/" + runtime.GOARCH + " " + runtime.Version(), "visibility": "hidden", "readback": "PNG"}
	var ids []string
	mygo.RunOnMain(func() {
		for _, p := range r.doc.Visible().Book.Pages {
			ids = append(ids, p.ID())
		}
		w, h := r.win.ContentSize()
		env["viewport"] = []int{w, h}
		if screens := mygo.Screen.Displays(); len(screens) > 0 {
			env["display"] = []int{screens[0].Bounds.Width, screens[0].Bounds.Height}
			env["ratio"] = screens[0].ScaleFactor
		}
	})
	var requested int
	var pending, settled time.Time
	// Install the callback on the editor's own window thread and lifetime.
	_, err := r.win.CapturePage()
	checkDesktop(err)
	installed := make(chan struct{})
	r.editor.ctx.Post(func() {
		ui.AfterFrame(func() {
			if pending.IsZero() || !settled.IsZero() {
				return
			}
			f := r.editor.frame
			id := ids[requested]
			e := r.editor.thumbs.entries[id]
			_, loaded := r.editor.thumbs.cache.Get(id)
			if r.slideID == id && f != nil && len(f.Nodes) == 21 && f.ByID("marker") != nil && f.ByID("marker").Text == fmt.Sprintf("Page %d", requested+1) && e != nil && e.ready && loaded && e.generation == r.editor.thumbs.generation.Load() {
				settled = time.Now()
				count, _ := resource.Shared.Measure(r.editor.thumbs.cache.Owner, resource.Thumbnails)
				thumbs = max(thumbs, int(count))
			}
		})
		close(installed)
	})
	select {
	case <-installed:
	case <-time.After(5 * time.Second):
		requireDesktop(false, "no desktop frame hook")
	}
	visit := func(index int) (float64, float64, float64) {
		start := time.Now()
		var sampled, ready time.Time
		mygo.RunOnMain(func() {
			requested, pending, settled = index, start, time.Time{}
			r.editor.pickPage(ids[index], false, 0)
			r.editor.repaint()
			sampled = time.Now()
		})
		for time.Since(start) < 8*time.Second {
			_, err := r.win.CapturePage()
			checkDesktop(err)
			mygo.RunOnMain(func() { ready = settled })
			if !ready.IsZero() {
				break
			}
		}
		requireDesktop(!ready.IsZero(), "page did not settle: "+ids[index])
		finished := time.Now()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		peak = max(peak, stats.HeapAlloc)
		millis := func(end time.Time) float64 { return float64(end.Sub(start)) / 1e6 }
		return millis(sampled), millis(ready), millis(finished)
	}
	visit(0)
	env["coldStartEpochMs"] = time.Now().UnixMilli()
	rounds := []O{}
	for round := range 2 {
		samples, frames, readbacks := []float64{}, []float64{}, []float64{}
		for i := 1; i <= 100; i++ {
			s, f, m := visit(i * 37 % 100)
			samples = append(samples, s)
			frames = append(frames, f)
			readbacks = append(readbacks, m)
		}
		report := func(data []float64) O {
			sorted := slices.Clone(data)
			slices.Sort(sorted)
			return O{"p50Ms": sorted[49], "p95Ms": sorted[94], "maxMs": sorted[99], "timings": data}
		}
		stats := report(frames)
		stats["warmup"] = round == 0
		stats["selection"] = report(samples)
		stats["includingReadback"] = report(readbacks)
		rounds = append(rounds, stats)
	}
	return O{"env": env, "rounds": rounds, "peakGoHeapBytes": peak, "peakThumbnailCount": thumbs}
}
