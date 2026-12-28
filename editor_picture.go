package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (t *contextTarget) pictureCommand(k, v string) error {
	e := t.nativeEditor
	n := e.frame.ByID(t.id)
	if n == nil || t.blocked {
		return errors.New(t.T("fx.unavailable"))
	}
	if c := e.crop; c != nil {
		defer e.repaint()
		switch k {
		case "cropApply":
			return e.finishCrop(true)
		case "cropCancel":
			return e.finishCrop(false)
		case "cropOriginal":
			c.original = !c.original
		case "cropReset":
			c.reset()
		case "cropRatio":
			c.changeRatio(v)
		case "photoFit":
			c.fit("contain")
		case "photoFill":
			c.fit("cover")
		case "zoomIn", "zoomOut":
			f := float32(1.15)
			if k == "zoomOut" {
				f = 1 / f
			}
			c.zoom(c.full, ui.Point{X: c.window.X + c.window.W/2, Y: c.window.Y + c.window.H/2}, f)
		case "cropNumbers":
			t.cropValues(c)
		case "cropDiscard":
			t.derive(c, false)
		}
		e.toolsChanged()
		return nil
	}
	patch := O{}
	switch k {
	case "crop":
		return e.beginCrop(t.id)
	case "photoFit":
		patch["fit"] = "contain"
	case "photoFill":
		patch["fit"] = "cover"
	case "photoStretch":
		patch["fit"] = "stretch"
	case "mask":
		patch["mask"] = v
		if v == "rounded" && store.Num(t.style["radius"], 0) == 0 {
			patch["style"] = O{"radius": 18}
		}
	case "photoReset":
		patch = O{"mask": "none", "fit": "contain", "crop": O{"space": "source", "x": 0, "y": 0, "width": 1, "height": 1}, "style": O{"brightness": 1, "contrast": 1, "saturation": 1, "grayscale": false, "flipX": false, "flipY": false}, "opacity": 1}
	case "photoFrame", "photoAspect":
		w, h := e.renderer.PictureSize(n.Asset)
		if w <= 0 || h <= 0 {
			return errors.New(t.T("noPictures"))
		}
		box, _ := stage.ImageBounds(n)
		if k == "photoFrame" {
			w *= float32(store.Num(n.CropRect["width"], 1))
			h *= float32(store.Num(n.CropRect["height"], 1))
		}
		scale := min(box.W/w, box.H/h)
		nw, nh := max(1, w*scale+n.Width-box.W), max(1, h*scale+n.Height-box.H)
		patch = e.localRectPatch(n, ui.Rect{X: (n.Width - nw) * .5, Y: (n.Height - nh) * .5, W: nw, H: nh})
		patch["fit"] = "contain"
		if k == "photoAspect" {
			patch["crop"] = O{"space": "source", "width": 1, "height": 1, "x": 0, "y": 0}
		}
	case "correction", "captionOptions":
		t.pictureOptions(k)
		return nil
	case "trimTransparent":
		full, visible, _ := e.renderer.PictureRects(n)
		if full.W <= 0 || visible.H <= 0 {
			return errors.New(t.T("noPictures"))
		}
		t.derive(&cropSession{node: n, full: full, window: visible, rev: e.cv.Revision}, true)
		return nil
	case "relink":
		return e.h.author("editContent", nil)
	default:
		return errors.New(t.T("fx.unavailable"))
	}
	return t.patchAll(map[string]O{t.id: patch})
}
func (t *contextTarget) cropValues(c *cropSession) {
	d := t.newDialog("cropNumbers", 408)
	d.build = func() {
		w, h := d.renderer.PictureSize(c.node.Asset)
		d.hint(fmt.Sprintf(d.T("cropDimensions"), int(w), int(h), c.window.W, c.window.H))
		origin := c.source()
		val := func(name, key string) *optionNumber {
			return &optionNumber{name, math.Round(store.Num(origin[key], 0)*1e5) / 1e3, 0, 100, nil}
		}
		specs := []*optionNumber{val("cropLeft", "x"), val("cropTop", "y"), val("cropWidth", "width"), val("cropHeight", "height")}
		apply := d.numberOptions(specs...)
		d.apply = func() error {
			delta, err := apply()
			if err != nil {
				return err
			}
			if len(delta) == 0 {
				return nil
			}
			if d.crop != c || !t.valid() {
				return errors.New("CONFLICT")
			}
			next := func(i int) float32 { f := specs[i]; return float32(store.Num(delta[f.key], f.initial) / 100) }
			x, y, cw, ch := next(0), next(1), next(2), next(3)
			if cw <= 0 || ch <= 0 || cw+x > 1.00001 || ch+y > 1.00001 {
				return errors.New(t.T("cropInvalid"))
			}
			f := c.full
			c.window = ui.Rect{X: f.X + f.W*x, Y: f.Y + f.H*y, W: f.W * min(cw, 1-x), H: f.H * min(ch, 1-y)}
			c.window = stage.MirrorRect(c.window, f, c.node.Style)
			c.ratio = 0
			c.info()
			t.repaint()
			t.plane.Focus()
			return nil
		}
	}
	d.show()
}

func (t *contextTarget) pictureOptions(kind string) {
	d := t.newDialog(kind, 444)
	d.build = func() {
		st := t.style
		if kind == "captionOptions" {
			label := d.field("caption", store.Str(t.item["x-caption"]))
			alt := d.area("altText", store.Str(t.item["x-alt"]), 72, false)
			var position, align *inputValue
			d.pair(func() {
				position = d.selectEnum("captionPosition", cmp.Or(store.Str(st["captionPosition"]), "bottom"), "top=alignTop bottom=alignBottom hidden=hide")
			}, func() {
				align = d.selectEnum("paragraphAlign", cmp.Or(store.Str(st["captionAlign"]), "center"), "left=alignLeft center=alignCenter right=alignRight")
			})
			options := d.numberOptions(&optionNumber{"captionSize", store.Num(st["captionSize"], store.Num(st["fontSize"], 26)*.89), 1, 4096, nil}, &optionNumber{"captionGap", store.Num(st["captionGap"], 0), 0, 1000, nil})
			color := d.field("captionColor", cmp.Or(store.Str(st["captionColor"]), store.Str(st["color"]), "#17223b"))
			d.apply = func() error {
				look, err := options()
				if err != nil {
					return err
				}
				look["captionPosition"], look["captionAlign"], look["captionColor"] = position.Peek(), align.Peek(), color.Peek()
				return t.patchAll(map[string]O{t.id: {"caption": label.Peek(), "alt": alt.Peek(), "style": look}})
			}
			return
		}
		d.hint(d.T("correctionHint"))
		field := func(k string, def, limit float64) *optionNumber {
			return &optionNumber{k, store.Num(st[k], def), 0, limit, nil}
		}
		opts := d.numberOptions(field("brightness", 1, 4), field("contrast", 1, 4), field("saturation", 1, 4), &optionNumber{"opacity", store.Num(t.item["opacity"], 1), 0, 1, nil}, field("radius", 0, 2048), field("borderWidth", 2, 1024))
		var gray, shadow *ui.Signal[bool]
		d.pair(func() { gray = d.flag("grayscale", st["grayscale"] == true) }, func() {
			shadow = d.flag("fx.shadow", st["shadow"] != nil && st["shadow"] != false && st["shadow"] != "")
		})
		d.apply = func() error {
			look, err := opts()
			if err != nil {
				return err
			}
			patch := O{"style": look}
			if v, ok := look["opacity"]; ok {
				patch["opacity"] = v
				delete(look, "opacity")
			}
			if gray.Peek() != (st["grayscale"] == true) {
				look["grayscale"] = gray.Peek()
			}
			if shadow.Peek() != (st["shadow"] != nil && st["shadow"] != false && st["shadow"] != "") {
				look["shadow"] = shadow.Peek()
			}
			if look["radius"] != nil {
				patch["mask"] = "rounded"
			}
			return t.patchAll(map[string]O{t.id: patch})
		}
	}
	d.show()
}
func (t *contextTarget) derive(c *cropSession, trim bool) {
	old := c.node.Asset
	d := t.newDialog("cropDiscard", 478)
	src := store.Find(d.deck(), "assets", old)
	if src == nil || src["mediaType"] == "image/svg+xml" {
		t.notify(t.T("cropRasterOnly"))
		return
	}
	if trim {
		d.title = d.T("trimTransparent")
	}
	rect := c.source()
	rect["trimAlpha"] = trim
	uses := store.AssetUses(d.deck())[old]
	d.confirmation(fmt.Sprintf(t.T("cropWarning"), len(uses)), func() error {
		if !t.valid() {
			return errors.New("CONFLICT")
		}
		var asset O
		d.async(func() error {
			data, err := stage.VisiblePNG(src, rect)
			if err != nil {
				return err
			}
			asset, err = store.Resource("visible.png", "image/png", store.Str(src["alt"]), data)
			return err
		}, func() {
			if !t.valid() {
				d.report(errors.New("CONFLICT"))
				return
			}
			next := recID(asset)
			cmds := []any{}
			if store.Find(d.deck(), "assets", next) == nil {
				cmds = append(cmds, upsert("assets", asset))
			}
			el := O{"id": t.id, "assetId": next, "crop": O{"space": "source", "x": 0., "y": 0., "width": 1., "height": 1.}, "fit": "contain"}
			b, _ := stage.ImageBounds(c.node)
			w := c.window
			if trim {
				iw, ih := float32(store.Num(asset["width"], 0)), float32(store.Num(asset["height"], 0))
				k := min(w.W/iw, w.H/ih)
				w.X += (w.W - iw*k) * .5
				w.Y += (w.H - ih*k) * .5
				w.W, w.H = iw*k, ih*k
			}
			store.Apply(el, t.localRectPatch(c.node, ui.Rect{X: w.X - b.X, Y: w.Y - b.Y, W: w.W + c.node.Width - b.W, H: w.H + c.node.Height - b.H}))
			cmd, err := d.editElement(el, true)
			if err != nil {
				d.report(err)
				return
			}
			cmds = append(cmds, cmd)
			if old != next && len(uses) == 1 && cmd["type"] == "update_content" && !store.Has(cmd, "at_ms") && !sceneHasAssetOverrides(d.local(), old) {
				cmds = append(cmds, O{"type": "delete_record", "collection": "assets", "id": old})
			}
			saved := t.crop
			t.crop = nil
			if err := d.commands(cmds, O{"select": []string{t.id}}); err != nil {
				t.crop = saved
				d.report(err)
				return
			}
			d.dismiss()
			t.plane.Focus()
			t.toolsChanged()
		})
		return nil
	})
	d.show()
}
func sceneHasAssetOverrides(sc O, id string) bool {
	for _, v := range store.List(sc["steps"]) {
		for _, op := range store.List(store.Obj(v)["ops"]) {
			if store.Obj(store.Obj(op)["set"])["assetId"] == id {
				return true
			}
		}
	}
	return false
}
