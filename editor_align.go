package main

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

const alignmentModes = "snapLeft centerX snapRight snapTop centerY snapBottom spreadX spreadY equalWidth equalHeight equalBoth exchangeXY specifiedGapX specifiedGapY packRows"

type alignItem struct {
	id     string
	rect   ui.Rect
	fixed  bool
	dx, dy float32
}

func (e *nativeEditor) alignRelative() string {
	if len(e.selection) < 2 {
		return "relativeSlide"
	}
	if e.keyObject != "" {
		return "relativeKey"
	}
	return "relativeSelection"
}
func (e *nativeEditor) setKey(id string) {
	if id != "" && !slices.Contains(e.selection, id) {
		return
	}
	e.keyObject = id
	e.repaint()
}
func (e *nativeEditor) keyMenu() desktop.Command {
	t := e.h.prefs.T
	var options []desktop.Command
	for _, id := range e.selection {
		label := e.objectName(id)
		if e.keyObject == id {
			label = "✓  " + label
		}
		options = append(options, desktop.Command{Label: label, Run: func() { e.setKey(id) }})
	}
	if e.keyObject != "" {
		options = append(options, desktop.Command{Label: t("forgetKey"), Run: func() { e.setKey("") }})
	}
	return desktop.Command{Label: t("chooseKey"), Children: options}
}
func (e *nativeEditor) arrangeNow(mode string) error {
	if strings.HasPrefix(mode, "specified") || mode == "packRows" || mode == "alignObjects" {
		e.tool("alignObjects")
		return nil
	}
	changes, err := e.arrangement(mode, e.alignRelative(), e.keyObject, 16, 2)
	if err != nil || len(changes) == 0 {
		return err
	}
	return e.applyCanvasEdits(changes)
}

// Use the same relation-aware projection as a drag. Both a quick action and
// a gesture map world deltas back into each object's parent coordinates.
func (e *nativeEditor) applyCanvasEdits(changes map[string]O) error {
	if len(changes) == 0 {
		return nil
	}
	if e.cv.ReadOnly || e.frame == nil {
		return errors.New(e.h.prefs.T("invalid"))
	}
	rev := e.cv.Revision
	e.sample(math.Inf(1), changes)
	if e.problem != "" {
		return errors.New(e.problem)
	}
	return e.commitPatches(rev, changes)
}
func (e *nativeEditor) arrangement(mode, ref, key string, gap float32, cols int) (map[string]O, error) {
	t := e.h.prefs.T
	bad := func(k string) (map[string]O, error) { return nil, errors.New(t(k)) }
	if e.frame == nil || len(e.selection) == 0 {
		return bad("needSelection")
	}
	if ref != "relativeKey" {
		key = ""
	}
	state := e.stateAt()
	items := []*alignItem{}
	lookup := map[string]*alignItem{}
	for _, id := range e.selection {
		o := state.Elements[id]
		if o == nil || o["type"] == "edge" || o["x-master"] == true || o["x-plane"] == true {
			continue
		}
		if o["x-containerId"] != nil && (e.h.scope == "global" || e.cv.Index == 0) {
			return bad("inContainer")
		}
		item := &alignItem{id: id, fixed: o["x-locked"] == true || id == key}
		lookup[id] = item
		items = append(items, item)
	}
	for _, n := range e.frame.Nodes {
		if n.Master || n.ComparisonOnly || n.Alpha <= .01 {
			continue
		}
		a := lookup[n.ID]
		if a == nil {
			a = lookup[e.member(n.ID, state)]
		}
		if a == nil {
			continue
		}
		a.rect = mergeBounds(a.rect, ui.Rect{X: n.Box[0], Y: n.Box[1], W: n.Box[2], H: n.Box[3]})
	}
	items = slices.DeleteFunc(items, func(a *alignItem) bool { return a.rect.W <= 0 || a.rect.H <= 0 })
	if len(items) == 0 || key != "" && (lookup[key] == nil || lookup[key].rect.W <= 0) {
		return bad("needSelection")
	}
	bounds := ui.Rect{}
	for _, a := range items {
		bounds = mergeBounds(bounds, a.rect)
	}
	target := bounds
	base := items[0]
	if key != "" {
		base = lookup[key]
		target = base.rect
	}
	page := ui.Rect{W: e.frame.Width, H: e.frame.Height}
	if ref == "relativeSlide" {
		target = page
	}
	edits := map[string]O{}
	n := len(items)
	out := func(x, y, w, h float32) bool { return x < -.01 || y < -.01 || x+w > page.W+.01 || y+h > page.H+.01 }
	switch mode {
	case "equalWidth", "equalHeight", "equalBoth":
		if n < 2 {
			return bad("needSelection")
		}
		for _, a := range items {
			if a == base || a.fixed {
				continue
			}
			obj, origin := state.Elements[a.id], state.Elements[base.id]
			if obj["type"] == "group" || origin["type"] == "group" {
				return bad("sizeGroup")
			}
			patch := O{}
			if mode != "equalHeight" && origin["w"] != nil {
				patch["w"] = origin["w"]
			}
			if mode != "equalWidth" && origin["h"] != nil {
				patch["h"] = origin["h"]
			}
			if len(patch) > 0 {
				edits[a.id] = patch
			}
		}
		return edits, nil
	case "exchangeXY":
		if n != 2 || items[0].fixed || items[1].fixed {
			return bad("swapPair")
		}
		a, b := items[0], items[1]
		a.dx = b.rect.X - a.rect.X + (b.rect.W-a.rect.W)/2
		a.dy = b.rect.Y - a.rect.Y + (b.rect.H-a.rect.H)/2
		b.dx, b.dy = -a.dx, -a.dy
	case "packRows":
		if n < 2 {
			return bad("needSelection")
		}
		cols = min(n, max(1, cols))
		rows := (n + cols - 1) / cols
		ww, hh := make([]float32, cols), make([]float32, rows)
		for i, a := range items {
			ww[i%cols] = max(ww[i%cols], a.rect.W)
			hh[i/cols] = max(hh[i/cols], a.rect.H)
		}
		widths := func(v []float32) float32 {
			sum := float32(0)
			for i, width := range v {
				v[i] = sum
				sum += width + gap
			}
			return sum - gap
		}
		width, height := widths(ww), widths(hh)
		x, y := bounds.X, bounds.Y
		if ref == "relativeSlide" {
			x = (page.W - width) / 2
			y = (page.H - height) / 2
		}
		for i, a := range items {
			if a.fixed {
				x = a.rect.X - ww[i%cols]
				y = a.rect.Y - hh[i/cols]
				break
			}
		}
		if out(x, y, width, height) {
			return bad("arrangeSpace")
		}
		for i, a := range items {
			a.dx = x + ww[i%cols] - a.rect.X
			a.dy = y + hh[i/cols] - a.rect.Y
		}
	default:
		axis := 0
		if strings.HasSuffix(mode, "Y") || mode == "snapTop" || mode == "snapBottom" {
			axis = 1
		}
		span := func(a *alignItem) snapSpan { return spanOf(a.rect, axis) }
		edges := spanOf(target, axis)
		ratio := map[string]float32{"centerX": .5, "centerY": .5, "snapRight": 1, "snapBottom": 1}[mode]
		distribute := strings.HasPrefix(mode, "spread") || strings.HasPrefix(mode, "specified")
		cursor := edges.lo
		if distribute {
			if n < 2 {
				return bad("needSelection")
			}
			slices.SortStableFunc(items, func(a, b *alignItem) int { return cmp.Compare(span(a).lo, span(b).lo) })
			total := float32(0)
			for _, a := range items {
				x := span(a)
				total += x.hi - x.lo
			}
			if key != "" {
				edges = spanOf(bounds, axis)
			}
			if strings.HasPrefix(mode, "spread") {
				gap = (edges.hi - edges.lo - total) / float32(n-1)
			}
			if gap < -.001 {
				return bad("arrangeSpace")
			}
			gap = max(0, gap)
			cursor = edges.lo
			width := total + float32(n-1)*gap
			if ref == "relativeSlide" {
				cursor = (edges.hi - width) / 2
			}
			off := float32(0)
			for _, a := range items {
				b := span(a)
				if a.fixed {
					cursor = b.lo - off
					break
				}
				off += b.hi - b.lo + gap
			}
			if cursor < -.01 || cursor+width > spanOf(page, axis).hi+.01 {
				return bad("arrangeSpace")
			}
		}
		for _, a := range items {
			r := span(a)
			v := edges.lo + ratio*(edges.hi-edges.lo-(r.hi-r.lo)) - r.lo
			if distribute {
				v = cursor - r.lo
				cursor += r.hi - r.lo + gap
			} else if a.fixed {
				continue
			}
			if axis == 0 {
				a.dx = v
			} else {
				a.dy = v
			}
		}
	}
	d := &editGesture{mode: "move", state: state, frame: e.frame, tr: canvasTransform{k: 1}}
	for _, a := range items {
		if abs32(a.dx)+abs32(a.dy) < .001 {
			continue
		}
		if a.fixed {
			return bad("arrangeSpace")
		}
		edits[a.id] = d.patch(a.id, a.dx, a.dy, false)
	}
	return edits, nil
}
