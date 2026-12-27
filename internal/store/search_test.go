package store

import (
	"strings"
	"testing"
)

func TestReplaceVisibleRichAndFonts(t *testing.T) {
	d := NewPresentation()
	sc := Obj(List(d["scenes"])[0])
	link := `<a href="https://example.org/sea"><b>Se</b><span style="font-family:Example Sans;color:#123456">a</span></a> &amp; sea seaweed`
	Obj(sc["base"])["elements"] = []any{
		O{"id": "a", "type": "text", "x": 20, "y": 30, "w": 200, "h": 80, "content": link, "style": O{"fontFamily": "Example Sans"}},
		O{"id": "b", "type": "text", "x": 40, "y": 120, "w": 200, "h": 80, "content": "SEA", "locked": true},
	}
	page := Obj(List(d["slides"])[0])
	page["note"] = "sea"
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	r := db.Read()
	rev := r.Revision
	q := SearchQuery{Find: "sea", Replacement: "ocean", Word: true}
	found, err := r.Plan.FindDocument(q)
	if err != nil || len(found.Matches) != 3 || found.Changed != 2 || found.Skipped != 1 {
		t.Fatal(found, err)
	}
	q.Notes = true
	one, err := db.ReplaceDocument(rev, q, 1)
	if err != nil || one.Changed != 1 || len(one.Matches) != 4 {
		t.Fatal(one, err)
	}
	read := func() string { return Str(Definition(Obj(List(db.Read().Doc["scenes"])[0]), "a")["content"]) }
	if !strings.Contains(read(), `href="https://example.org/sea"><b>oc</b>`) || !strings.Contains(read(), `>ean</span></a> &amp; sea seaweed`) {
		t.Fatal(read())
	}
	if _, err = db.ReplaceDocument(rev, q, -1); err == nil {
		t.Fatal("stale match replaced")
	}
	if !db.History(false) || read() != link {
		t.Fatal("not lossless undo")
	}
	fonts := SearchQuery{Font: true, Shared: true, Find: "example sans", Replacement: "Maple Mono NF CN"}
	res, err := db.ReplaceDocument(db.Read().Revision, fonts, -1)
	if err != nil || res.Changed != 2 || !strings.Contains(read(), "Maple Mono NF CN") || !strings.Contains(read(), "#123456") {
		t.Fatal(res, err, read())
	}
	if !db.History(false) || read() != link {
		t.Fatal("font change undo")
	}
}
func TestSearchCJKAndProtectedMarkup(t *testing.T) {
	doc := O{"scenes": []any{O{"id": "s", "base": O{"elements": []any{
		O{"id": "a", "content": `<b>文</b>稿与文稿 <a href="https://a.b">链接</a>`}, O{"id": "b", "content": "文稿"},
	}}}}, "masters": []any{O{"id": "folio", "elements": []any{O{"id": "number", "content": "{page:02}"}}}}, "protections": []any{O{"level": "locked", "property": "text", "elementId": "b", "sceneId": "s"}}}
	p := &Plan{Doc: doc}
	q := SearchQuery{Find: "文稿", Replacement: "<新>", Shared: true}
	if found, err := searchFields(p, doc, q, -1, true); err != nil || found.Changed != 2 || found.Skipped != 1 || found.Matches[1].Start != 3 {
		t.Fatal(found, err)
	}
	if got := Str(Definition(Obj(List(doc["scenes"])[0]), "a")["content"]); got != `<b>&lt;</b>新&gt;与&lt;新&gt; <a href="https://a.b">链接</a>` {
		t.Fatal(got)
	}
	for _, term := range []string{"https", "href", "page"} {
		q.Find = term
		r, err := p.FindDocument(q)
		if err != nil || len(r.Matches) != 0 {
			t.Fatal(term, r, err)
		}
	}
}

func TestSearchScopedCommands(t *testing.T) {
	d := sampleBook()
	a := Find(d, "scenes", "s1")
	Obj(a["base"])["elements"] = []any{item("text", "a", O{"content": "Hello, <b>海</b>洋"})}
	Find(d, "slides", "p1")["note"] = "海洋"
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	cmd := O{"type": "replace_text", "scene_id": "s1", "find": "海洋", "replacement": ""}
	if _, err = db.Commands(db.Read().Revision, []any{cmd}, true, false); err != nil {
		t.Fatal(err)
	}
	after := db.Read()
	if Str(Definition(Find(after.Doc, "scenes", "s1"), "a")["content"]) != "Hello, <b></b>" || Find(after.Doc, "slides", "p1")["note"] != "海洋" {
		t.Fatal("scope or markup lost")
	}
	cmd["shared"] = true
	if _, err = db.Commands(after.Revision, []any{cmd}, true, false); err == nil {
		t.Fatal("ambiguous query accepted")
	}
}
