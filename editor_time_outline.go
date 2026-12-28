package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The projected corners live solely in the editing view. In particular,
// the speculative sample never becomes the frame used for hits or exports.
type timeOutline struct {
	id, reason string
	hasBox     bool
	corners    [4]ui.Point
}

func (g *timeOutline) label(t func(string) string) string {
	msg := t(g.reason)
	if g.hasBox {
		msg += " " + t("timeOutline")
	}
	return msg
}

func (e *nativeEditor) closestSource(id string) (string, int) {
	if e.clock.playing || e.clock.dragging {
		return "", 0
	}
	e.timePoints()
	dist := e.cv.Plan.At(e.cv.Index).Duration + 1
	var best clockMark
	for _, mark := range e.clock.events.all {
		if mark.object != id || len(mark.op) < 2 {
			continue
		}
		delta := max(mark.ms-e.clock.ms, e.clock.ms-mark.ms)
		if delta < dist {
			dist, best = delta, mark
		}
	}
	return best.op, best.ms
}

func (e *nativeEditor) showHiddenOutline(id string, preferred int) {
	if id == "" || e.cv == nil || e.eval == nil || e.cv.Index == 0 {
		return
	}
	if !e.inTime() && !e.scheduleSeek(preferred, true) {
		return
	}
	e.choose([]string{id})
	if len(e.selection) > 0 {
		return
	}
	g := &timeOutline{id: id, reason: "timeNotVisible"}
	times := []int{e.clock.ms, preferred}
	if uid, ms := e.closestSource(id); uid != "" {
		times = append(times, ms, ms+1, ms-1)
	}
	e.timePoints()
	for _, mark := range e.clock.events.all {
		if mark.object == id && mark.kind == "create" {
			times = append(times, mark.ms, mark.ms+1)
			break
		}
	}
	step := e.cv.Plan.At(e.cv.Index)
	seen := map[int]bool{}
	for _, ms := range times {
		if ms < 0 || ms > step.Duration || seen[ms] {
			continue
		}
		seen[ms] = true
		scene := e.stateAt()
		if ms != e.clock.ms {
			f, err := e.eval.Sample(e.cv.Index, float64(ms), e.editOptions(e.cv.Index, O{"editClock": true, "flat": e.cv.Ortho}))
			if err != nil || f == nil || f.EditFrame == nil {
				continue
			}
			scene = f.EditFrame.State(step.S)
		}
		if scene.Elements[id] == nil {
			continue
		}
		edit := map[string]O{}
		for owner := id; owner != "" && edit[owner] == nil && len(edit) < 64; {
			o := scene.Elements[owner]
			if o == nil {
				break
			}
			if o["visible"] == false || store.Num(o["opacity"], 1) <= .002 {
				if owner == id {
					g.reason = "timeSelfHidden"
				} else {
					g.reason = "timeParentHidden"
				}
			} else if g.reason == "timeNotVisible" && (o["mask"] != nil || o["clip"] != nil) {
				g.reason = "timeClipped"
			}
			edit[owner] = O{"visible": true, "opacity": 1., "mask": nil, "clip": nil}
			owner = store.Str(o["parentId"])
		}
		f, err := e.eval.Sample(e.cv.Index, float64(ms), e.editOptions(e.cv.Index, O{"edit": edit, "handles": true, "flat": e.cv.Ortho}))
		if err != nil || f == nil {
			continue
		}
		n := f.ByID(id)
		if n == nil || n.Box[2] <= 0 || n.Box[3] <= 0 {
			continue
		}
		g.corners = nodeCorners(canvasTransform{k: 1}, e.interactionNode(n))
		g.hasBox = true
		break
	}
	e.clock.ghost = g
	e.clock.signal()
	e.repaint()
	e.notify(g.label(e.h.prefs.T))
}
