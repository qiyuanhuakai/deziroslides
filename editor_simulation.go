package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Replay on an isolated scene plan. Undo discards input, including navigation,
// rather than using the editor's history or the presenter's live session.
func (d *editDialog) simulation() {
	d.width = 785
	d.build = func() {
		plan, err := d.h.doc.Read().InspectScene(d.scene)
		if err != nil {
			d.report(err)
			return
		}
		ev, err := stage.NewEvaluator(plan)
		if err != nil {
			d.report(err)
			return
		}
		_, renderer := stage.Select(plan, "stageNative")
		ui.OnCleanup(renderer.Release)
		d.hint(d.T("simulateTip"))
		step := d.pick("simulateStep", strconv.Itoa(d.cv.Index), d.stopOptions(plan))
		var board ui.Element
		var history []O
		var frame *stage.Frame
		tick := ui.NewSignal(0)
		sample := func(list []O) {
			i, _ := strconv.Atoi(step.Peek())
			f, e := ev.Sample(i, math.Inf(1), O{"interactions": list, "preview": true, "simulate": true, "captureSimulation": true})
			d.report(e)
			if e != nil {
				return
			}
			frame = f
			history = list
			tick.Set(tick.Peek() + 1)
			board.Repaint()
		}
		push := func(a O) {
			if len(history) >= 100 {
				d.err.Set(d.T("simLimit"))
				return
			}
			sample(append(history, a))
		}

		controls := func() []desktop.Choice {
			items := []desktop.Choice{}
			for _, k := range []string{"prev", "next", "simulateBack", "undo", "simulateReset"} {
				disabled := len(history) == 0 && (k == "undo" || k == "simulateReset")
				if k == "simulateBack" {
					disabled = frame == nil || len(store.List(frame.Preview["stack"])) == 0
				}
				items = append(items, desktop.Choice{ID: k, Label: d.T(k), Disabled: disabled})
			}
			return items
		}
		run := func(k string) {
			switch k {
			case "simulateReset":
				sample(nil)
			case "undo":
				if len(history) > 0 {
					sample(history[:len(history)-1])
				}
			case "simulateBack":
				push(O{"type": "return"})
			default:
				push(O{"type": k})
			}
		}
		var start stage.Hit
		board = ui.Box().Focusable().Label(d.T("simulateEvents")).Style(s.Width(s.Fill), s.Height(332), s.NoShrink(true), s.Radius(6), s.Overflow(s.Clip), s.Background(s.RGB(24, 27, 33)), s.Cursor(s.CursorPointer)).
			Draw(func(p *ui.Painter, b ui.Rect) {
				if frame != nil {
					renderer.Paint(p, b, &stage.Delta{Frame: *frame})
				}
			}).OnKey(func(k ui.KeyEvent) bool {
			key := keyName(k.Key)
			if key == "" || key == "Escape" {
				return false
			}
			push(O{"type": "key", "key": key})
			return true
		}).OnPointer(func(e ui.PointerEvent) {
			if frame == nil || e.Button != 0 {
				return
			}
			rect := screenRect(board.Bounds(), frame.Width, frame.Height)
			if e.Kind == ui.PointerCancel {
				start = stage.Hit{}
				return
			}
			if rect.W <= 0 || rect.H <= 0 {
				return
			}
			x := (e.X - rect.X) * frame.Width / rect.W
			y := (e.Y - rect.Y) * frame.Height / rect.H
			if e.Kind == ui.PointerPress {
				board.Focus()
				start = stage.Hit{}
				if x >= 0 && x <= frame.Width && y >= 0 && y <= frame.Height {
					start = frame.Hit(x, y, 3, nil)
				}
				return
			}
			if e.Kind != ui.PointerRelease || start.Frame == nil {
				return
			}
			hit := start
			start = stage.Hit{}
			if hit.Head {
				push(O{"type": "compare", "mode": "single", "ids": []string{hit.View()}})
				return
			}
			end := frame.Hit(x, y, 3, nil)
			if a := previewGesture(hit, end, frame.Preview); a != nil {
				push(a)
			}
		})
		sample(nil)
		ui.Watch(step.Get, func(_, _ string) { sample(nil) })
		d.ContextMenu(board, nil, func() []desktop.Command { return actionsFor(controls(), run) })
		ui.Dynamic(func() {
			tick.Get()
			ui.Row().Style(centeredRow).Children(func() {
				for _, c := range controls() {
					d.Button(c.Label, false, c.Disabled, func() { run(c.ID) })
				}
			})
			if frame == nil {
				return
			}
			var path []string
			for _, v := range append(slices.Clone(store.List(frame.Preview["stack"])), frame.Preview["scene_id"]) {
				id := store.Str(v)
				if id != "" {
					path = append(path, componentName(store.Find(d.deck(), "scenes", id)))
				}
			}
			if id := store.Str(frame.Preview["stage_id"]); id != "" {
				path = append(path, id)
			}
			d.hint(fmt.Sprintf("%s   ·   %s %d   ·   %d / 100", strings.Join(path, " › "), d.T("step"), frame.Step, len(history)))
			vars := []string{}
			for k, v := range store.Obj(frame.Preview["variables"]) {
				vars = append(vars, fmt.Sprintf("%s = %v", k, v))
			}
			slices.Sort(vars)
			if len(vars) > 0 {
				d.hint(strings.Join(vars, "     "))
			}
			d.Button(d.T("branchUse"), true, !canEditBranch(frame), func() {
				if d.rev != d.h.doc.Read().Revision || d.scene != d.h.sceneID {
					d.report(outputProblem("CONFLICT"))
					return
				}
				at := frame
				d.dismiss()
				d.fail(d.editBranchAt(at, d.rev))
			}).Tooltip(d.T("branchHelp"))
			if len(frame.Issues) > 0 {
				d.hint(strings.Join(frame.Issues, " · "))
			}
		})
	}
}
