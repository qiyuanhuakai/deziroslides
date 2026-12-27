package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func panelAt(n *stage.Node, key string) (stage.PicturePanel, bool) {
	if n == nil {
		return stage.PicturePanel{}, false
	}
	for _, p := range stage.PicturePanels(n) {
		if p.Key == key {
			return p, true
		}
	}
	return stage.PicturePanel{}, false
}
func panelPatch(n *stage.Node, key string, patch O, all bool) (O, error) {
	panel, ok := panelAt(n, key)
	if !ok {
		return nil, errors.New("CONFLICT")
	}
	data := store.Copy(n.Data)
	for i, v := range store.List(data["items"]) {
		if all || i == panel.Index {
			store.Apply(store.Obj(v), patch)
		}
	}
	return O{"data": data}, nil
}
func captionStyle(keys O) O {
	out := O{}
	for key, v := range keys {
		dest := map[string]string{"fontSize": "captionSize", "textAlign": "captionAlign", "fontWeight": "captionWeight"}[key]
		if dest == "" && key != "" {
			dest = "caption" + strings.ToUpper(key[:1]) + key[1:]
		}
		if dest != "" {
			out[dest] = v
		}
	}
	return out
}
func (e *nativeEditor) selectCaption(n *stage.Node, panel string) {
	t := e.h.prefs.T
	child := &canvasPart{owner: n.ID, kind: "caption", key: panel, label: t("caption")}
	child.input = func(n *stage.Node) stage.LabelPart {
		if panel != "" {
			p, ok := panelAt(n, panel)
			if !ok {
				return stage.LabelPart{}
			}
			return p.Label()
		}
		_, box := stage.ImageBounds(n)
		return stage.CaptionPart("caption", box, n.Caption, n.Style, false)
	}
	child.bounds = func(n *stage.Node) ui.Rect { return child.input(n).Box }
	child.context = func(t *contextTarget) { t.useTextStyle(child.input(t.frame.ByID(t.id)).Style) }
	patch := func(val O) error {
		if panel != "" {
			ch, err := panelPatch(e.frame.ByID(child.owner), panel, val, false)
			if err != nil {
				return err
			}
			val = ch
		}
		return e.localData(child.owner, val)
	}
	child.save = func(x *inlineEdit) error {
		plain := x.doc.Text().PlainText()
		draft := x.patch()
		st := captionStyle(store.Obj(draft["style"]))
		if x.doc.Version() != x.initial {
			st["captionRich"] = draft["content"]
			st["captionText"] = plain
		}
		if err := patch(O{"caption": plain, "style": st}); err != nil {
			return err
		}
		if plain == "" {
			e.clearPart()
		}
		return nil
	}
	child.command = func(t *contextTarget, k, v string) bool {
		if k == "editContent" {
			e.showPartText(nil, false)
			return true
		}
		if k == "captionPosition" {
			t.fail(patch(O{"style": O{"captionPosition": v}}))
			if v == "hidden" {
				e.clearPart()
			}
			return true
		}
		if st := t.partStyle(k, v); len(st) != 0 {
			t.fail(patch(O{"style": captionStyle(st)}))
			return true
		}
		return false
	}
	e.selectPart(child)
}
func (e *nativeEditor) clickPanel(n *stage.Node, at ui.Point, ev ui.PointerEvent) bool {
	for _, p := range stage.PicturePanels(n) {
		if !insideRect(p.Cell, at.X, at.Y) {
			continue
		}
		if p.Caption.H > 0 && insideRect(p.Caption, at.X, at.Y) {
			e.selectCaption(n, p.Key)
			if ev.Clicks >= 2 {
				e.showPartText(&ui.Point{X: ev.X, Y: ev.Y}, false)
			}
			return true
		}
		e.selectPanel(n.ID, p.Key)
		if ev.Clicks >= 2 {
			e.fail(e.beginPanelCrop(n, p))
			return true
		}
		t := e.targetTools()
		last := p.Index
		dragging := false
		e.newPartDrag(func(v ui.PointerEvent) error {
			if !dragging && math.Hypot(float64(ev.X-v.X), float64(ev.Y-v.Y)) < 4 {
				return nil
			}
			dragging = true
			b := partPoint(n, e.tr(), v.X, v.Y)
			for _, dst := range stage.PicturePanels(n) {
				if insideRect(dst.Cell, b.X, b.Y) && last != dst.Index {
					last = dst.Index
					t.previewNodes(func(n *stage.Node) { n.Data = panelReorder(n.Data, p.Index, last) })
					break
				}
			}
			if v.Kind == ui.PointerRelease {
				t.endPreview()
				if last != p.Index {
					return e.localData(n.ID, O{"data": panelReorder(n.Data, p.Index, last)})
				}
			}
			return nil
		}, t.endPreview, s.CursorGrab)
		return true
	}
	return false
}
func panelReorder(data O, i, j int) O {
	next := store.Copy(data)
	items := store.List(next["items"])
	if i >= 0 && j >= 0 && i < len(items) && j < len(items) {
		item := items[i]
		items = slices.Delete(items, i, i+1)
		next["items"] = slices.Insert(items, j, item)
	}
	return next
}
func (e *nativeEditor) selectPanel(id, key string) {
	ch := &canvasPart{owner: id, kind: "figurePanel", key: key, label: e.h.prefs.T("figurePanel")}
	ch.bounds = func(n *stage.Node) ui.Rect { p, _ := panelAt(n, key); return p.Cell }
	ch.context = func(t *contextTarget) {
		if p, ok := panelAt(e.frame.ByID(id), key); ok {
			t.style = p.Style
			t.label = fmt.Sprintf("%s › %s %d", t.T("figure"), ch.label, p.Index+1)
		}
	}
	ch.keyEvent = func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyEnter || ev.Key == ui.KeyF2 {
			e.targetTools().runTool("crop")
			return true
		}
		if ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace {
			e.targetTools().runTool("panelRemove")
			return true
		}
		return false
	}
	ch.command = func(t *contextTarget, k, v string) bool {
		n := e.frame.ByID(id)
		p, ok := panelAt(n, key)
		if !ok {
			return true
		}
		data := store.Copy(n.Data)
		items := store.List(data["items"])
		change := O{}
		switch k {
		case "crop":
			t.fail(e.beginPanelCrop(n, p))
			return true
		case "relink", "panelAdd":
			t.addPicture(k == "relink", key)
			return true
		case "panelPrevious", "panelNext":
			delta := 1
			if k == "panelPrevious" {
				delta = -1
			}
			next := p.Index + delta
			if next >= 0 && next < len(items) {
				t.fail(e.localData(id, O{"data": panelReorder(data, p.Index, next)}))
			}
			return true
		case "panelRemove", "panelSeparate":
			if len(items) < 2 {
				t.notify(t.T("lastPanel"))
				return true
			}
			data["items"] = slices.Delete(items, p.Index, p.Index+1)
			cmds := []any{patchObject(t.h.sceneID, id, O{"data": data})}
			sel := []string{id}
			if k == "panelSeparate" {
				if t.item["parentId"] != nil || store.Num(t.item["rotateX"], 0) != 0 || store.Num(t.item["rotateY"], 0) != 0 {
					t.notify(t.T("fx.unavailable"))
					return true
				}
				image := store.Copy(p.Item)
				store.Apply(image, e.localRectPatch(n, p.Cell))
				image["id"] = store.Unique("image")
				image["type"] = "image"
				for _, k := range []string{"rotateZ", "scale", "z", "opacity"} {
					if t.item[k] != nil {
						image[k] = t.item[k]
					}
				}
				image["style"] = store.Copy(p.Style)
				image["lockAspect"] = true
				sel = []string{recID(image)}
				cmds = append(cmds, O{"type": "create_base_element", "scene_id": t.h.sceneID, "element": image})
			}
			if t.cv.Index > 0 && t.cv.Scope != "global" {
				t.notify(t.T("roleGlobal"))
				return true
			}
			if err := e.h.act("page.commands", jsonText(O{"revision": t.revision, "scene": e.h.sceneID, "commands": cmds, "select": sel})); err == nil {
				e.clearPart()
			} else {
				e.fail(err)
			}
			return true
		case "photoFill":
			change["fit"] = "cover"
		case "photoFit":
			change["fit"] = "contain"
		case "photoReset":
			change["crop"] = O{}
			change["fit"] = "contain"
			change["mask"] = "none"
		case "mask":
			change["mask"] = v
		case "panelSync":
			for _, key := range []string{"crop", "fit", "style", "mask"} {
				if p.Item[key] != nil {
					change[key] = p.Item[key]
				}
			}
		case "captionOptions":
			t.panelCaption(p)
			return true
		default:
			return false
		}
		update, err := panelPatch(n, key, change, k == "panelSync")
		if err != nil {
			e.fail(err)
		} else {
			e.fail(e.localData(id, update))
		}
		return true
	}
	e.selectPart(ch)
}

func (t *contextTarget) panelCaption(p stage.PicturePanel) {
	d := t.newDialog("captionOptions", 412)
	d.build = func() {
		label := d.field("caption", store.Str(p.Item["caption"]))
		alt := d.field("altText", store.Str(p.Item["alt"]))
		position := d.selectEnum("captionPosition", cmp.Or(store.Str(p.Style["captionPosition"]), "bottom"), "top=alignTop bottom=alignBottom hidden=hide")
		size := d.num("captionSize", store.Num(p.Style["captionSize"], store.Num(p.Style["fontSize"], 26)*.90))
		d.apply = func() error {
			sz, err := numberField(size, 1, 2048)
			if err != nil {
				return err
			}
			patch, err := panelPatch(t.frame.ByID(t.id), p.Key, O{"caption": label.Peek(), "alt": alt.Peek(), "style": O{"captionPosition": position.Peek(), "captionSize": sz}}, false)
			if err != nil {
				return err
			}
			return t.patchAll(map[string]O{t.id: patch})
		}
	}
	d.show()
}

func (t *contextTarget) figureCommand(k, v string) error {
	if k == "panelAdd" {
		t.addPicture(false, "")
		return nil
	}
	n := t.frame.ByID(t.id)
	if n == nil {
		return errors.New("CONFLICT")
	}
	data := store.Copy(n.Data)
	switch k {
	case "imageColumns":
		i, _ := strconv.Atoi(v)
		data["columns"] = i
	case "imageSpace":
		gap, _ := strconv.ParseFloat(v, 64)
		data["gap"] = gap
	case "panelNumbering":
		data["numbering"] = v
	case "captionPosition":
		return t.editBox(O{"captionPosition": v})
	}
	return t.patchAll(map[string]O{t.id: {"data": data}})
}
func (t *contextTarget) addPicture(replace bool, key string) {
	d := t.newDialog("panelAdd", 433)
	if replace {
		d.title = t.T("relink")
	}
	files, err := d.openFile("imageFiles", !replace, "png", "jpeg", "jpg", "gif", "webp", "svg")
	if err != nil || len(files) == 0 {
		t.fail(err)
		return
	}
	var imports []O
	d.build = func() { d.hint(d.T("imageFiles") + " · " + strconv.Itoa(len(files))) }
	d.apply = func() error {
		d.async(func() error {
			imports = nil
			for _, path := range files {
				asset, err := store.ResourceFile(path, imageType(path))
				if err != nil {
					return err
				}
				imports = append(imports, asset)
			}
			return nil
		}, func() {
			if !t.valid() {
				d.report(errors.New("CONFLICT"))
				return
			}
			var cmds []any
			data := store.Copy(t.frame.ByID(t.id).Data)
			items := store.List(data["items"])
			for _, asset := range imports {
				if store.Find(d.deck(), "assets", recID(asset)) == nil {
					cmds = append(cmds, upsert("assets", asset))
				}
				if replace {
					p, ok := panelAt(t.frame.ByID(t.id), key)
					if !ok {
						d.report(errors.New("CONFLICT"))
						return
					}
					store.Obj(items[p.Index])["assetId"] = recID(asset)
				} else {
					items = append(items, O{"assetId": recID(asset), "id": store.Unique("panel"), "fit": "contain"})
				}
			}
			data["items"] = items
			cmd, err := d.editElement(O{"id": t.id, "data": data}, true)
			if err != nil {
				d.report(err)
				return
			}
			if err = d.commands(append(cmds, cmd), O{"select": []string{t.id}}); err != nil {
				d.report(err)
				return
			}
			d.dismiss()
		})
		return nil
	}
	d.show()
}
