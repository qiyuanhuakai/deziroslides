//go:build e2e

package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/diagnostics"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Use an isolated hidden editor and a real renderer. No source content,
// user titles, asset names, paths or screenshots are written to the report.
func init() {
	ready = append(ready, func(h *host) {
		path := os.Getenv("SLIDES_MEMORY_FIXTURE")
		if path == "" || os.Getenv("SLIDES_ISOLATED") == "" {
			return
		}
		go func() {
			defer mygo.App.Quit()
			r := desktopRun{h, ""}
			r.wait("blank frame", func() bool { return h.editor.frame != nil })
			r.memoryBenchmark(path)
		}()
	})
}
func (r desktopRun) memoryBenchmark(path string) {
	start := time.Now()
	report := json.NewEncoder(os.Stdout)
	e := r.editor
	sample := func(phase string) {
		value := O{"phase": phase, "ms": time.Since(start).Milliseconds(), "go": runtime.Version(), "os": runtime.GOOS, "arch": runtime.GOARCH}
		mygo.RunOnMain(func() {
			w, h := r.win.ContentSize()
			value["window"] = []int{w, h}
			if ds := mygo.Screen.Displays(); len(ds) > 0 {
				value["displayScale"] = ds[0].ScaleFactor
			}
			value["windows"] = 1
			if r.show != nil {
				value["windows"] = 3
			}
			value["renderer"] = e.renderer.CacheBytes()
			count, thumbs := resource.Shared.Measure(e.thumbs.cache.Owner, resource.Thumbnails)
			value["thumbnailEntries"] = count
			value["thumbnailBytes"] = thumbs
			value["slideCount"] = len(r.doc.Visible().Book.Pages)
		})
		value["memory"] = diagnostics.MemoryNow()
		value["cache"] = resource.Shared.Snapshot()
		checkDesktop(report.Encode(value))
	}
	draw := func(w *mygo.Window) { _, err := w.CapturePage(); checkDesktop(err) }
	if os.Getenv("SLIDES_MEMORY_LARGE") != "" {
		mygo.RunOnMain(func() { r.win.SetContentSize(1706, 1034) })
	}
	profile := func(phase string) {
		if dir := os.Getenv("SLIDES_MEMORY_PROFILE"); dir != "" {
			f, err := os.OpenFile(filepath.Join(dir, phase+".pprof"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
			checkDesktop(err)
			checkDesktop(pprof.WriteHeapProfile(f))
			checkDesktop(f.Close())
		}
	}
	draw(r.win)
	sample("blank")
	mygo.RunOnMain(func() { checkDesktop(r.load("open", path)) })
	r.wait("open", func() bool { return r.doc.Visible().Origin.Path() != "" && e.frame != nil })
	draw(r.win)
	sample("open")
	r.wait("index", func() bool { return !r.doc.Visible().Origin.Indexing() })
	time.Sleep(350 * time.Millisecond)
	draw(r.win)
	sample("settled")
	visit := func() {
		var ids []string
		for _, p := range r.doc.Visible().Book.Pages {
			ids = append(ids, p.ID())
		}
		for i, id := range ids {
			mygo.RunOnMain(func() { e.pickPage(id, false, 0); e.setPan(editorZoom{scale: 1 + float32(i%3)*.25}) })
			draw(r.win)
			if i == 0 || i == 5 || i == 11 || i == 23 || i == len(ids)-1 {
				sample("navigate")
			}
		}
		mygo.RunOnMain(func() { e.pickPage(ids[0], false, 0); e.setPan(editorZoom{scale: 1}) })
		draw(r.win)
	}
	visit()
	sample("pass1")
	visit()
	sample("pass2")
	typing := false
	mygo.RunOnMain(func() {
		st := e.stateAt()
		for _, id := range st.Order {
			o := st.Elements[id]
			if o["type"] == "text" && o["x-locked"] != true && o["x-kind"] == nil {
				e.editObject(id)
				if e.text != nil {
					e.text.doc.InsertText("123 · 文字排版")
					typing = true
					break
				}
			}
		}
	})
	if typing {
		draw(r.win)
		sample("text")
		mygo.RunOnMain(func() { e.cancelText() })
	}
	motion := false
	mygo.RunOnMain(func() {
		if len(e.cv.Plan.Steps) > 0 {
			r.index = 1
			r.refresh()
			e.sample(float64(e.cv.Plan.Steps[0].Duration)/2, nil)
			motion = true
		}
	})
	if motion {
		draw(r.win)
		sample("animation")
		mygo.RunOnMain(func() { e.sample(math.Inf(1), nil); r.index = 0; r.refresh() })
	}
	sh := r.play(readingView)
	draw(sh.audience)
	draw(sh.speaker)
	sample("presenter")
	profile("show")
	mygo.RunOnMain(r.stopShow)
	sh = nil
	draw(r.win)
	sample("endShow")
	temp, err := os.MkdirTemp("", "deziroslides-benchmark-")
	checkDesktop(err)
	defer os.RemoveAll(temp)
	checkDesktop(r.doc.Save(filepath.Join(temp, "snapshot.dzs")))
	sample("save")
	r.open(store.NewPresentation())
	draw(r.win)
	sample("closed")
	time.Sleep(1200 * time.Millisecond)
	sample("idle")
	if os.Getenv("SLIDES_MEMORY_LONG") != "" {
		time.Sleep(14 * time.Second)
		sample("idle-15")
		profile("idle")
	}
}
