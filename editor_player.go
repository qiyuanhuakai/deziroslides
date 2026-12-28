package main

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) stopOptions(plan *store.Plan) []desktop.Choice {
	options := []desktop.Choice{{ID: "0", Label: d.T("base")}}
	for i := range plan.Steps {
		row := recAt(store.List(plan.Doc["steps"]), i)
		title := store.Str(row["title"])
		if title == "" {
			title = recID(row)
		}
		options = append(options, desktop.Choice{ID: strconv.Itoa(i + 1), Label: fmt.Sprintf("%02d   %s", i+1, title)})
	}
	return options
}

// Both previews sample the same clock. Link by stable step ID across an
// insertion, and allow independent selection when a step was removed.
func (d *editDialog) planPlayer(left, right *store.Plan, initial int) {
	if left == nil && right == nil {
		return
	}
	pair := left != nil && right != nil
	if left == nil {
		left = right
	}
	plans := []*store.Plan{left}
	if pair {
		plans = append(plans, right)
	}
	evals := []*stage.Evaluator{}
	renderers := []*stage.Renderer{}
	for _, plan := range plans {
		ev, err := stage.NewEvaluator(plan)
		if err != nil {
			d.hint(d.h.fileError(err))
			return
		}
		evals = append(evals, ev)
		_, r := stage.Select(plan, "stageNative")
		renderers = append(renderers, r)
		ui.OnCleanup(r.Release)
	}
	var one *inputValue
	other := ui.NewSignal("0")
	pos := ui.NewSignal(1.)
	overlay, unlink, playing := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	var timer func()
	cancel := func() {
		if timer != nil {
			timer()
			timer = nil
		}
		playing.Set(false)
	}
	ui.OnCleanup(cancel)
	selectFirst := func() {
		index := strconv.Itoa(max(0, min(initial, len(left.Steps))))
		options := d.stopOptions(left)
		if d.entry == nil {
			one = d.pick("step", index, options)
			return
		}
		one = ui.NewSignal(index)
		options[0].Label = d.T("entryBefore")
		d.header("entrySample")
		ui.Dynamic(func() {
			d.Select(d.T("entrySample"), one.Get(), options, func(key string) { cancel(); one.Set(key); pos.Set(1) }).Style(s.Width(s.Fill))
		})
		d.entry.seek = func(i, ms int) {
			cancel()
			one.Set(strconv.Itoa(i))
			pos.Set(min(1., float64(ms)/float64(max(1, left.At(i).Duration))))
		}
	}
	link := func(index int) int {
		if index == 0 {
			return 0
		}
		if right == nil {
			return -1
		}
		id := recID(recAt(store.List(left.Doc["steps"]), index-1))
		if id != "" {
			if idx := right.Index(id); idx > 0 {
				return idx
			}
		}
		return -1
	}
	if pair {
		d.pair(selectFirst, func() {
			ui.Dynamic(func() {
				index, _ := strconv.Atoi(one.Get())
				to := link(index)
				if to < 0 || unlink.Get() {
					if to < 0 {
						d.hint(d.T("reviewSeparate"))
					}
					other = d.pick("reviewCandidate", strconv.Itoa(max(0, to)), d.stopOptions(right))
					return
				}
				d.header("reviewCandidate")
				d.hint(d.stopOptions(right)[to].Label)
			})
		})
		ui.Row().Style(centeredRow).Children(func() {
			d.Toggle(d.T("reviewOverlay"), false, overlay.Set).Style(fillRest)
			d.Toggle(d.T("reviewUnlink"), false, unlink.Set).Style(fillRest)
		})
	} else {
		selectFirst()
	}
	indices := func() []int {
		i, _ := strconv.Atoi(one.Get())
		if !pair {
			return []int{i}
		}
		j := link(i)
		if unlink.Get() || j < 0 {
			j, _ = strconv.Atoi(other.Get())
		}
		return []int{i, j}
	}
	duration := func() int {
		ms := 0
		for side, i := range indices() {
			ms = max(ms, plans[side].At(i).Duration)
		}
		return ms
	}
	play := func() {
		if playing.Peek() {
			cancel()
			return
		}
		ms := duration()
		if ms <= 0 {
			return
		}
		playing.Set(true)
		pos.Set(0)
		since := time.Now()
		var tick func()
		tick = func() {
			if !d.active() {
				cancel()
				return
			}
			v := min(1., float64(time.Since(since).Microseconds())/(float64(ms)*1e3))
			pos.Set(v)
			if v >= 1 {
				cancel()
				return
			}
			timer = d.ctx.After(time.Second/60, tick)
		}
		tick()
	}
	if !pair && d.previewMS != nil && initial > 0 && initial <= len(left.Steps) {
		pos.Set(min(1., max(0., float64(*d.previewMS)/float64(max(1, left.At(initial).Duration)))))
	}
	if !pair && d.keyCursor != nil {
		ui.Dynamic(func() {
			cursor := d.keyCursor.Get()
			if index, fraction, ok := cursor.locate(left); ok {
				cancel()
				one.Set(strconv.Itoa(index))
				pos.Set(fraction)
			}
		})
	}
	transport := func() {
		ui.Row().Style(centeredRow).Children(func() {
			ui.Dynamic(func() {
				key := "preview"
				if pair {
					key = "reviewPlay"
				}
				if playing.Get() {
					key = "pause"
				}
				d.Button(d.T(key), false, duration() == 0, play)
			})
			ui.StepSlider(pos, 0, 1, .001).Style(fillRest).Label(d.T("reviewTime"))
			ui.Dynamic(func() { ui.Text(fmt.Sprintf("%.0f ms", pos.Get()*float64(duration()))).Style(s.Width(86), smallLabel) })
		})
	}
	if d.entry == nil {
		transport()
	} else {
		ui.Dynamic(func() {
			if duration() == 0 {
				key := "timeInstant"
				if one.Get() == "0" {
					key = "entryBeforeHint"
				}
				ui.Text(d.T(key)).Style(smallLabel, s.SingleLine(true)).Tooltip(d.T(key))
				return
			}
			transport()
		})
	}
	ui.Dynamic(func() {
		at := pos.Get() * float64(duration())
		indices := indices()
		if d.entry != nil {
			d.entry.step = indices[0]
			d.entry.ms = int(at + .5)
		}
		frames := []*stage.Delta{}
		for side, index := range indices {
			f, err := evals[side].Sample(index, min(float64(plans[side].At(index).Duration), at), nil)
			if err != nil {
				d.hint(d.h.fileError(err))
				return
			}
			frames = append(frames, &stage.Delta{Frame: *f})
		}
		pane := func(i int) ui.Element {
			return ui.Box().Style(s.Width(s.Fill), s.Height(204), s.NoShrink(true), s.Overflow(s.Clip), s.Radius(6)).Draw(func(p *ui.Painter, rect ui.Rect) { renderers[i].Paint(p, rect, frames[i]) })
		}
		if !pair {
			pane(0).Style(s.Height(256))
			return
		}
		if overlay.Get() {
			ui.Box().Style(s.Height(245), s.Position(s.Relative), s.NoShrink(true)).Children(func() {
				pane(0).Style(s.Height(s.Fill))
				pane(1).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Height(s.Fill), s.Opacity(.5))
			})
			return
		}
		d.pair(func() { d.header("reviewCurrent"); pane(0) }, func() { d.header("reviewCandidate"); pane(1) })
	})
}
