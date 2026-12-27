package store

import (
	"fmt"
	"reflect"
	"testing"
	"weak"
)

func TestColdHistoryRetainsOneHundredSteps(t *testing.T) {
	s, err := New(NewPresentation(), "")
	if err != nil {
		t.Fatal(err)
	}
	baseline := s.Read()
	write := func(i int) {
		t.Helper()
		_, err := s.Change(s.Read().Revision, false, func(d O, p *Plan) error {
			Obj(d["meta"])["title"] = fmt.Sprintf("Title %d", i)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	write(1)
	if reflect.ValueOf(List(s.Read().Doc["scenes"])[0]).Pointer() != reflect.ValueOf(List(baseline.Doc["scenes"])[0]).Pointer() {
		t.Fatal("unchanged scene copied")
	}
	if s.Read().Doc["meta"].(O)["title"] == baseline.Doc["meta"].(O)["title"] {
		t.Fatal("edited meta shared")
	}
	s.balanceHistory(0)
	if !s.History(false) || s.Read().Dirty || s.Read().Plan != baseline.Plan {
		t.Fatal("saved identity lost")
	}
	if !s.History(true) || !s.Read().Dirty {
		t.Fatal("redo lost")
	}
	for i := 2; i <= 105; i++ {
		write(i)
	}
	s.balanceHistory(0)
	if u := s.HistoryUsage(); u.Hot != 0 || u.Undo != 100 || u.Redo != 0 {
		t.Fatal(u)
	}
	// No GC timing assumptions. Simulate dropped weak handles.
	for i := range s.undo {
		s.undo[i].prior = weak.Pointer[Plan]{}
	}
	for i := 104; i >= 5; i-- {
		if _, err = s.HistoryAt(s.Read().Revision, false); err != nil {
			t.Fatal(err)
		}
		if got := Obj(s.Read().Doc["meta"])["title"]; got != fmt.Sprintf("Title %d", i) {
			t.Fatal(i, got)
		}
	}
	if s.History(false) {
		t.Fatal("unexpected extra entry")
	}
	if u := s.HistoryUsage(); u.Undo != 0 || u.Redo != 100 {
		t.Fatal(u)
	}
	write(500)
	if s.Read().Redo || s.History(true) {
		t.Fatal("detached redo branch retained")
	}
}

func TestSharedImmutableCollectionsTrackReorderAndNil(t *testing.T) {
	prev := []any{O{"id": "a", "n": float64(8)}, O{"id": "b", "rows": []any{nil}}}
	next := []any{O{"id": "new"}, Copy(Obj(prev[1])), Copy(Obj(prev[0]))}
	out, equal := shareTree(prev, next)
	if equal || reflect.ValueOf(List(out)[2]).Pointer() != reflect.ValueOf(prev[0]).Pointer() {
		t.Fatal(out, equal)
	}
	for _, q := range [][2]any{{[]any(nil), []any{}}, {O(nil), O{}}, {O{"x": nil}, O{"y": nil}}, {[]any{nil}, []any{}}} {
		if _, same := shareTree(q[0], q[1]); same {
			t.Fatal("distinct values coalesced", q)
		}
	}
}
