package main

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Snapshot the first selected character (or the current typing style) before
// committing a draft. Resolve inherited type against the source, not the target.
func (x *inlineEdit) brushSample() *rt.Attributes {
	a := x.doc.Formatting().Attributes
	if l, r := x.span(); l != r {
		a = x.doc.Text().AttributesAt(l)
	}
	base := store.TextFormatting([]O{{"style": x.style}})
	if a.Font == "" {
		a.Font = base.Family
	}
	if a.Size <= 0 {
		a.Size = float32(base.Size)
	}
	if a.Color.A == 0 {
		a.Color, _ = s.ParseHex(base.Color)
	}
	a.Link = ""
	a.Attachment = nil
	if a.Tag != "super" && a.Tag != "sub" {
		a.Tag = ""
	}
	return &a
}

// The target is a transient selection. It never owns the IME, mutates the
// clipboard or creates undo records until the pointer is released.
func (e *nativeEditor) pressBrush(id string, at ui.Point) error {
	obj := e.stateAt().Elements[id]
	if e.cv.ReadOnly || obj["x-locked"] == true {
		return errors.New(e.h.prefs.T("unlockFirst"))
	}
	n := e.frame.ByID(id)
	if n == nil || n.Master || store.Str(obj["x-kind"]) != "" || (obj["type"] != "text" && obj["type"] != "shape") || obj["x-timeFields"] == true {
		return errors.New(e.h.prefs.T("fx.unavailable"))
	}
	prop := "content"
	if obj["type"] == "shape" {
		prop = "text"
	}
	x := e.textOnNode(n, obj, prop)
	if x.doc.Text().Len() == 0 {
		return errors.New(e.h.prefs.T("nothingToBrush"))
	}
	i := x.hit(at)
	x.doc.SetSelection(i, i)
	e.brush.rangeDraft = x
	e.repaint()
	return nil
}

func (e *nativeEditor) dragBrush(ev ui.PointerEvent) error {
	b := e.brush
	x := b.rangeDraft
	if ev.Kind != ui.PointerMove && ev.Kind != ui.PointerRelease && ev.Kind != ui.PointerCancel {
		return nil
	}
	e.repaint()
	if ev.Kind != ui.PointerMove {
		b.rangeDraft = nil
	}
	if ev.Kind == ui.PointerCancel {
		return nil
	}
	if e.cv.ReadOnly || x.rev != e.cv.Revision || x.scene != e.h.sceneID || x.base != e.frame.ByID(x.id) || e.stateAt().Elements[x.id]["x-locked"] == true {
		b.rangeDraft = nil
		return errors.New(e.h.prefs.T("editConflict"))
	}
	l, _ := x.doc.Selection()
	r := x.hit(ui.Point{X: ev.X, Y: ev.Y})
	x.doc.SetSelection(l, r)
	if ev.Kind == ui.PointerMove {
		return nil
	}
	if l == r {
		x.doc.SetSelection(0, x.doc.Text().Len())
	}
	x.doc.Format(func(a *rt.Attributes) {
		if a.Attachment != nil {
			return
		}
		link, tag := a.Link, a.Tag
		*a = *b.sample
		a.Link = link
		if tag != "" && tag != "super" && tag != "sub" {
			a.Tag = tag
		}
	})
	patch := x.patch()
	if n := x.node(); n != nil && (n.Width != x.base.Width || n.Height != x.base.Height) {
		patch["w"] = float64(n.Width)
		patch["h"] = float64(n.Height)
	}
	if err := e.h.act("patch", jsonText(O{"revision": x.rev, "patches": O{x.id: patch}})); err != nil {
		return err
	}
	e.choose([]string{x.id})
	if !b.sticky {
		e.endBrush()
	}
	return nil
}
