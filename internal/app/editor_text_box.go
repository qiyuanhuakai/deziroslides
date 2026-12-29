package app

import (
	"cmp"
	"errors"
	"maps"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (e *nativeEditor) placeText() error {
	if e.cv.ReadOnly || e.cv.Navigator.Indexing {
		return errors.New(e.h.prefs.T("readonly"))
	}
	if e.cv.Scope == "step-only" && !e.seq.isNextPose() {
		return errors.New(e.h.prefs.T("tempCreate"))
	}
	if e.placing == "placeText" {
		e.placing = ""
		e.cursor.Set(s.CursorDefault)
		e.hint.Set("")
		return nil
	}
	e.endBrush()
	e.starterHidden.Set(e.startKey())
	e.choose(nil)
	e.plane.Focus()
	e.placing = "placeText"
	e.cursor.Set(s.CursorCrosshair)
	e.notify(e.h.prefs.T("placeTextHint"))
	return nil
}
func (e *nativeEditor) boxStyle(o O) O {
	r := e.h.doc.Read()
	meta := store.Obj(r.Doc["meta"])
	if b := r.Book; b != nil {
		page := b.Roots[e.h.sceneID]
		theme := b.Get("themes", cmp.Or(store.Str(page["themeId"]), store.Str(meta["themeId"])))
		master := b.Get("masters", cmp.Or(store.Str(page["masterId"]), store.Str(meta["masterId"])))
		layout := b.Get("layouts", store.Str(page["layoutId"]))
		style, _ := store.ResolvedStyle(store.Str(o["role"]), o, theme, master, layout, page)
		if style["fontFamily"] == nil {
			style["fontFamily"] = cmp.Or(store.Str(meta["x-defaultFont"]), "Segoe UI")
		}
		return style
	}
	return store.Obj(o["style"])
}
func (e *nativeEditor) newTextAt(d *editGesture) {
	e.hint.Set("")
	if e.cv.Revision != d.rev || e.frame == nil {
		return
	}
	tr := d.tr
	r := d.marquee()
	start := tr.local(r.X, r.Y)
	w := float32(160)
	mode := "grow"
	if r.W >= 9 {
		mode = "wrap"
		w = max(16, r.W/tr.k)
	}
	id := store.Unique("text")
	meta := store.Obj(e.h.doc.Read().Doc["meta"])
	style := O{"boxMode": mode, "verticalAlign": "top", "textAlign": "left", "bg": "transparent", "border": "", "borderWidth": 0.}
	maps.Copy(style, store.Obj(meta["x-defaultTextStyle"]))
	style["boxMode"] = mode
	o := O{"id": id, "type": "text", "content": "", "style": style, "x": float64(start.X), "y": float64(start.Y), "w": float64(w)}
	if e.h.doc.Read().Book != nil {
		o["role"] = "Body"
	}
	look := e.boxStyle(o)
	h := max(20, float32(store.Num(look["fontSize"], 26)*store.Num(look["lineHeight"], 1.2)+3))
	o["h"] = float64(h)
	doc := rt.NewDocument(inlineContent("", look))
	n := &stage.Node{ID: id, Kind: "text", Type: "text", Alpha: 1, Width: w, Height: h, Box: [4]float32{start.X, start.Y, w, h}, Transform: [8]float32{1, 0, 0, 1, start.X, start.Y}, Style: look}
	x := &inlineEdit{e: e, doc: doc, id: id, property: "content", rev: e.cv.Revision, scene: e.h.sceneID, initial: doc.Version(), pending: o, fresh: n, style: look, box: n.Box, blink: time.Now()}
	e.text = x
	x.node()
	e.inline.Set(x)
	e.repaint()
}
func (e *nativeEditor) commitNewText(x *inlineEdit) error {
	if strings.TrimSpace(x.doc.Text().PlainText()) == "" {
		e.cancelText()
		return nil
	}
	if x.scene != e.h.sceneID || e.cv.Revision != x.rev {
		return errors.New(e.h.prefs.T("editConflict"))
	}
	item := store.Copy(x.pending)
	store.Apply(item, x.patch())
	if n := x.node(); n != nil {
		item["w"] = float64(n.Width)
		item["h"] = float64(n.Height)
	}
	if e.seq.isNextPose() {
		if err := e.seq.addPoseObject(item); err != nil {
			return err
		}
		e.rememberText(x)
		e.text = nil
		e.inline.Set(nil)
		e.choose([]string{x.id})
		e.plane.Focus()
		return nil
	}
	_, err := e.h.changeScene(x.rev, x.scene, func(doc O, p *store.Plan) error {
		ed := store.Edit{Doc: doc, Plan: p, Scope: e.h.scope, I: e.cv.Index}
		ed.Add(item)
		return nil
	})
	if err != nil {
		return err
	}
	e.rememberText(x)
	e.text = nil
	e.inline.Set(nil)
	e.h.selection = []string{x.id}
	e.h.refresh()
	e.plane.Focus()
	return nil
}
func (x *inlineEdit) fitDraft(n *stage.Node) {
	width, height := x.e.renderer.Growth(n)
	if x.pending != nil && n.Text == "" {
		width = n.Width
	}
	if n.Width == width && n.Height == height && x.pending == nil {
		return
	}
	dx, dy := (width-n.Width)*.5, (height-n.Height)*.5
	n.Width, n.Height = width, height
	m := &n.Transform
	if m[6] == 0 && m[7] == 0 {
		m[4] += dx - (m[0]*dx + m[2]*dy)
		m[5] += dy - (m[1]*dx + m[3]*dy)
	}
	loX, loY, hiX, hiY := float32(math.MaxFloat32), float32(math.MaxFloat32), float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for i, p := range [4][2]float32{{0, 0}, {width, 0}, {width, height}, {0, height}} {
		u, v := n.Point(p[0], p[1])
		n.Quad[i] = [2]float32{u, v}
		loX, loY = min(loX, u), min(loY, v)
		hiX, hiY = max(hiX, u), max(hiY, v)
	}
	n.Box = [4]float32{loX, loY, hiX - loX, hiY - loY}
}
