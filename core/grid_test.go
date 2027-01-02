package core

import (
	"context"
	"reflect"
	"strconv"
	"testing"
)

func matrixSample() Snapshot {
	g := Grid{Type: "number", Rows: []string{"a", "b"}, Columns: []string{"x", "y", "z"}, Cells: []Cell{{Row: "a", Column: "x", Value: 0}, {Row: "a", Column: "y", Value: nil}}, ColumnLabels: []string{"X", "Y", "Z"}}
	e := Entity{ID: "data", Kind: "grid", Grid: &g}
	cell := Target{Entity: "data", Row: "b", Column: "y"}
	end := Target{Entity: "data", Row: "b", Column: "z"}
	return Snapshot{Format: Format, Initial: Initial{Entities: []Entity{e}}, Result: &ResultInfo{Name: "symbols", Revision: "r1"}, Events: []Event{
		{ID: "column", Kind: "range.mark", Target: Target{Entity: "data"}, Span: &Span{"y", "z", "#56cbdc"}},
		{ID: "set", Kind: "value.set", Target: cell, Value: 2, Milestone: "fill", Revision: "r1"},
		{ID: "end", Kind: "value.set", Target: end, Value: 4, Sources: []string{"set"}, Milestone: "fill"},
		{ID: "first", Kind: "cell.visit", Target: end},
		{ID: "second", Kind: "cell.visit", Target: cell},
		{ID: "hold", Kind: "cell.focus", Target: Target{Entity: "data", Row: "a", Column: "y"}},
	}}
}
func TestMatrixSparseOrderAndCursor(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, matrixSample())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seek := func(id string) (Frame, GridTile) {
		f, e := s.Seek(ctx, id, nil)
		if e != nil {
			t.Fatal(e)
		}
		a, e := f.GridWindow("data", nil)
		if e != nil {
			t.Fatal(e)
		}
		return f, a
	}
	f, a := seek("end")
	q := a.Cells
	if len(q) != 6 || !q[0].Present || q[0].Value != 0. || !q[1].Present || q[1].Value != nil || q[2].Present || q[2].Mark != "#56cbdc" || !q[4].Source || !q[5].Active || a.Columns[2].Label != "Z" || len(f.Visits("data")) != 0 {
		t.Fatal(a)
	}
	if _, e := f.GridWindow("data", &GridView{Column: "unrelated"}); e == nil {
		t.Fatal("dangling key")
	}
	last, tile := seek("hold")
	path := last.Visits("data")
	if len(path) != 2 || path[0].Column != "z" || path[1].Column != "y" || tile.Cells[4].Visit != 2 || !tile.Cells[1].Active || tile.Cells[1].Value != nil {
		t.Fatal(tile, path)
	}
	_, b := seek("set")
	if b.Cells[5].Present || !b.Cells[4].Active {
		t.Fatal(b)
	}
	_, again := seek("end")
	if !reflect.DeepEqual(a, again) {
		t.Fatal("jump changed state")
	}
	if len(last.Visits("data")) != 2 {
		t.Fatal("later read mutated an existing frame")
	}
	_, again = seek("first")
	if again.Cells[4].Visit != 0 || again.Cells[5].Visit != 1 {
		t.Fatal("future affected past")
	}
}
func TestInvalidGridEvents(t *testing.T) {
	for i, breakIt := range []func(*Snapshot){
		func(s *Snapshot) { s.Events[1].Revision = "r2" },
		func(s *Snapshot) { s.Events[1].Sources = []string{"end"} },
		func(s *Snapshot) { s.Events[1].Value = "1" },
		func(s *Snapshot) { s.Events[3].Target.Row = "a" },
		func(s *Snapshot) { s.Events[3].Target = Target{Entity: "data", Row: "a", Column: "y"} },
		func(s *Snapshot) { s.Events[3].Value = 1 },
		func(s *Snapshot) { s.Events[5].Target.Row = "missing" },
		func(s *Snapshot) { s.Initial.Entities[0].Grid.View = &GridView{Rows: 256, Columns: 256} },
		func(s *Snapshot) { s.Initial.Entities[0].Grid.Style = &GridStyle{Fill: "bad!"} },
	} {
		s := matrixSample()
		breakIt(&s)
		if _, err := Open(context.Background(), s); err == nil {
			t.Fatalf("accepted %d", i)
		}
	}
}
func TestWindowAtEndOfSparseRectangle(t *testing.T) {
	ctx := context.Background()
	g := Grid{Type: "number", View: &GridView{Rows: 2, Columns: 4, Follow: true}}
	for i := range 10000 {
		g.Rows = append(g.Rows, "r"+strconv.Itoa(i))
		g.Columns = append(g.Columns, "c"+strconv.Itoa(i))
	}
	s, err := Open(ctx, Snapshot{Format: Format, Initial: Initial{Entities: []Entity{{ID: "q", Kind: "grid", Grid: &g}}}, Events: []Event{{ID: "focus", Kind: "value.set", Target: Target{Entity: "q", Row: "r9999", Column: "c9999"}, Value: 17}}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f, err := s.Step(1)
	if err != nil {
		t.Fatal(err)
	}
	w, err := f.GridWindow("q", nil)
	if err != nil || len(w.Cells) != 8 || w.Cells[7].Value != 17. || w.Columns[0].Index != 9996 || w.Rows[1].Key != "r9999" {
		t.Fatal(err, w)
	}
	v, err := f.GridWindow("q", &GridView{Row: "r31", Rows: 1, Column: "c55", Columns: 1})
	if err != nil || len(v.Cells) != 1 || v.Rows[0].Index != 31 || v.Columns[0].Index != 55 {
		t.Fatal(err, v)
	}
}
