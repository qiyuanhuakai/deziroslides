package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func photoFixture(t *testing.T) O {
	d := store.NewPresentation()
	img := image.NewRGBA(image.Rect(0, 0, 320, 160))
	for y := 10; y < 150; y++ {
		for x := 4; x < 316; x++ {
			col := color.RGBA{15, 99, 175, 255}
			if x > 160 {
				col = color.RGBA{240, 105, 60, 255}
			}
			img.Set(x, y, col)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	asset, err := store.Resource("sample.png", "image/png", "figure", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	d["assets"] = []any{asset}
	sc := store.Find(d, "scenes", "s1")
	base := store.Obj(sc["base"])
	for i, id := range []string{"img", "copy"} {
		el := O{"type": "image", "id": id, "assetId": asset["id"], "fit": "contain", "x": 150. + float64(i)*540, "y": 160., "w": 396., "h": 358., "rotateZ": 17. - float64(i)*17, "alt": "Example", "style": O{"fontSize": 20.}}
		base["elements"] = append(store.List(base["elements"]), el)
	}
	return d
}
func TestCropSessionOnRotatedPhoto(t *testing.T) {
	e, w := nativeEditorTest(t, photoFixture(t), "zh", 1500, 960)
	n := e.frame.ByID("img")
	full, visible, _ := e.renderer.PictureRects(n)
	if full != visible || visible.H != 198 {
		t.Fatal("incorrect fit", full, visible)
	}
	pt := func(x, y float32) ui.Point {
		v := e.tr().point(n.Point(x, y))
		b := e.plane.Bounds()
		return ui.Point{X: b.X + v.X, Y: b.Y + v.Y}
	}
	rev := e.cv.Revision
	w.ClickCount(pt(150, 155), 2)
	w.Frame()
	w.Frame()
	if e.crop == nil {
		t.Fatal("double click", e.hint.Peek(), e.selection)
	}
	w.Drag(pt(0, 179), pt(80, 179))
	w.Frame()
	if math.Abs(float64(e.crop.window.X-80)) > 2 {
		t.Fatal("bad handle", e.crop.window)
	}
	saveNativeUI(t, w, "crop-rotated")
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if e.cv.Revision != rev || e.crop != nil {
		t.Fatal("cancel wrote")
	}
	e.targetTools().runTool("crop")
	w.Frame()
	c := e.crop
	c.changeRatio("square")
	c.zoom(c.full, ui.Point{X: 198, Y: 179}, 1.25)
	src := c.source()
	w.Key(0, ui.KeyEnter)
	w.Frame()
	if e.crop != nil || e.cv.Revision == rev {
		t.Fatal("commit failed", e.hint.Peek())
	}
	result := e.frame.ByID("img")
	if result.CropRect["space"] != "source" || result.Width != 198 || result.Height != 198 || math.Abs(store.Num(result.CropRect["width"], 0)-store.Num(src["width"], 0)) > 1e-5 {
		t.Fatal("incorrect preview", result.CropRect, result.Width, result.Height, src)
	}
	if e.frame.ByID("copy").CropRect != nil || len(store.List(e.h.doc.Read().Doc["assets"])) != 1 {
		t.Fatal("rewrote shared source")
	}
	e.do("undo", "")
	w.Frame()
	if e.frame.ByID("img").CropRect != nil || e.frame.ByID("img").Height != 358 {
		t.Fatal("undo")
	}
}
func TestCropPermanentDerivative(t *testing.T) {
	e, w := nativeEditorTest(t, photoFixture(t), "en", 1430, 942)
	e.choose([]string{"img"})
	w.Frame()
	if err := e.beginCrop("img"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	e.crop.changeRatio("square")
	e.targetTools().runTool("cropDiscard")
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil {
		t.Fatal("no confirmation")
	}
	d.submit()
	waitForm(t, w, d)
	w.Frame()
	if d.err.Peek() != "" {
		t.Fatal(d.err.Peek())
	}
	a, b := e.frame.ByID("img"), e.frame.ByID("copy")
	if a.Asset == b.Asset || len(store.List(e.h.doc.Read().Doc["assets"])) != 2 {
		t.Fatal("source lost", a.Asset, b.Asset)
	}
	res := store.Find(e.h.doc.Read().Doc, "assets", a.Asset)
	if store.Num(res["width"], 0) != 160 || store.Num(res["height"], 0) != 160 {
		t.Fatal("wrong size", res["width"], res["height"])
	}
	e.do("undo", "")
	w.Frame()
	if e.frame.ByID("img").Asset != b.Asset || len(store.List(e.h.doc.Read().Doc["assets"])) != 1 {
		t.Fatal("failed undo")
	}
}

func TestPicturePanelsAndInlineCaption(t *testing.T) {
	d := photoFixture(t)
	base := store.Obj(store.Find(d, "scenes", "s1")["base"])
	key := store.Obj(store.List(d["assets"])[0])["id"]
	base["elements"] = []any{O{"id": "grid", "type": "figure", "x": 176., "y": 140., "w": 830., "h": 365., "data": O{"columns": 2, "gap": 22, "items": []any{O{"id": "one", "assetId": key, "caption": "First panel"}, O{"id": "two", "assetId": key, "caption": "Second panel"}}}}}
	e, w := nativeEditorTest(t, d, "en", 1520, 916)
	e.choose([]string{"grid"})
	w.Frame()
	pt := func(r ui.Rect) ui.Point {
		n := e.frame.ByID("grid")
		v := e.tr().point(n.Point(r.X+r.W/2, r.Y+r.H/2))
		b := e.plane.Bounds()
		return ui.Point{X: b.X + v.X, Y: b.Y + v.Y}
	}
	panels := stage.PicturePanels(e.frame.ByID("grid"))
	w.Drag(pt(panels[0].Photo), pt(panels[1].Photo))
	w.Frame()
	panels = stage.PicturePanels(e.frame.ByID("grid"))
	if panels[0].Key != "two" || e.part == nil || e.part.key != "one" {
		t.Fatal("lost attachment", e.hint.Peek())
	}
	w.ClickCount(pt(panels[1].Caption), 2)
	w.Frame()
	w.Frame()
	if e.text == nil || e.part.kind != "caption" {
		t.Fatal("sub-caption not active", e.part, e.hint.Peek())
	}
	e.text.doc.SetSelection(0, e.text.doc.Text().Len())
	w.Type("Revised caption")
	w.Frame()
	if e.liveFrame().ByID("grid").EditKey != "panel:one" {
		t.Fatal("caption didn't keep figure")
	}
	saveNativeUI(t, w, "figure-edit")
	w.Key(ui.Ctrl, ui.KeyEnter)
	w.Frame()
	w.Frame()
	panels = stage.PicturePanels(e.frame.ByID("grid"))
	if panels[1].Item["caption"] != "Revised caption" || panels[0].Item["caption"] != "Second panel" {
		t.Fatal("wrong caption", panels[1].Item, e.hint.Peek())
	}
	w.ClickCount(pt(panels[1].Photo), 2)
	w.Frame()
	w.Frame()
	if e.crop == nil {
		t.Fatal("panel crop failed", e.hint.Peek())
	}
	e.crop.changeRatio("square")
	if err := e.finishCrop(true); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	panels = stage.PicturePanels(e.frame.ByID("grid"))
	if panels[1].Item["crop"] == nil || panels[0].Item["crop"] != nil {
		t.Fatal("per panel crop lost")
	}
	e.targetTools().runTool("panelSeparate")
	w.Frame()
	if len(e.frame.Nodes) != 2 {
		t.Fatal("detach failed", e.hint.Peek(), len(e.frame.Nodes))
	}
}

func TestCropAfterMirror(t *testing.T) {
	e, w := nativeEditorTest(t, photoFixture(t), "en", 1480, 894)
	e.choose([]string{"copy"})
	w.Frame()
	w.Frame()
	e.targetTools().runTool("mirrorObject=x")
	w.Frame()
	w.Frame()
	n := e.frame.ByID("copy")
	if n.Style["flipX"] != true || n.Style["fontSize"] != 20. {
		t.Fatal(n.Style, e.hint.Peek())
	}
	img := e.renderer.Render(e.frame, 1280, 720)
	if c := img.RGBAAt(750, 336); c.R < 175 || c.B > 110 {
		t.Fatal("reflected image wasn't drawn", c)
	}
	if c := img.RGBAAt(972, 336); c.B < 130 || c.R > 100 {
		t.Fatal("wrong side", c)
	}
	if err := e.beginCrop("copy"); err != nil {
		t.Fatal(err)
	}
	diff := e.crop.full.W / 4
	e.crop.window.X += diff
	e.crop.window.W -= diff
	v := e.crop.source()
	if store.Num(v["x"], -1) != 0 || store.Num(v["width"], -1) != .75 {
		t.Fatal("source crop wrongly mirrored", v)
	}
	if err := e.finishCrop(true); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	n = e.frame.ByID("copy")
	full, visible, _ := e.renderer.PictureRects(n)
	if abs32(visible.X-full.X-diff) > 1 || abs32(visible.W-3*diff) > 1 {
		t.Fatal(full, visible, n.CropRect)
	}
}
