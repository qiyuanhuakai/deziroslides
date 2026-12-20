package store

import (
	"os"
	"reflect"
	"testing"
)

func TestClipboardPreservesSectionsAndInternalReferences(t *testing.T) {
	src := sampleBook()
	src["sections"] = []any{
		O{"id": "first", "title": "First", "slideIds": []any{"p1"}},
		O{"id": "empty", "title": "Future", "slideIds": []any{}, "collapsed": true},
		O{"id": "second", "title": "Second", "slideIds": []any{"p2"}, "hidden": true},
		O{"id": "excluded", "title": "Excluded", "slideIds": []any{"p3"}},
	}
	src["links"] = []any{O{"id": "related", "members": []any{O{"sceneId": "s1", "elementId": "A"}, O{"sceneId": "s2", "elementId": "A"}}}}
	p, err := Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	raw := Copy(src)
	batch, err := CopySections(p, []any{"second", "empty", "first"})
	if err != nil {
		t.Fatal(err)
	}
	if len(List(batch["scenes"])) != 2 || Find(batch, "slides", "p3") != nil {
		t.Fatal("unselected page copied")
	}
	original := Copy(batch)
	first, err := PasteSections(src, batch, "second")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, batch) {
		t.Fatal("clipboard mutated")
	}
	plan, err := Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	chapters := List(src["sections"])
	if len(chapters) != 7 || Obj(chapters[3])["title"] != "First" || Obj(chapters[4])["collapsed"] != true || Obj(chapters[5])["hidden"] != true {
		t.Fatal("order or flags lost")
	}
	if first == "p1" || plan.Book.Pages[2].ID() != first || plan.Book.Pages[3].ID() == "p2" {
		t.Fatal("not a new copy")
	}
	one, two := plan.Book.Pages[2].SceneID(), plan.Book.Pages[3].SceneID()
	continuity := func(id string) any { return Definition(Find(src, "scenes", id), "A")["continuityId"] }
	if continuity(one) == "same" || continuity(one) == nil || continuity(one) != continuity(two) {
		t.Fatal("internal object continuity not isolated")
	}
	links := List(src["links"])
	if len(links) != 2 {
		t.Fatal("missing semantic link")
	}
	members := List(Obj(links[1])["members"])
	if len(members) != 2 || Obj(members[0])["sceneId"] != one || Obj(members[1])["sceneId"] != two {
		t.Fatal("wrong semantic endpoints")
	}
	if !reflect.DeepEqual(Find(raw, "scenes", "s1"), Find(src, "scenes", "s1")) {
		t.Fatal("source changed")
	}
	only, err := CopySections(p, []any{"empty"})
	if err != nil {
		t.Fatal(err)
	}
	if id, e := PasteSections(src, only, "empty"); e != nil || id != "" {
		t.Fatal(id, e)
	}
	if _, e := Compile(src); e != nil {
		t.Fatal(e)
	}
}

func TestSectionPasteAtomicAndReusable(t *testing.T) {
	d := sampleBook()
	d["sections"] = append(List(d["sections"]), O{"id": "empty", "slideIds": []any{}})
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	first := db.Read()
	clip, err := CopyPages(first.Plan, []any{"p3"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		_, err = db.Change(db.Read().Revision, false, func(d O, _ *Plan) error {
			_, e := AppendToSection(d, clip, "empty")
			return e
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	second := db.Read()
	ids := List(second.Book.Get("sections", "empty")["slideIds"])
	if len(ids) != 2 || ids[0] == ids[1] {
		t.Fatal("wrong appended pages")
	}
	clip["sections"] = []any{O{"id": "bad", "slideIds": []any{"p3", "p3"}}}
	_, err = db.Change(second.Revision, false, func(d O, _ *Plan) error {
		_, e := PasteSections(d, clip, "empty")
		return e
	})
	if err == nil || db.Read().Revision != second.Revision || db.Read().Plan != second.Plan {
		t.Fatal("invalid paste escaped the transaction")
	}
}

func TestCopyComparisonIncludesIndependentViews(t *testing.T) {
	raw, err := os.ReadFile("../../examples/explore.deziro.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	clip, err := CopyPages(p, []any{"second"})
	if err != nil {
		t.Fatal(err)
	}
	if len(List(clip["scenes"])) != 5 || len(List(clip["links"])) != 1 {
		t.Fatal("comparison dependencies missing or unrelated scenes included")
	}
	dst := NewPresentation()
	first, err := PastePages(dst, clip, "p1")
	if err != nil {
		t.Fatal(err)
	}
	p, err = Compile(dst)
	if err != nil {
		t.Fatal(err)
	}
	page, ok := p.Book.Page(first)
	if !ok {
		t.Fatal("missing comparison")
	}
	views := List(p.Book.Get("scenes", page.SceneID())["views"])
	members := List(Obj(List(dst["links"])[0])["members"])
	if len(views) != 4 || len(members) != 4 {
		t.Fatal("wrong view count")
	}
	for i, v := range views {
		id := Str(Obj(v)["sceneId"])
		if id != Obj(members[i])["sceneId"] || Find(clip, "scenes", id) != nil {
			t.Fatal("target was not remapped")
		}
	}
}
