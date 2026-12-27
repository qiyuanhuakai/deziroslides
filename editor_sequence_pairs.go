package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"slices"
)

// Pairing uses the geometry outside this action. In particular a destination
// hidden by the action at t = 0 remains targetable. Only small hit boxes outlive
// the two samples. No synthetic nodes are added to the document.
type seqEndpoint struct {
	id       string
	box      [4]float32
	from, to int
	hidden   bool
}

func destinationIDs(l *seqLane) []string {
	if id := store.Str(l.raw["to"]); id != "" {
		return []string{id}
	}
	return vals(store.List(l.raw["to"]))
}
func (t *motionTimeline) beginPairs(l *seqLane) {
	if l == nil || t.locked(l) {
		t.warn("seqLocked")
		return
	}
	var boxes []seqEndpoint
	dest := destinationIDs(l)
	have, visible := map[string]bool{}, map[string]bool{}
	for _, n := range t.frame.Nodes {
		if n.Alpha > .015 {
			visible[n.ID] = true
		}
	}
	for _, i := range []int{t.source, max(0, t.source-1)} {
		state := t.cv.Plan.At(i).S
		edits := map[string]O{}
		for id, o := range state.Elements {
			if !have[id] && (o["visible"] == false || store.Num(o["opacity"], 1) <= .015) {
				edits[id] = O{"visible": true, "opacity": 1}
			}
		}
		f, err := t.eval.Sample(i, float64(t.cv.Plan.At(i).Duration), O{"contentOnly": true, "edit": edits, "flat": t.cv.Ortho, "noViews": true})
		if err != nil {
			t.report(err)
			return
		}
		for _, n := range f.Nodes {
			if n.Master || n.ComparisonOnly || have[n.ID] || state.Elements[n.ID] == nil || state.Elements[n.ID]["x-locked"] == true || n.Kind == "edge" || n.Box[2] <= 0 || n.Box[3] <= 0 {
				continue
			}
			have[n.ID] = true
			boxes = append(boxes, seqEndpoint{n.ID, n.Box, slices.Index(l.targets, n.ID), slices.Index(dest, n.ID), !visible[n.ID]})
		}
	}
	t.pairBoxes = boxes
	t.pending = "seqPair"
	t.warn("seqPairHint")
	t.repaint()
	t.touch()
}
func (t *motionTimeline) pairHit(x, y float32, except string) string {
	tr := t.tr()
	best := ""
	score := float32(-1)
	for _, item := range t.pairBoxes {
		if item.id == except {
			continue
		}
		b := tr.rect(item.box)
		if !insideRect(b, x, y) {
			continue
		}
		rank := float32(1) / max(1, b.W*b.H)
		if except == "" && item.from >= 0 || except != "" && item.to >= 0 {
			rank += 2
		}
		if rank >= score {
			best, score = item.id, rank
		}
	}
	return best
}
func (t *motionTimeline) drawPairs(p *ui.Painter, tr canvasTransform, l *seqLane, ink s.Color) {
	starts, ends := map[int]ui.Point{}, map[int]ui.Point{}
	for _, v := range t.pairBoxes {
		b := tr.rect(v.box)
		center := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
		col, tag := ink, ""
		switch {
		case v.from >= 0:
			starts[v.from] = center
			tag = fmt.Sprintf("A%d", v.from+1)
		case v.to >= 0:
			col = s.Hex("#229e84")
			ends[v.to] = center
			tag = fmt.Sprintf("B%d", v.to+1)
		default:
			if !v.hidden {
				continue
			}
			col = s.Hex("#919cad")
		}
		if v.hidden {
			p.Fill(b, seqTint(col, 35), 3)
			if tag == "" {
				tag = t.label(v.id)
			}
		}
		p.Border(b, seqTint(col, 195), 1.6, 3)
		if b.W >= 28 && b.H >= 14 && tag != "" {
			if len([]rune(tag)) > 22 {
				tag = string([]rune(tag)[:21]) + "…"
			}
			label := ui.Rect{X: b.X + 1, Y: b.Y + 1, W: min(b.W-2, max(28, float32(len([]rune(tag)))*12+8)), H: min(b.H-2, 20)}
			p.Fill(label, col, 2)
			t.renderer.Label(p, label, tag, 11, 630, s.RGB(255, 255, 255), "center")
		}
	}
	n, m := len(l.targets), len(destinationIDs(l))
	if n == 0 || m == 0 {
		return
	}
	for i := 0; i < max(n, m); i++ {
		a, aok := starts[i%n]
		b, bok := ends[i%m]
		if aok && bok {
			drawSegment(p, a.X, a.Y, b.X, b.Y, 1.6, seqTint(ink, 170))
			drawSeqArrow(p, a, b, ink)
		}
	}
}
