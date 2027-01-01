package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/graphics"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"strings"
	"time"
)

var processGPU = graphics.Auto

func configureGraphics(p desktop.Prefs) {
	cfg := graphics.Config{Mode: graphics.Preference(p.Graphics)}
	if p.GPUHistory != nil {
		cfg.Recent = p.GPUHistory[:]
	}
	if graphics.ConfigureWindow(cfg) {
		processGPU = cfg.Mode
	}
}

type graphicsDisplay struct {
	info    graphics.Frame
	checked time.Time
}

func (g *graphicsDisplay) observe(p *ui.Painter) {
	// Query on first draw and device changes. Keep adapter enumeration and
	// driver calls out of steady-state pointer handling.
	if g.checked.IsZero() || g.info.Hardware != p.Accelerated() || time.Since(g.checked) > 3*time.Second {
		g.info = graphics.Device(p)
		g.checked = time.Now()
	}
}
func graphicsLabel(p desktop.Prefs, mode string) string {
	switch graphics.Preference(mode) {
	case graphics.High:
		return p.T("gpuHigh")
	case graphics.System:
		return p.T("gpuSystem")
	}
	return p.T("gpuAuto")
}

func (e *nativeEditor) setGraphics(v string) error {
	old := e.h.prefs.Graphics
	e.h.prefs.Graphics = graphics.Preference(v)
	if e.h.win != nil {
		if err := e.h.writePrefs(); err != nil {
			e.h.prefs.Graphics = old
			return err
		}
	}
	return nil
}
func (e *nativeEditor) graphicsControls(d *editDialog, line func(string, string)) {
	t := d.T
	d.header("gpuPanel")
	active := ui.NewSignal(graphics.Preference(e.h.prefs.Graphics))
	if graphics.Supported {
		var options []desktop.Choice
		for _, v := range []string{graphics.Auto, graphics.High, graphics.System} {
			options = append(options, desktop.Choice{ID: v, Label: graphicsLabel(d.Prefs, v)})
		}
		ui.Row().Style(centeredRow).Children(func() {
			ui.Text(t("gpuChoice")).Style(fillRest, s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			d.Select(t("gpuChoice"), active.Peek(), options, func(v string) {
				if err := e.setGraphics(v); err != nil {
					d.err.Set(err.Error())
					return
				}
				active.Set(v)
			}).Style(s.Width(288))
		})
		ui.Dynamic(func() {
			if active.Get() != processGPU {
				d.hint(fmt.Sprintf(t("gpuRestart"), graphicsLabel(d.Prefs, processGPU)))
			} else {
				d.hint(t("gpuPolicy"))
			}
		})
	} else {
		d.hint(t("gpuUnavailable"))
	}
	graphicsLine(d, line, e.gpu.info, "gpuEditor")
}
func graphicsLine(d *editDialog, line func(string, string), f graphics.Frame, label string) {
	t := d.T
	text := f.Backend
	if text == "" {
		text = t("perfUnknown")
	}
	state := t("perfSW")
	if f.Hardware {
		state = t("perfHW")
	}
	line(label, text+" · "+state)
	if f.Device != "" {
		line("gpuName", f.Device)
	}
	if f.Fallback != "" {
		line("gpuFallback", t("gpuReason-"+f.Fallback))
	}
	if f.Selection != "" && f.Selection != "unavailable" {
		line("gpuDecision", t("gpuReason-"+f.Selection))
	}
	if f.RankAvailable && f.Preferred != "" && !strings.EqualFold(f.Preferred, f.Device) {
		line("gpuPreferred", f.Preferred)
	}
	if f.Budget > 0 {
		line("gpuMemory", fmt.Sprintf("%.0f / %.0f MiB", float64(f.Free)/1048576, float64(f.Budget)/1048576))
	}
	if f.OutputKnown {
		mode := "gpuSame"
		if f.CrossAdapter {
			mode = "gpuCross"
		}
		line("gpuOutput", t(mode))
	}
}
func graphicsSummary(d *editDialog, line func(string, string), rows []liveFrameStats) {
	g := graphicsStats(rows)
	if g.Last == nil {
		return
	}
	graphicsLine(d, line, *g.Last, "gpuAudience")
	pair := func(label string, v distribution) {
		if v.Samples != 0 {
			line(label, fmt.Sprintf("%.2f / %.2f ms · %d", float64(v.MedianUS)/1000, float64(v.P95US)/1000, v.Samples))
		}
	}
	pair("gpuSubmit", g.Submit)
	pair("gpuCrossPresent", g.CrossPresent)
	pair("gpuLocalPresent", g.LocalPresent)
	if g.CrossPresent.Samples+g.LocalPresent.Samples < g.Present.Samples {
		pair("gpuPresent", g.Present)
	}
	if g.Work.Samples > 0 {
		line("gpuWork120", fmt.Sprintf("%.2f / %.2f ms · %d / %d", float64(g.Work.P95US)/1000, float64(g.WorkP99US)/1000, g.Over120Hz, g.Work.Samples))
		if g.Present.Samples != 0 {
			line("gpuNoPresent", fmt.Sprintf("%.2f ms · %d / %d", float64(g.BeforePresent.P95US)/1000, g.OverBeforePresent, g.Work.Samples))
		}
	}
	if g.StreamPaths > 0 {
		line("gpuStream", fmt.Sprintf("%d / %d / %d", g.StreamPaths, g.StreamSegments, g.StreamDraws))
	}
	if g.StreamOverBudget > 0 {
		line("gpuComplexPaths", fmt.Sprint(g.StreamOverBudget))
	}
	line("gpuSpillFrames", fmt.Sprintf("%d / %d", g.SpillFrames, g.ObservedFrames))
	line("gpuSpill", fmt.Sprintf("%d / %d px · %.2f ms", g.SpillPaths, g.SpillPixels, float64(g.SpillUS)/1000))
	line("gpuFinish", fmt.Sprintf("%.2f ms", float64(g.FinishSpillsUS)/1000))
	line("gpuTextures", fmt.Sprintf("%.2f MiB · %.2f ms", float64(g.UploadBytes)/1048576, float64(g.UploadUS)/1000))
	if g.FlipIntervals.Samples > 0 {
		line("gpuRefresh", fmt.Sprintf("%.2f / %.2f ms · %d", float64(g.FlipIntervals.MedianUS)/1000, float64(g.FlipIntervals.P95US)/1000, g.FlipIntervals.Samples))
	}
	d.hint(d.T("gpuTiming"))
}
