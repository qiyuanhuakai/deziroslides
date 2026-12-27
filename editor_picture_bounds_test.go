package main

import (
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestFittedPictureHover(t *testing.T) {
	d := photoFixture(t)
	b := store.Obj(store.Find(d, "scenes", "s1")["base"])
	// Leave a real target underneath the upper margin of the right image.
	b["elements"] = append([]any{O{"id": "under", "type": "shape", "shape": "rect", "x": 690., "y": 160., "w": 396., "h": 65., "style": O{"bg": "#3582dc"}}}, store.List(b["elements"])...)
	e, w := nativeEditorTest(t, d, "en", 1480, 940)
	rev := e.cv.Revision
	tr := e.tr()
	for _, id := range []string{"img", "copy"} {
		n := e.frame.ByID(id)
		raw := n.Box
		_, v, _ := e.renderer.PictureRects(n)
		if v.Y != 80 || v.H != 198 {
			t.Fatal("fixture", v)
		}
		q := e.interactionNode(n)
		expected := partNode(n, v)
		if q.Box != expected.Box || q.Quad != expected.Quad || q == n {
			t.Fatal("outline", id, q.Box, expected.Box)
		}
		box, current := e.selectedBox(tr, []string{id})
		if box != tr.rect(q.Box) || current.Quad != q.Quad {
			t.Fatal("single", id, box)
		}
		point := func(y float32) ui.Point { return tr.point(n.Point(190, y)) }
		move := func(y float32) ui.Point {
			a := point(y)
			r := e.plane.Bounds()
			w.MoveTo(ui.Point{X: a.X + r.X, Y: a.Y + r.Y})
			w.Frame()
			return a
		}
		margin := move(34)
		hit, owner := e.hit(margin.X, margin.Y)
		if hit.ID() == id || e.hover == id || slices.Contains(e.objectsAt(margin.X, margin.Y), id) {
			t.Fatal("margin intercepted pointer", id, hit.ID(), e.hover)
		}
		if id == "copy" && owner != "under" {
			t.Fatal("missed object underneath", owner)
		}
		mid := move(150)
		if _, hit := e.hit(mid.X, mid.Y); hit != id || e.hover != id {
			t.Fatal("image", id, hit, e.hover)
		}
		if n.Box != raw || e.cv.Revision != rev {
			t.Fatal("mutated source geometry")
		}
		saveNativeUI(t, w, "hover-"+id)
	}
	q1, q2 := e.interactionNode(e.frame.ByID("img")), e.interactionNode(e.frame.ByID("copy"))
	if box, _ := e.selectedBox(tr, []string{"img", "copy"}); box != mergeBounds(tr.rect(q1.Box), tr.rect(q2.Box)) {
		t.Fatal("multi", box)
	}
}

func TestPictureOutlineUsesCurrentTransform(t *testing.T) {
	e, _ := nativeEditorTest(t, photoFixture(t), "zh", 1320, 850)
	for _, kind := range []string{"image", "svg"} {
		n := *e.frame.ByID("img")
		n.Kind = kind
		n.Transform[6] = .0003
		n.Transform[7] = -.0001
		n.CropRect = O{"x": .2, "y": .1, "width": .6, "height": .85, "space": "source"}
		n.Style = O{"flipX": true, "flipY": true}
		_, v, _ := e.renderer.PictureRects(&n)
		outline := e.interactionNode(&n)
		for i, c := range [4]ui.Point{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}} {
			x, y := n.Point(v.X+v.W*c.X, v.Y+v.H*c.Y)
			p := nodeCorners(e.tr(), outline)[i]
			target := e.tr().point(x, y)
			if math.Hypot(float64(p.X-target.X), float64(p.Y-target.Y)) > .001 {
				t.Fatal(kind, i, target, p)
			}
		}
		n.Caption = "caption"
		if e.interactionNode(&n) != &n {
			t.Fatal("caption must remain accessible")
		}
		n.Style["captionPosition"] = "hidden"
		if e.interactionNode(&n) == &n {
			t.Fatal("hidden caption should not restore empty margins")
		}
	}
}
