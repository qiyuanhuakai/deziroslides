package main

import (
	"errors"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type brushSession struct {
	sample     *rt.Attributes
	rangeDraft *inlineEdit
	sticky     bool
	kind       string
	effects    []O
	source     string
	scene      string
	x, y       float64
}

// Only copy presentation properties. In particular, local crop coordinates,
// style sources, box sizing rules, data keys and animation IDs never travel.
const strokeKeys = "color stroke strokeWidth dash startArrow endArrow"
const paintKeys = "bg fill border borderWidth shadow radius gradient borderDash"
const chartKeys = "chartTheme palette plotBg markerSize lineWidth seriesColors"

func collectFormat(o O) O {
	style := store.Obj(o["style"])
	var keys string
	switch contextKind(o) {
	case "edge":
		keys = strokeKeys
	case "image", "svg", "figure":
		keys = paintKeys
	case "chart":
		keys = boxKeys + " " + chartKeys
	default:
		keys = boxKeys + " borderDash"
	}
	return O{"kind": contextKind(o), "style": store.Copy(styleOnly(style, keys))}
}
func paintStyle(format, target O) O {
	val := store.Obj(format["style"])
	kind := contextKind(target)
	source := store.Str(format["kind"])
	if kind == "group" {
		return nil
	}
	keys := boxKeys + " borderDash"
	if source == "edge" || kind == "edge" {
		keys = "color"
		if source == kind {
			keys = strokeKeys
		}
	}
	if kind == "image" || kind == "svg" || kind == "figure" {
		keys = paintKeys
	}
	if kind == "chart" && source == kind {
		keys += " " + chartKeys
	}
	return store.Copy(styleOnly(val, keys))
}
func (e *nativeEditor) endBrush() {
	if e.brush == nil {
		return
	}
	e.brush = nil
	e.repaint()
	e.cursor.Set(s.CursorDefault)
	e.hint.Set("")
	e.toolsChanged()
}
func (e *nativeEditor) startBrush(kind string, sticky bool) error {
	t := e.h.prefs.T
	if e.brush != nil && e.brush.kind == kind && e.brush.sticky == sticky {
		e.endBrush()
		return nil
	}
	var sample *rt.Attributes
	if x := e.text; kind == "styleBrush" && x != nil {
		if x.pending != nil && strings.TrimSpace(x.doc.Text().PlainText()) == "" {
			return errors.New(t("nothingToBrush"))
		}
		sample = x.brushSample()
	}
	if err := e.commitText(); err != nil {
		return err
	}
	if len(e.selection) != 1 || e.cv.ReadOnly {
		return errors.New(t("copyOne"))
	}
	id := e.selection[0]
	obj := e.stateAt().Elements[id]
	b := &brushSession{kind: kind, sticky: sticky, source: id, scene: e.h.sceneID, x: store.Num(obj["x"], 0), y: store.Num(obj["y"], 0)}
	if kind == "motionBrush" {
		sc := store.Find(e.h.doc.Read().Doc, "scenes", e.h.sceneID)
		for _, row := range store.List(sc["steps"]) {
			for _, raw := range store.List(store.Obj(row)["motion"]) {
				a := store.Obj(raw)
				if !slices.Contains(vals(store.List(a["targets"])), id) || a["locked"] == true || a["to"] != nil || a["followId"] != nil || strings.HasPrefix(store.Str(a["kind"]), "camera.") {
					continue
				}
				b.effects = append(b.effects, store.Copy(a))
			}
		}
		if len(b.effects) == 0 {
			return errors.New(t("nothingToBrush"))
		}
	} else if sample != nil {
		b.sample = sample
	} else {
		if err := e.h.act("copyStyle", ""); err != nil {
			return err
		}
		if len(store.Obj(e.h.format["style"])) == 0 {
			return errors.New(t("nothingToBrush"))
		}
	}
	e.placing = ""
	e.brush = b
	e.plane.Focus()
	e.cursor.Set(s.CursorCopy)
	hint := t("brushOnceHint")
	if sticky {
		hint = t("brushManyHint")
	}
	if sample != nil {
		hint = t("textBrushOnce")
		if sticky {
			hint = t("textBrushMany")
		}
	}
	e.hint.Set(t(kind) + " · " + hint)
	e.toolsChanged()
	return nil
}
func (b *brushSession) pasteMotion(e *nativeEditor, id string) error {
	r := e.h.doc.Read()
	sc := store.Find(r.Doc, "scenes", e.h.sceneID)
	obj := e.stateAt().Elements[id]
	definition := store.Definition(sc, id)
	if obj == nil || definition == nil {
		return errors.New(e.h.prefs.T("fx.unavailable"))
	}
	allowed, err := stage.AuthorMotion("suitable", O{"objects": []any{definition}})
	if err != nil {
		return err
	}
	list, err := stage.AuthorMotion("read", O{"doc": O{"scene": sc, "meta": r.Doc["meta"], "datasets": r.Doc["datasets"]}})
	if err != nil {
		return err
	}
	rows := store.List(list["rows"])
	before := len(rows)
	for _, original := range b.effects {
		k := store.Str(original["kind"])
		if !slices.Contains(vals(store.List(allowed["ids"])), k) {
			continue
		}
		a := store.Copy(original)
		a["id"] = store.Unique("fx")
		a["targets"] = []any{id}
		delete(a, "locked")
		if len(rows) == before && a["trigger"] != "enter" {
			a["trigger"] = "click"
			delete(a, "at")
		}
		if k == "path" && a["relativePath"] != true {
			for _, pt := range store.List(a["path"]) {
				p := store.Obj(pt)
				for _, axis := range []string{"x", "y"} {
					origin := b.x
					if axis == "y" {
						origin = b.y
					}
					if p[axis] != nil {
						p[axis] = store.Num(p[axis], 0) + store.Num(obj[axis], 0) - origin
					}
				}
			}
		}
		rows = append(rows, O{"name": e.h.prefs.T("motionBrush"), "action": a})
	}
	if len(rows) == before {
		return errors.New(e.h.prefs.T("fx.unavailable"))
	}
	cmd, err := stage.AuthorMotion("write", O{"scene": e.h.sceneID, "list": rows})
	if err != nil {
		return err
	}
	return e.h.act("page.commands", jsonText(O{"scene": e.h.sceneID, "revision": r.Revision, "commands": []O{cmd}}))
}
func (e *nativeEditor) paintOnto(id string) error {
	b := e.brush
	if b == nil {
		return nil
	}
	if id == "" {
		e.endBrush()
		return nil
	}
	if b.source == id && b.scene == e.h.sceneID {
		return nil
	}
	obj := e.stateAt().Elements[id]
	if e.cv.ReadOnly || obj["x-locked"] == true {
		return errors.New(e.h.prefs.T("unlockFirst"))
	}
	var err error
	if b.kind == "motionBrush" {
		err = b.pasteMotion(e, id)
	} else {
		if len(paintStyle(e.h.format, obj)) == 0 {
			return errors.New(e.h.prefs.T("fx.unavailable"))
		}
		e.choose([]string{id})
		err = e.h.act("pasteStyle", "")
	}
	if err != nil {
		return err
	}
	e.choose([]string{id})
	if !b.sticky {
		e.endBrush()
	}
	return nil
}
