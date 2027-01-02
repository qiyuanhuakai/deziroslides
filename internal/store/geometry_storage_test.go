package store

import (
	"bytes"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestStaticOutlineSharedUntilEdited(t *testing.T) {
	d, _ := vertexDocument()
	outline := func(sc O) O { return Obj(Obj(Obj(List(Obj(sc["base"])["elements"])[0])["appearance"])["geometry"]) }
	sc := Find(d, "scenes", "s1")
	points := []any{O{"x": 0., "y": 0.}, O{"x": .72, "y": .63}, O{"x": .92, "y": 1.}}
	Obj(List(Obj(sc["base"])["elements"])[0])["appearance"] = O{"geometry": O{"points": points, "closed": true}}
	original, err := dzs.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	compactPaths(d, "")
	path, ok := outline(sc)["points"].(*trajectory.Path)
	if !ok || path.Len() != 3 {
		t.Fatal("outline not packed")
	}
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	snap := s.Read()
	display := Obj(Obj(snap.Book.Scenes["s1"].Base.Elements["A"]["x-appearance"])["geometry"])
	if display["points"] != path {
		t.Fatal("projection expanded the original coordinates")
	}
	rev, err := s.ChangeProperties(snap.Revision, "s1", func(scene O, p *Plan) error {
		if outline(scene)["points"] != path {
			t.Fatal("unrelated edit expanded coordinates")
		}
		Obj(List(Obj(scene["base"])["elements"])[0])["x"] = 52.
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ChangeScene(rev, "s1", func(scene O, _ *Plan) error {
		rows, ok := outline(scene)["points"].([]any)
		if !ok {
			t.Fatal("not editable")
		}
		Obj(rows[1])["x"] = .58
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if path.At(1, 0) != .72 || !s.History(false) || !s.History(false) {
		t.Fatal("snapshot or undo changed")
	}
	now, err := dzs.Marshal(s.Read().Doc)
	if err != nil || !bytes.Equal(now, original) {
		t.Fatal("saved geometry changed", err)
	}
	if !s.History(true) || !s.History(true) || Obj(List(outline(s.Read().Book.Get("scenes", "s1"))["points"])[1])["x"] != .58 {
		t.Fatal("lost redo")
	}
}
