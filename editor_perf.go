package main

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/diagnostics"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type perfSample struct {
	ElapsedMS                              int64
	Memory                                 diagnostics.Memory
	Pool                                   resource.Stats
	History                                store.HistoryUsage
	Pages, Assets, Windows, ThumbnailQueue int
	OriginalPixels                         int64
	Workspace                              string
	Canvas                                 [2]int
	Scale                                  float32
}
type frameSample struct {
	Action                                                     string
	ElapsedMS, InputUS, EvaluateUS, PaintUS, LayoutUS, ImageUS int64
}
type perfTrace struct {
	playback     *liveTrace
	active       bool
	stop         func()
	began, input time.Time
	evaluation   time.Duration
	action       string
	frames       [240]frameSample
	count, slow  int
	samples      []perfSample
}

func (e *nativeEditor) traceAction(key string) {
	a := e.perf
	if a == nil || !a.active || !a.input.IsZero() {
		return
	}
	a.input = time.Now()
	a.action = key
}
func (e *nativeEditor) startPaint() func() {
	trace := e.perf
	start := time.Now()
	timer := &stage.PaintTiming{}
	e.renderer.Trace = timer
	return func() {
		e.renderer.Trace = nil
		now := time.Now()
		v := frameSample{Action: "perfIdle", ElapsedMS: now.Sub(trace.began).Milliseconds(), EvaluateUS: trace.evaluation.Microseconds(), PaintUS: now.Sub(start).Microseconds(), LayoutUS: timer.Layout.Microseconds(), ImageUS: timer.Image.Microseconds()}
		if !trace.input.IsZero() {
			v.InputUS = now.Sub(trace.input).Microseconds()
			v.Action = trace.action
		}
		if v.PaintUS+v.EvaluateUS > 16667 {
			trace.slow++
		}
		trace.frames[trace.count%len(trace.frames)] = v
		trace.count++
		trace.input = time.Time{}
		trace.evaluation = 0
	}
}
func (a *perfTrace) recent() []frameSample {
	n := min(len(a.frames), a.count)
	out := make([]frameSample, 0, n)
	for i := a.count - n; i < a.count; i++ {
		out = append(out, a.frames[i%len(a.frames)])
	}
	return out
}
func (e *nativeEditor) endTrace() {
	if e.perf == nil {
		return
	}
	if e.perf.active {
		e.rememberGraphics(e.perf.playback)
	}
	e.perf.active = false
	if e.perf.stop != nil {
		e.perf.stop()
		e.perf.stop = nil
	}
}
func (e *nativeEditor) startTrace() {
	e.endTrace()
	a := &perfTrace{active: true, began: time.Now()}
	e.perf = a
	var tick func()
	tick = func() {
		if !a.active || e.perf != a {
			return
		}
		if len(a.samples) >= 90 {
			a.samples = slices.Delete(a.samples, 0, 1)
		}
		a.samples = append(a.samples, e.measureNow())
		a.stop = e.ctx.After(2*time.Second, tick)
	}
	tick()
}
func (e *nativeEditor) measureNow() perfSample {
	v := perfSample{Memory: diagnostics.MemoryNow(), Pool: resource.Shared.Snapshot(), History: e.h.doc.HistoryUsage(), Windows: 1, Scale: e.scaleDPI, Workspace: e.h.shell.Workspace(), ThumbnailQueue: len(e.thumbs.queue)}
	if e.perf != nil {
		v.ElapsedMS = time.Since(e.perf.began).Milliseconds()
	}
	r := e.plane.Bounds()
	v.Canvas = [2]int{int(r.W), int(r.H)}
	if show := e.h.show; show != nil {
		if show.audience != nil && !show.audience.IsDestroyed() {
			v.Windows++
		}
		if show.speaker != nil && !show.speaker.IsDestroyed() {
			v.Windows++
		}
	}
	snap := e.h.doc.Visible()
	if snap.Book != nil {
		v.Pages = len(snap.Book.Pages)
	}
	for _, item := range store.List(snap.Doc["assets"]) {
		a := store.Obj(item)
		v.Assets++
		v.OriginalPixels += int64(store.Num(a["width"], 0)) * int64(store.Num(a["height"], 0))
	}
	return v
}
func (e *nativeEditor) performanceJSON(v perfSample) string {
	report := O{"version": version, "go": runtime.Version(), "os": runtime.GOOS, "arch": runtime.GOARCH, "renderer": "MyGo Native", "graphics": e.gpu.info, "graphicsPreference": e.h.prefs.Graphics, "untracked": []string{"driver allocations", "native fonts", "JS", "hardware codecs", "OS surfaces"}, "snapshot": v}
	if e.perf != nil {
		report["editClock"] = e.clock.stats
		report["editCache"] = O{"objects": len(e.clock.sources), "tracks": len(e.clock.drivers), "positions": len(e.clock.saved), "video": len(e.clock.media)}
		report["frames"] = e.perf.recent()
		report["samples"] = e.perf.samples
		if t := e.perf.playback; t != nil {
			report["playback"] = t.report()
		}
	}
	return indentJSON(report)
}
func (e *nativeEditor) showPerformance() {
	d := e.newDialog("perfView", 735)
	t := d.T
	v := e.measureNow()
	d.build = func() {
		d.hint(t("perfIntro"))
		line := func(k, value string) {
			ui.Row().Style(centeredRow).Children(func() {
				ui.Text(t(k)).Style(fillRest, s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				ui.Text(value).Style(s.FontSize(13), s.SingleLine(true)).Selectable()
			})
		}
		mb := func(n uint64) string {
			if n == 0 {
				return "—"
			}
			return fmt.Sprintf("%.1f", float64(n)/1048576)
		}
		m := v.Memory
		d.header("perfSystem")
		line("perfResident", strings.Join([]string{mb(m.Resident), mb(m.PrivateResident), mb(m.PrivateCommit), mb(m.PeakResident)}, "  /  "))
		if m.Proportional != 0 {
			line("PSS", mb(m.Proportional))
		}
		line("perfGo", strings.Join([]string{mb(m.HeapLive), mb(m.GoRetained), mb(m.HeapReleased)}, "  /  "))
		line("perfDoc", fmt.Sprintf("%d   ·   %d   ·   %d / %d   ·   %d", v.Pages, v.Assets, v.History.Undo, v.History.Redo, v.ThumbnailQueue))
		ui.Divider()
		line("perfCache", fmt.Sprintf("%.1f / %.1f MiB   ·   ↑ %.1f", float64(v.Pool.Total)/1048576, float64(v.Pool.Limit)/1048576, float64(v.Pool.Peak)/1048576))
		d.hint(t("perfFields"))
		for i, k := range []resource.Kind{resource.Pixels, resource.Encoded, resource.Thumbnails, resource.Layouts, resource.Charts, resource.SVG, resource.Surfaces, resource.Traces, resource.Previews, resource.Codec} {
			u := v.Pool.ByKind[k]
			label := []string{"perfPixels", "perfEncoded", "perfThumbnails", "perfLayouts", "perfCharts", "SVG", "perfSurfaces", "perfTraceMasks", "perfPreviews", "perfCodec"}[i]
			line(label, fmt.Sprintf("%.2f   ·   %.2f   ·   %.2f   ·   %d / %d   ·   %d", float64(u.Active)/1048576, float64(u.Cold)/1048576, float64(u.Pending)/1048576, u.Hits, u.Misses, u.Evictions))
		}
		ui.Divider()
		e.graphicsControls(d, line)
		d.hint(t("perfExplain"))
		ui.Divider()
		d.header("perfPlayback")
		if e.perf != nil && e.perf.playback != nil {
			p := e.perf.playback
			line("perfSubmits", fmt.Sprintf("%d  /  %d  /  %d", p.Submitted, p.Requested, p.Stale+p.Superseded+p.Invalidated+p.Coalesced))
			line("perfMonitor", fmt.Sprintf("%d  /  %d  /  %.1f ms", p.MonitorPaints, p.MonitorSkipped, float64(p.PrefetchUS)/1000))
			trio := func(key string, v distribution) {
				if v.Samples != 0 {
					line(key, fmt.Sprintf("%.1f  /  %.1f  /  %.1f ms", float64(v.MedianUS)/1000, float64(v.P95US)/1000, float64(v.MaxUS)/1000))
				}
			}
			recent := p.recent()
			if len(recent) != 0 {
				last := recent[len(recent)-1]
				backend := "perfSW"
				if last.Accelerated {
					backend = "perfHW"
				}
				line("perfViewport", fmt.Sprintf("%d × %d   ·   %.2f×   ·   %s", last.Physical[0], last.Physical[1], last.PixelRatio, t(backend)))
				line("perfTraceTile", fmt.Sprintf("%d / %d   ·   %d / %d", last.Traces.LayerHits, last.Traces.LayerBuilds, last.Traces.SoftwareRuns, last.Traces.SoftwarePixels))
				d.hint(t("perfLiveMetrics"))
				summary := groupLive(recent)["all"]
				trio("perfLiveSample", summary.Sample)
				trio("perfLiveWait", summary.MainWait)
				trio("perfLivePaint", summary.Paint)
				trio("perfLiveInterval", summary.Interval)
				trio("perfLiveInput", summary.Input)
				graphicsSummary(d, line, recent)
			}
		}
		d.hint(t("perfLiveLimit"))
		ui.Divider()
		d.header("perfRecent")
		if a := e.perf; a != nil {
			line("perfFrames", fmt.Sprintf("%d   ·   %d   ·   %d", a.count, a.slow, len(a.samples)))
			d.hint(t("perfTimes"))
			rows := a.recent()
			slices.Reverse(rows)
			for _, f := range rows[:min(10, len(rows))] {
				line(f.Action, fmt.Sprintf("%.1f   ·   %.1f   ·   %.1f   ·   %.1f   ·   %.1f", float64(f.InputUS)/1000, float64(f.EvaluateUS)/1000, float64(f.PaintUS)/1000, float64(f.LayoutUS)/1000, float64(f.ImageUS)/1000))
			}
		} else {
			d.hint(t("perfNotRunning"))
		}
	}
	d.footer = func() {
		label := "perfStart"
		if e.perf != nil && e.perf.active {
			label = "perfStop"
		}
		d.Button(t(label), false, false, func() {
			if e.perf != nil && e.perf.active {
				e.endTrace()
				e.showPerformance()
			} else {
				e.startTrace()
				d.dismiss()
			}
		})
		d.Button(t("perfOnce"), false, false, e.showPerformance)
		d.Button(t("perfCopy"), false, false, func() {
			err := writeSlideClip(e.performanceJSON(v))
			if err == nil {
				d.msg.Set(t("perfCopied"))
			} else {
				d.report(err)
			}
		})
	}
	d.show()
}
