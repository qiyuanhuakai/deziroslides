package main

import (
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const mixedSample = "<p style=\"font-size:18pt;color:#abc\">第 <span style=\"font-size:32px;color:#944;background-color:#ffeeda\"><strong>2</strong></span> 段 <a href=\"https://example.com/\">A &amp; B</a><sup>3</sup></p>"

func mixedDocument() O {
	d := store.Blank()
	store.Obj(d["base"])["elements"] = []any{
		O{"id": "title", "type": "text", "content": mixedSample, "style": O{"fontSize": 30, "color": "#001122"}, "x": 10, "y": 50, "w": 420, "h": 150},
		O{"id": "shape", "type": "shape", "shape": "rect", "text": "<span style=\"color:#d09;font-size:32px\">Shape</span>", "x": 10, "y": 260, "w": 420, "h": 100},
	}
	return d
}

func TestTextPropertyPreservesOtherFormats(t *testing.T) {
	h, _ := testEditor(t, mixedDocument(), 0)
	h.selection = []string{"title", "shape"}
	values := func() store.TextFormat {
		items := h.doc.Read().Base.Elements
		return store.TextFormatting([]O{items["title"], items["shape"]})
	}
	if f := values(); !f.MixedSize || !f.MixedColor {
		t.Fatal("initial mixed selection", f)
	}
	if err := h.act("style.fontSize", "26.5"); err != nil {
		t.Fatal(err)
	}
	if f := values(); f.MixedSize || f.Size != 26.5 || !f.MixedColor {
		t.Fatal("size alone", f)
	}
	if err := h.act("style.color", "#133557"); err != nil {
		t.Fatal(err)
	}
	if f := values(); f.MixedSize || f.Size != 26.5 || f.MixedColor || f.Color != "#133557" {
		t.Fatal("color", f)
	}
	out := store.Str(h.doc.Read().Base.Elements["title"]["content"])
	for _, s := range []string{"background-color:#ffeeda", "<strong>2</strong>", "第 ", "A &amp; B", "<sup>3</sup>", "https://example.com/"} {
		if !strings.Contains(out, s) {
			t.Fatal("lost", s, out)
		}
	}
	if !h.doc.History(false) || !values().MixedColor || values().MixedSize {
		t.Fatal("undo color")
	}
	if !h.doc.History(false) || h.doc.Read().Base.Elements["title"]["content"] != mixedSample || h.doc.Read().Dirty {
		t.Fatal("undo size")
	}
}

func TestTextPropertyStepScope(t *testing.T) {
	for _, scope := range []string{"from-step", "step-only"} {
		d := mixedDocument()
		d["steps"] = []any{O{"id": "one", "ops": []any{}}, O{"id": "two", "ops": []any{}}}
		h, _ := testEditor(t, d, 1)
		h.selection = []string{"title"}
		h.scope = scope
		if err := h.act("style.color", "#123456"); err != nil {
			t.Fatal(err)
		}
		snap := h.doc.Read()
		form := func(i int) store.TextFormat { return store.TextFormatting([]O{snap.At(i).S.Elements["title"]}) }
		if !form(0).MixedColor || form(1).MixedColor || !form(1).MixedSize || form(1).Color != "#123456" || form(2).MixedColor != (scope == "step-only") {
			t.Fatal("incorrect scope", scope, form(0), form(1), form(2))
		}
	}
}

func TestTextPropertyInheritance(t *testing.T) {
	obj := O{"type": "text", "style": O{"fontSize": 24, "color": "#aabbcc"}, "content": "<p>甲<span style=\"color:rgb(170, 187, 204);font-size:18pt\">1</span><span style=\"font-size:32px\"></span></p>\n<p style=\"color:#AbC;font-size:100%\">乙</p>"}
	if f := store.TextFormatting([]O{obj}); f.MixedColor || f.MixedSize || f.Color != "#aabbcc" || f.Size != 24 {
		t.Fatal(f)
	}
	obj["content"] = "<p style=\"font-size:50%; color:rgba(1, 2, 3, 0.5)\">X<span style=\"font-size:1em;color:#01020380\">Y</span></p>"
	if f := store.TextFormatting([]O{obj}); f.MixedColor || f.MixedSize || f.Color != "#01020380" || f.Size != 12 {
		t.Fatal(f)
	}
}
