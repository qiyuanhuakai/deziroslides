package store

import (
	"bytes"
	"encoding/json"
	"golang.org/x/image/font/gofont/goregular"
	"strings"
	"testing"
)

func TestEmbeddedFontPolicyAndReport(t *testing.T) {
	if _, err := EmbeddedFont("test.ttf", goregular.TTF, false); err == nil {
		t.Fatal("font consent missing")
	}
	a, e := EmbeddedFont("location/path/test.ttf", goregular.TTF, true)
	if e != nil || a["filename"] != "test.ttf" || a["family"] != "Go" {
		t.Fatal(e)
	}
	d := sampleBook()
	d["assets"] = []any{a}
	e1 := item("text", "line", O{"style": O{"fontFamily": "Go"}, "content": `word 示例 <span style="font-family:ImaginaryMissingFamily">sample</span>`})
	Obj(Find(d, "scenes", "s2")["base"])["elements"] = []any{e1}
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	uses := p.FontReport()
	found, unknown := false, false
	for _, u := range uses {
		if u.ID != "line" {
			continue
		}
		if u.Family == "Go" && u.Code == "GLYPH_MISSING" && u.Glyphs == "示例" && u.Embedded {
			found = true
		}
		if u.Family == "ImaginaryMissingFamily" && u.Code == "FONT_MISSING" {
			unknown = true
		}
	}
	if !found || !unknown {
		t.Fatal(uses)
	}
	Find(d, "slides", "p2")["hidden"] = true
	p, e = Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	q, e := p.Playback(false)
	if e != nil {
		t.Fatal(e)
	}
	encoded, _ := json.Marshal(q)
	if bytes.Contains(encoded, []byte(Str(a["data"])[:96])) {
		t.Fatal("unused private font in public presentation")
	}
	delete(a, "embeddingAllowed")
	if _, e = Compile(d); e == nil || e.(*Problem).Code != "FONT_EMBEDDING" {
		t.Fatal(e)
	}
}
func TestFontReplacementIncludesRunsAndStyles(t *testing.T) {
	d := sampleBook()
	e := item("text", "word", O{"role": "Body", "content": `<span style='font-family:"Original"; font-size:12px'>Original &amp; test</span>`})
	Obj(Find(d, "scenes", "s1")["base"])["elements"] = []any{e}
	Find(d, "slides", "p1")["note"] = "Original"
	Obj(Obj(Find(d, "themes", "academic")["styles"])["*"])["fontFamily"] = "Original"
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Commands(db.Read().Revision, []any{O{"type": "replace_font", "family": "Original", "replacement": "Other Font"}}, true, false); err != nil {
		t.Fatal(err)
	}
	r := db.Read()
	o := r.Book.Scenes["s1"].Base.Elements["word"]
	if Obj(o["style"])["fontFamily"] != "Other Font" || !strings.Contains(Str(o["content"]), "Other Font") || !strings.Contains(Str(o["content"]), "Original &amp; test") || r.Book.Roots["s1"]["note"] != "Original" {
		t.Fatal(o)
	}
}

func TestReplaceImplicitFace(t *testing.T) {
	// A legacy scene with no declared family retains its implicit face
	// after migration. New presentations have an explicit system family.
	d, err := Migrate(Blank())
	if err != nil {
		t.Fatal(err)
	}
	Obj(Find(d, "scenes", "s1")["base"])["elements"] = []any{
		item("text", "unstyled", O{"content": "Hello"}),
		item("text", "slot", O{"content": "Title", "role": "Title"}),
		item("text", "styled", O{"content": "Override", "style": O{"fontFamily": "serif"}}),
	}
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	q, e := PreviewCommands(p, "s1", []any{O{"type": "replace_font", "family": "Segoe UI", "replacement": "monospace"}})
	if e != nil {
		t.Fatal(e)
	}
	for id, expected := range map[string]string{"unstyled": "monospace", "slot": "monospace", "styled": "serif"} {
		if actual := Obj(q.Base.Elements[id]["style"])["fontFamily"]; actual != expected {
			t.Fatalf("%s font %v", id, actual)
		}
	}
	if Has(Obj(d["meta"]), "x-defaultFont") {
		t.Fatal("preview modified the original")
	}
}

func TestNewSlidesUseSystemFamilyWithoutChangingExplicitFonts(t *testing.T) {
	d := NewPresentation()
	if err := ApplyLayout(d, "p1", "cover", "zh"); err != nil {
		t.Fatal(err)
	}
	b := Obj(Find(d, "scenes", "s1")["base"])
	b["elements"] = append(List(b["elements"]), item("text", "implicit", O{"content": "中文示例"}), item("text", "explicit", O{"content": "Test", "style": O{"fontFamily": "serif"}}))
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	uses := p.FontReport()
	if len(uses) < 5 {
		t.Fatal("font report omitted a placeholder", uses)
	}
	for _, use := range uses {
		want := "system-ui"
		if use.ID == "explicit" {
			want = "serif"
		}
		if use.Family != want || use.Code != "" {
			t.Fatal("unexpected font or warning", use)
		}
	}
	q, err := PreviewCommands(p, "s1", []any{O{"type": "replace_font", "family": "system-ui", "replacement": "monospace"}})
	if err != nil {
		t.Fatal(err)
	}
	for id, o := range q.Base.Elements {
		want := "monospace"
		if id == "explicit" {
			want = "serif"
		}
		if family := Obj(o["style"])["fontFamily"]; family != want {
			t.Fatalf("%s: want %s, got %v", id, want, family)
		}
	}
	if Obj(p.Doc["meta"])["x-defaultFont"] != "system-ui" {
		t.Fatal("preview changed original font")
	}
}
