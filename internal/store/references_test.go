package store

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func item(kind, id string, other O) O {
	o := tile(id)
	o["type"] = kind
	delete(o, "shape")
	for k, v := range other {
		o[k] = v
	}
	return o
}
func TestLibrary(t *testing.T) {
	entries, err := ParseBibTeX(`% demo
    @article{a,title={Sample {A} \& One},author="Foo and Bar",year=2025,doi="https://doi.org/10.1234/ABC"}
    @misc(b,doi={doi:10.1234/abc})
    @book{c,title="Another" # { book},year={2024}}
    `)
	if err != nil || len(entries) != 2 || entries[0]["title"] != "Sample A & One" || entries[0]["author"] != "Foo, Bar" || entries[1]["title"] != "Another book" {
		t.Fatal(err, entries)
	}
	for _, s := range []string{"", "@inproceedings{s,title={oops}", "@invalid{"} {
		if _, err := ParseBibTeX(s); err == nil {
			t.Fatal(s)
		}
	}
	d := sampleBook()
	d["references"] = []any{entries[0], O{"id": "dup", "doi": "DOI:10.1234/ABC"}}
	if _, err := Compile(d); err == nil || err.(*Problem).Code != "DUPLICATE_DOI" {
		t.Fatal(err)
	}
}
func TestReferenceOrderAndDeletion(t *testing.T) {
	d := sampleBook()
	for _, id := range []string{"s1", "s2"} {
		Obj(Find(d, "scenes", id)["base"])["elements"] = []any{
			item("figure", "fig", O{"data": O{"items": []any{O{"id": "left", "assetId": "x"}, O{"id": "right", "assetId": "y"}}}, "caption": "Fig {n}"}),
			item("reference", "ref", O{"referenceKey": O{"sceneId": "s1", "elementId": "fig", "itemId": "left"}, "data": O{"prefix": "Fig. "}})}
	}
	check := func(e string) {
		t.Helper()
		p, err := Compile(d)
		if err != nil {
			t.Fatal(err)
		}
		if x := p.Book.Scenes["s2"].Base.Elements["ref"]["content"]; x != e {
			t.Fatal(x, e)
		}
	}
	check("Fig. 1A")
	Find(d, "sections", "sec1")["slideIds"] = []any{"p2", "p1", "p3"}
	panels := List(Obj(Definition(Find(d, "scenes", "s1"), "fig")["data"])["items"])
	panels[0], panels[1] = panels[1], panels[0]
	check("Fig. 2B")
	if e := DuplicatePage(d, "p1", "p4", "s4", false, O{}); e != nil {
		t.Fatal(e)
	}
	if Obj(Definition(Find(d, "scenes", "s4"), "ref")["referenceKey"])["sceneId"] != "s4" {
		t.Fatal("copy points to original")
	}
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	v := s.Read()
	del := O{"type": "delete_base_element", "scene_id": "s1", "element_id": "fig"}
	if _, err := s.Commands(v.Revision, []any{del}, true, false); err == nil || err.(*Problem).Code != "DANGLING_REFERENCE" || v != s.Read() {
		t.Fatal(err)
	}
	if _, err := s.Commands(v.Revision, []any{O{"type": "detach_references", "scene_id": "s1", "element_id": "fig"}, del}, true, false); err != nil {
		t.Fatal(err)
	}
	if ref := Definition(Find(s.Read().Doc, "scenes", "s2"), "ref"); ref["type"] != "text" || ref["content"] != "Fig. 2B" || Has(ref, "referenceKey") {
		t.Fatal(ref)
	}
	if !s.History(false) || !reflect.DeepEqual(v.Doc, s.Read().Doc) {
		t.Fatal("undo")
	}
}
func TestPublicReferenceLists(t *testing.T) {
	d := sampleBook()
	d["references"] = []any{O{"id": "refA", "title": "SENTINEL"}, O{"id": "refB", "title": "Public <text>"}}
	Find(d, "slides", "p1")["title"] = "SENTINEL"
	Find(d, "slides", "p1")["hidden"] = true
	for id, key := range map[string]string{"s1": "refA", "s2": "refB"} {
		Obj(Find(d, "scenes", id)["base"])["elements"] = []any{item("citation", "cite", O{"citationIds": []any{key}})}
	}
	target := Obj(Find(d, "scenes", "s3")["base"])
	target["elements"] = []any{
		item("reference", "bib", O{"data": O{"variant": "bibliography"}}),
		item("reference", "toc", O{"data": O{"variant": "agenda"}})}
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	original := Str(p.Book.Scenes["s3"].Base.Elements["bib"]["content"])
	if !strings.Contains(original, "SENTINEL") {
		t.Fatal(original)
	}
	q, err := p.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(q)
	if bytes.Contains(raw, []byte("SENTINEL")) || !bytes.Contains(raw, []byte("[2] Public")) || p.Book.Scenes["s3"].Base.Elements["bib"]["content"] != original {
		t.Fatal("bibliography leak or mutation")
	}
	Obj(Find(d, "scenes", "s1")["base"])["elements"] = []any{item("table", "target", nil)}
	target["elements"] = []any{item("reference", "link", O{"referenceKey": O{"sceneId": "s1", "elementId": "target"}})}
	p, err = Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Playback(false); err == nil || err.(*Problem).Code != "EXCLUDED_TARGET" {
		t.Fatal(err)
	}
}
func TestMasterDoesNotMutateScenes(t *testing.T) {
	d := sampleBook()
	d["masters"] = []any{O{"id": "main", "pageNumbers": true, "sectionProgress": true, "header": "{title}", "footer": "{page} of {pages}"}}
	Obj(d["meta"])["masterId"] = "main"
	Find(d, "slides", "p2")["title"] = "<Second>"
	Find(d, "slides", "p3")["hideMaster"] = true
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	elems := p.Book.Scenes["s2"].Base.Elements
	if elems["m_main_header"]["content"] != "&lt;Second&gt;" || elems["m_main_number"]["content"] != "2 / 3" || elems["m_main_footer"]["content"] != "2 of 3" || len(p.Book.Scenes["s3"].Base.Elements) > 0 || len(allObjects(Find(d, "scenes", "s2"))) != 1 {
		t.Fatal(elems)
	}
}

func TestStyleOwnership(t *testing.T) {
	d := sampleBook()
	e := Definition(Find(d, "scenes", "s2"), "A")
	e["role"] = "Body"
	e["style"] = O{"color": "#ffaabb"}
	Find(d, "slides", "p2")["styles"] = O{"Body": O{"color": "#332244"}}
	Obj(List(Find(d, "scenes", "s2")["steps"])[0])["ops"] = []any{O{"op_id": "ink", "action": "update", "targetId": "A", "scope": "step-only", "set": O{"style": O{"color": "#ffaabb", "fontSize": 32.}}}}
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	check := func(i int, key, source string) {
		t.Helper()
		o := s.Read().Book.Scenes["s2"].At(i).S.Elements["A"]
		if Obj(o["x-styleSources"])[key] != source {
			t.Fatal(i, key, source, o)
		}
	}
	check(0, "color", "object")
	check(1, "color", "step")
	check(1, "fontSize", "step")
	check(2, "fontSize", "theme")
	check(2, "color", "object")
	if _, err = s.Commands(s.Read().Revision, []any{
		O{"type": "reset_style", "scene_id": "s2", "element_id": "A", "op_id": "ink", "key": "color"},
		O{"type": "reset_style", "scene_id": "s2", "element_id": "A", "key": "color"},
	}, false, false); err != nil {
		t.Fatal(err)
	}
	check(0, "color", "slide")
	check(1, "color", "slide")
	check(1, "fontSize", "step")
}
