package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
)

// The editor stays at its original stop and playhead. The preview's input
// log is replayed against that same evaluator, never sent to the editor host.
type seqInteraction struct {
	history []O
	first   string
	press   stage.Hit
	shift   bool
}

func (t *motionTimeline) interactive() bool {
	if t.cv == nil || t.cv.Plan == nil {
		return false
	}
	meta := store.Obj(t.cv.Plan.Doc["meta"])
	scene := store.Obj(store.Obj(meta["x-scenes"])[store.Str(meta["x-sceneId"])])
	return len(store.List(scene["events"])) > 0 || len(store.List(scene["controls"])) > 0 || len(store.List(scene["views"])) > 0
}
func (t *motionTimeline) pausePreview() {
	if t.timer != nil {
		t.timer()
		t.timer = nil
	}
	t.playing = false
	t.touch()
}
func (t *motionTimeline) replayPreview(history []O) {
	if t.playIndex == 0 {
		return
	}
	if len(history) > 100 {
		t.warn("simLimit")
		return
	}
	t.pausePreview()
	prev := t.trial.history
	t.trial.history = history
	t.trial.first = ""
	if err := t.frameAt(max(0, t.playIndex), t.playTime, nil); err != nil {
		t.trial.history = prev
		t.report(err)
		return
	}
	t.notice.Set("")
	v := t.frame.Preview
	t.updateTime(int(store.Num(v["step_index"], 0)), int(store.Num(v["position_ms"], 0)))
	t.touch()
}
func (t *motionTimeline) trialEvent(a O) {
	h := t.trial.history
	switch a["type"] {
	case "undo":
		if len(h) > 0 {
			h = h[:len(h)-1]
		}
	case "restart":
		h = nil
	default:
		h = append(h, a)
	}
	t.replayPreview(h)
}
func (t *motionTimeline) trialKey(ev ui.KeyEvent) bool {
	if t.playIndex == 0 {
		return false
	}
	if ev.Key == ui.KeyEscape {
		t.stopPlayback()
		return true
	}
	if !t.interactive() {
		switch ev.Key {
		case ui.KeySpace:
			t.toggle(1)
			return true
		case ui.KeyLeft, ui.KeyRight:
			t.stopPlayback()
			return false
		}
		return true
	}
	if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 {
		if ev.Key == ui.KeyZ {
			t.trialEvent(O{"type": "undo"})
		}
		return true
	}
	key := keyName(ev.Key)
	if key != "" {
		for _, ev := range t.frame.Events {
			if ev["type"] == "key" && (ev["key"] == nil || ev["key"] == key) {
				t.trialEvent(O{"type": "key", "key": key})
				return true
			}
		}
	}
	switch ev.Key {
	case ui.KeyLeft, ui.KeyPageUp:
		t.trialEvent(O{"type": "prev"})
	case ui.KeyRight, ui.KeySpace, ui.KeyPageDown, ui.KeyEnter:
		t.trialEvent(O{"type": "next"})
	case ui.KeyBackspace:
		t.trialEvent(O{"type": "return"})
	default:
		if key != "" {
			t.trialEvent(O{"type": "key", "key": key})
		}
	}
	return true
}
func (t *motionTimeline) trialHit(x, y float32) stage.Hit {
	tr := t.tr()
	if tr.k <= 0 || t.frame == nil {
		return stage.Hit{}
	}
	at := tr.local(x, y)
	if at.X < 0 || at.Y < 0 || at.X > t.frame.Width || at.Y > t.frame.Height {
		return stage.Hit{}
	}
	return t.frame.Hit(at.X, at.Y, 3, nil)
}
func (t *motionTimeline) trialMove(x, y float32) {
	hit := t.trialHit(x, y)
	cur := s.CursorDefault
	if hit.Head || accepts(hit, "activate", "click", "hover", "selection", "drag") || handleSpec(hit) != nil {
		cur = s.CursorPointer
	}
	t.cursor.Set(cur)
}
func (t *motionTimeline) trialPointer(ev ui.PointerEvent) {
	if ev.Kind == ui.PointerCancel {
		t.trial.press = stage.Hit{}
		return
	}
	if ev.Button != 0 {
		return
	}
	if ev.Kind == ui.PointerPress {
		t.plane.Focus()
		if !t.interactive() {
			t.stopPlayback()
			return
		}
		t.trial.press = t.trialHit(ev.X, ev.Y)
		t.trial.shift = ev.Mods&ui.Shift != 0
		if t.trial.press.Frame != nil {
			t.pausePreview()
		}
		return
	}
	if ev.Kind != ui.PointerRelease {
		return
	}
	start := t.trial.press
	t.trial.press = stage.Hit{}
	end := t.trialHit(ev.X, ev.Y)
	if start.Frame == nil || end.Frame == nil {
		return
	}
	if start.Head {
		id := start.View()
		if t.trial.shift {
			switch t.trial.first {
			case id:
				t.trial.first = ""
				t.notice.Set("")
			case "":
				t.trial.first = id
				t.warn("seqCompareNext")
			default:
				t.trialEvent(O{"type": "compare", "mode": "pair", "ids": []string{t.trial.first, id}})
			}
		} else {
			t.trialEvent(O{"type": "compare", "mode": "single", "ids": []string{id}})
		}
		return
	}
	a := previewGesture(start, end, t.frame.Preview)
	if a != nil {
		if a["type"] == "activate" && start.Pane == nil && !accepts(start, "activate", "click", "hover", "selection") {
			a = O{"type": "next"}
		}
		t.trialEvent(a)
	}
}

// Use the same element, column and drag semantics in both preview surfaces.
func previewGesture(start, end stage.Hit, preview O) O {
	if start.View() != end.View() {
		return nil
	}
	a := O{"type": "activate", "viewId": start.View(), "elementId": start.ID(), "x": start.X, "y": start.Y}
	dx, dy := float64(end.X-start.X), float64(end.Y-start.Y)
	if sp := handleSpec(start); sp != nil {
		initial := store.Num(store.Obj(preview["variables"])[store.Str(sp["variableId"])], store.Num(sp["value"], store.Num(sp["min"], 0)))
		return O{"type": "widget", "viewId": start.View(), "controlId": sp["id"], "value": handleValue(sp, initial, dx, dy)}
	}
	if math.Hypot(dx, dy) > 3 && accepts(start, "drag") {
		a["type"] = "drag"
		a["x"] = end.X
		a["y"] = end.Y
		a["dx"] = dx
		a["dy"] = dy
	}
	return a
}
func (t *motionTimeline) trialTools() {
	p := t.h.prefs
	p.ToolIcon("prev", t.msg("prev"), false, false, func() { t.trialEvent(O{"type": "prev"}) })
	p.ToolIcon("next", t.msg("next"), false, false, func() { t.trialEvent(O{"type": "next"}) })
	p.ToolIcon("undo", t.msg("undo")+"  Ctrl+Z", false, len(t.trial.history) == 0, func() { t.trialEvent(O{"type": "undo"}) })
	if len(store.List(t.frame.Preview["stack"])) > 0 {
		p.ToolKey(t.msg("simulateBack"), false, func() { t.trialEvent(O{"type": "return"}) })
	}
	if t.frame.Preview["mode"] == "single" {
		p.ToolKey(t.msg("seqReturnGroup"), false, func() { t.trialEvent(O{"type": "compare", "returnToGroup": true}) })
	}
	if canEditBranch(&t.frame.Frame) {
		p.ToolKey(t.msg("branchUse"), false, func() {
			if t.playIndex != 0 && t.frame != nil {
				t.report(t.editBranchAt(&t.frame.Frame, t.cv.Revision))
			}
		}).Tooltip(t.msg("branchHelp"))
	}
	p.ToolKey(t.msg("simulateReset"), false, func() { t.trialEvent(O{"type": "restart"}) })
	ui.Text(func() string {
		if n := t.notice.Get(); n != "" {
			return n
		}
		return fmt.Sprintf(t.msg("seqTrialTip"), len(t.trial.history))
	}).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(12))
}
