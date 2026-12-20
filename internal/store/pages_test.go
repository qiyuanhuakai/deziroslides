package store

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func TestAtomicAcrossSlides(t *testing.T) {
	s, err := New(sampleBook(), "book.deziro.json")
	if err != nil {
		t.Fatal(err)
	}
	v := s.Read()
	var batch []any
	for i := 0; i < 20; i++ {
		cmd := O{"type": "create_base_element", "slide_id": fmt.Sprintf("p%d", 1+i%3), "element": tile(fmt.Sprintf("item%d", i))}
		batch = append(batch, cmd)
	}
	broken := clone(batch).([]any)
	delete(Obj(broken[9]), "slide_id")
	if r, e := s.Commands(v.Revision, broken, true, false); e == nil || e.(*Problem).Code != "AMBIGUOUS_TARGET" || *e.(*Problem).Index != 9 || r.Applied != 0 || s.Read() != v {
		t.Fatal(e, r)
	}
	// Include all three slides and scenes along with the 20 new object IDs.
	if r, e := s.Commands(v.Revision, batch, true, true); e != nil || len(r.Affected) != 26 || !slices.Contains(r.Affected, "item19") || !slices.Contains(r.Affected, "p2") || !slices.Contains(r.Affected, "s3") || s.Read() != v {
		t.Fatal(e, r)
	}
	r, e := s.Commands(v.Revision, batch, true, false)
	if e != nil || r.Applied != 20 || s.Read().Revision == v.Revision {
		t.Fatal(e, r)
	}
	if stale, err := s.Commands(v.Revision, batch, true, false); err == nil || stale.Revision != r.Revision {
		t.Fatal("stale revision accepted")
	}
	if !s.History(false) || !reflect.DeepEqual(s.Read().Doc, v.Doc) || s.Read().Revision <= r.Revision || s.Read().Undo {
		t.Fatal("batch undo failed")
	}
}

func TestLayoutAndRebinding(t *testing.T) {
	for _, name := range Layouts {
		d := NewPresentation()
		if err := ApplyLayout(d, "p1", name, "en"); err != nil {
			t.Fatal(err)
		}
		if _, err := Compile(d); err != nil {
			t.Fatal(name, err)
		}
	}
	d := NewPresentation()
	if err := ApplyLayout(d, "p1", "cards", "zh"); err != nil {
		t.Fatal(err)
	}
	elem := Obj(List(Obj(Find(d, "scenes", "s1")["base"])["elements"])[0])
	id := Str(elem["id"])
	elem["style"] = O{"color": "#445566"}
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Commands(s.Read().Revision, []any{O{"type": "apply_layout", "slide_id": "p1", "layout_id": "compare"}}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	r := s.Read()
	if len(List(Find(r.Doc, "slides", "p1")["unplaced"])) != 2 || len(r.Book.Warnings) != 1 {
		t.Fatal(r.Book.Warnings)
	}
	if Obj(r.Base.Elements[id]["style"])["color"] != "#445566" || Obj(r.Base.Elements[id]["x-styleSources"])["color"] != "object" {
		t.Fatal(r.Base)
	}
	if !s.History(false) || !reflect.DeepEqual(s.Read().Doc, d) {
		t.Fatal("layout not reversible")
	}
}

func TestResizeMasterAndBatch(t *testing.T) {
	d := sampleBook()
	d["masters"] = []any{O{"id": "head", "elements": []any{tile("logo")}}}
	Obj(d["meta"])["masterId"] = "head"
	a := Definition(Find(d, "scenes", "s1"), "A")
	a["role"] = "Body"
	a["style"] = O{"color": "#abcdef"}
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	prior := s.Read()
	if _, e = s.Commands(prior.Revision, []any{
		O{"type": "resize", "width": 960., "height": 720., "mode": "fit"},
		O{"type": "apply_layout", "layout_id": "cards", "slide_id": "p2"},
		O{"type": "apply_layout", "layout_id": "compare", "slide_id": "p3"},
		O{"type": "upsert_record", "collection": "themes", "record": Theme("night")},
		O{"type": "set_meta", "patch": O{"themeId": "night"}},
	}, false, false); e != nil {
		t.Fatal(e)
	}
	v := s.Read()
	for _, p := range v.Book.Scenes {
		o := p.Base.Elements["m_head_logo"]
		if Num(o["x"], 0) != 7.5 || Num(o["y"], 0) != 97.5 || Num(o["w"], 0) != 60 {
			t.Fatal(o)
		}
	}
	if Obj(v.Book.Scenes["s1"].Base.Elements["A"]["style"])["color"] != "#abcdef" {
		t.Fatal("lost object override")
	}
	if !s.History(false) || !reflect.DeepEqual(prior.Doc, s.Read().Doc) {
		t.Fatal("could not undo as one edit")
	}
}
