package store

import "testing"

func TestTermAmbiguity(t *testing.T) {
	doc, err := NewExample("rearrange", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	sc := Find(doc, "scenes", "scene")
	cmd := O{"step_id": "subtract", "from": []any{"xFirst", "xSecond", "nine"}, "to": []any{"first", "second", "total"}}
	for _, id := range []string{"xFirst", "xSecond", "first", "second"} {
		delete(Obj(Definition(sc, id)["data"]), "termKey")
	}
	counts := func() map[string]int {
		a, err := PairTerms(sc, cmd)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, v := range a {
			out[Str(Obj(v)["x-formula"])]++
			out[Str(Obj(v)["kind"])]++
		}
		return out
	}
	if n := counts(); n["key"] != 1 || n["unpaired"] != 4 || n["fade"] != 2 || n["fadeOut"] != 2 {
		t.Fatal(n)
	}
	cmd["pairs"] = []any{O{"kind": "copyTransform", "from": []any{"xFirst"}, "to": []any{"second"}}}
	if n := counts(); n["key"] != 1 || n["manual"] != 1 || n["structure"] != 1 || n["unpaired"] != 0 {
		t.Fatal(n)
	}
	cmd["pairs"] = []any{O{"kind": "split", "from": []any{"xFirst"}, "to": []any{"first", "second"}}}
	if n := counts(); n["split"] != 1 || n["fadeOut"] != 1 || n["key"] != 1 {
		t.Fatal(n)
	}
	cmd["pairs"] = []any{O{"kind": "merge", "from": []any{"xFirst", "xFirst"}, "to": []any{"first"}}}
	if _, err = PairTerms(sc, cmd); err == nil {
		t.Fatal("duplicate assignment")
	}
}
