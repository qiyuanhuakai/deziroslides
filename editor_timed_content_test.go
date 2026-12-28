package main

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func formulaTimes(created bool) O {
	el := O{"type": "equation", "id": "eq", "source": "x^2", "data": O{"syntax": "typst", "display": true}, "style": O{"fontSize": 31.}, "x": 80., "y": 100., "w": 440., "h": 190.}
	doc := shapeDoc(el)
	sc := store.Find(doc, "scenes", "s1")
	op := func(name string, at float64, text string) O {
		return O{"action": "update", "op_id": name, "targetId": "eq", "at": at, "set": O{"source": text}, "anim": O{"type": "morph", "duration": 0.}}
	}
	var ops []any
	if created {
		sc["base"] = O{"elements": []any{}}
		ops = append(ops, O{"action": "create", "op_id": "make", "element": el, "at": 300., "anim": O{"type": "fade", "duration": 200.}})
	}
	ops = append(ops, op("reason", 900, "x^3"), op("result", 2600, "x^4"))
	if created {
		ops = append(ops, O{"action": "delete", "op_id": "remove", "targetId": "eq", "at": 3400., "anim": O{"type": "fade", "duration": 150.}})
	}
	sc["steps"] = []any{O{"id": "proof", "ops": ops, "minDurationMs": 4000.}}
	return doc
}
func TestTimedEquationSource(t *testing.T) {
	for _, tc := range []struct {
		mode            string
		created, insert bool
	}{
		{"base", false, false}, {"transient", true, false}, {"insert", true, true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			e, w := nativeEditorTest(t, formulaTimes(tc.created), "zh", 1440, 920)
			if !e.seekMoment(1500) {
				t.Fatal("seek")
			}
			e.choose([]string{"eq"})
			if tc.insert {
				e.setWriteMode("timeFrom")
			}
			w.Frame()
			hash := store.Digest(e.h.doc.Read().Doc)
			if tc.insert {
				e.openTimeField("eq", "source")
			} else if err := e.h.author("editContent", nil); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			d := e.editingSource()
			if d == nil || d.input.Peek() != "x^3" || d.language.Peek() != "typst" {
				t.Fatal("did not open current formula", e.hint.Peek())
			}
			if tc.created && tc.insert {
				w.Frame()
				saveNativeUI(t, w, "source-active")
			}
			d.input.Set("a / b")
			w.Frame()
			waitSource(t, w, d)
			if err := d.confirm(true); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if e.clock.ms != 1500 {
				t.Fatal("position changed")
			}
			for _, at := range []int{1500, 2800, 600, 1499} {
				expected := "a / b"
				if at == 2800 {
					expected = "x^4"
				}
				if at == 600 {
					expected = "x^2"
				}
				if at == 1499 && tc.insert {
					expected = "x^3"
				}
				if !e.seekMoment(at) {
					t.Fatal(at)
				}
				n := e.frame.ByID("eq")
				if n == nil {
					t.Fatal("missing equation", at)
				}
				if n.SourceText != expected || n.Data["syntax"] != "typst" {
					t.Fatalf("at %d got %q want %q", at, n.SourceText, expected)
				}
			}
			e.do("undo", "")
			if store.Digest(e.h.doc.Read().Doc) != hash {
				t.Fatal("expected one undo")
			}
		})
	}
}

func TestTimedCropActiveAction(t *testing.T) {
	for _, mode := range []string{"timeSource", "timeFrom"} {
		t.Run(mode, func(t *testing.T) {
			doc := photoFixture(t)
			sc := store.Find(doc, "scenes", "s1")
			el := store.Definition(sc, "img")
			el["fit"] = "stretch"
			box := func(left, width float64) O {
				return O{"space": "source", "x": left, "y": 0., "width": width, "height": 1.}
			}
			op := func(id string, at float64, box O) O {
				return O{"action": "update", "op_id": id, "targetId": "img", "at": at, "set": O{"crop": box}, "anim": O{"type": "morph", "duration": 0.}}
			}
			sc["steps"] = []any{O{"id": "focus", "minDurationMs": 2200., "ops": []any{
				op("wide", 250, box(.1, .8)), op("detail", 1600, box(.2, .6)),
			}}}
			e, w := nativeEditorTest(t, doc, "en", 1480, 915)
			e.seekMoment(800)
			e.choose([]string{"img"})
			e.setWriteMode(mode)
			w.Frame()
			stamp := store.Digest(e.h.doc.Read().Doc)
			if err := e.beginCrop("img"); err != nil {
				t.Fatal(err)
			}
			c := e.crop
			c.zoom(c.full, ui.Point{X: 198, Y: 179}, 1.25)
			width := store.Num(c.source()["width"], 0)
			if math.Abs(width-.8) < .03 {
				t.Fatal("expected crop preview")
			}
			if err := e.finishCrop(true); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if e.clock.ms != 800 || e.frame.ByID("copy").CropRect != nil {
				t.Fatal("state drift")
			}
			for _, ms := range []int{800, 799, 1600, 100} {
				e.seekMoment(ms)
				got := store.Num(e.frame.ByID("img").CropRect["width"], 0)
				want := width
				if ms == 799 && mode == "timeFrom" {
					want = .8
				}
				if ms == 1600 {
					want = .6
				}
				if ms == 100 {
					want = 0
				}
				if math.Abs(got-want) > 1e-5 {
					t.Fatalf("at %d crop %f want %f", ms, got, want)
				}
			}
			e.do("undo", "")
			if store.Digest(e.h.doc.Read().Doc) != stamp {
				t.Fatal("crop not atomic")
			}
		})
	}
}

func TestTimedContentInlineTypst(t *testing.T) {
	doc := timeDoc()
	steps := store.List(store.Find(doc, "scenes", "s1")["steps"])
	for _, v := range store.List(store.Obj(steps[0])["ops"]) {
		if o := store.Obj(v); o["op_id"] == "complete" {
			store.Obj(o["set"])["content"] = "第一项 a / b，第二项 $x^2$。"
		}
	}
	e, w := nativeEditorTest(t, doc, "zh", 1500, 910)
	if !e.seekMoment(6200) {
		t.Fatal("no seek")
	}
	e.choose([]string{"headline"})
	e.setWriteMode("timeFrom")
	w.Frame()
	stamp := store.Digest(e.h.doc.Read().Doc)
	e.editObject("headline")
	w.Frame()
	if e.text == nil {
		t.Fatal("missing inline editor")
	}
	e.text.doc.SetSelection(4, 9)
	e.targetTools().runTool("inlineEquation=typst")
	w.Frame()
	if err := e.commitText(); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	n := e.frame.ByID("headline")
	plain, m, _ := e.renderer.MeasuredText(n)
	if !m.InlineMath || strings.Contains(plain, "typst:") || !strings.Contains(n.Text, "$typst: a / b$") || !strings.Contains(n.Text, "$x^2$") {
		t.Fatal("mixed text", n.Text)
	}
	if e.clock.ms != 6200 {
		t.Fatal("time changed")
	}
	e.seekMoment(6199)
	if v := e.frame.ByID("headline").Text; strings.Contains(v, "typst:") || !strings.Contains(v, "a / b") {
		t.Fatal("earlier update", v)
	}
	e.seekMoment(8900)
	if e.frame.ByID("headline").Text != "Last" {
		t.Fatal("lost later update")
	}
	e.do("undo", "")
	if store.Digest(e.h.doc.Read().Doc) != stamp {
		t.Fatal("mixed text edit not atomic")
	}
}

func TestTimedContentSourceDraft(t *testing.T) {
	for _, kind := range []string{"code", "markdown", "equation"} {
		t.Run(kind, func(t *testing.T) {
			doc := formulaTimes(true)
			obj := store.Definition(store.Find(doc, "scenes", "s1"), "eq")
			obj["type"] = kind
			if kind != "equation" {
				delete(obj, "data")
			}
			e, w := nativeEditorTest(t, doc, "en", 1380, 856)
			e.seekMoment(1600)
			e.choose([]string{"eq"})
			w.Frame()
			stamp := store.Digest(e.h.doc.Read().Doc)
			e.openTimeField("eq", "source")
			w.Frame()
			bar := e.editingSource()
			if bar == nil || bar.input.Peek() != "x^3" {
				t.Fatal("wrong source")
			}
			if kind == "equation" {
				bar.input.Set("sqrt(")
				if e.seekMoment(2800) || e.clock.ms != 1600 || bar.input.Peek() != "sqrt(" || e.editingSource() != bar || bar.problem == nil {
					t.Fatal("lost invalid draft")
				}
			}
			bar.input.Set("y^2")
			if !e.seekMoment(2800) || e.clock.ms != 2800 || e.frame.ByID("eq").SourceText != "x^4" {
				t.Fatal("failed commit on seek", e.hint.Peek())
			}
			e.seekMoment(1600)
			if e.frame.ByID("eq").SourceText != "y^2" {
				t.Fatal("write went to wrong action")
			}
			sc := store.Find(e.h.doc.Read().Doc, "scenes", "s1")
			step := store.Find(sc, "steps", "proof")
			for _, raw := range store.List(step["ops"]) {
				act := store.Obj(raw)
				if act["op_id"] == "reason" && len(store.Obj(act["set"])) != 1 {
					t.Fatal("unexpected properties", act)
				}
			}
			if kind != "equation" && store.Definition(sc, "eq")["data"] != nil {
				t.Fatal("materialized defaults")
			}
			e.do("undo", "")
			if store.Digest(e.h.doc.Read().Doc) != stamp {
				t.Fatal("invalid draft changed data")
			}
		})
	}
}
