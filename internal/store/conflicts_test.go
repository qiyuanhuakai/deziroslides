package store

import (
	"slices"
	"testing"
)

func TestShortestConflict(t *testing.T) {
	edges := map[string][]string{"A": {"B", "D"}, "B": {"C"}, "C": {"E"}, "D": {"A"}, "E": {"A"}, "ignored": {"ignored"}}
	e := cycles(edges, []string{"A"}, "CONSTRAINT_CYCLE", "/")
	if e == nil || !slices.Equal(e.(*Problem).IDs, []string{"A", "D", "A"}) {
		t.Fatal(e)
	}
	edges["E"] = []string{"E"}
	e = cycles(edges, []string{"A"}, "CONSTRAINT_CYCLE", "/")
	if e == nil || !slices.Equal(e.(*Problem).IDs, []string{"E", "E"}) {
		t.Fatal(e)
	}
}
func TestWeakCyclesDontConsumeSlots(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		d := teachingBook()
		sc := Find(d, "scenes", "s1")
		relations := append(List(sc["relations"]),
			O{"id": "first", "strength": "soft", "priority": 10.0, "type": "follow", "sourceId": "B", "targetId": "A"},
			O{"id": "second", "strength": "soft", "priority": 5.0, "type": "follow", "sourceId": "C", "targetId": "A"})
		if reverse {
			slices.Reverse(relations)
		}
		sc["relations"] = relations
		p, err := Compile(d)
		if err != nil {
			t.Fatal(err)
		}
		w := p.Book.Warnings
		if len(w) != 1 || w[0].Code != "SOFT_CONSTRAINT_UNSATISFIED" || !slices.Contains(w[0].IDs, "first") {
			t.Fatal(w)
		}
		prog := List(p.Book.Scenes["s1"].Base.Camera["x-constraints"])
		if len(prog) != 2 || Obj(prog[0])["id"] != "second" || Obj(prog[1])["id"] != "move" {
			t.Fatal(prog)
		}
	}
}
