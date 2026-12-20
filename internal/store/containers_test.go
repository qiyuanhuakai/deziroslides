package store

import (
	"reflect"
	"slices"
	"testing"
)

func containerDoc() (O, O, O) {
	d := NewPresentation()
	s := Find(d, "scenes", "s1")
	c := O{"id": "holder", "mode": "row", "x": 25., "y": 20., "w": 420., "h": 130., "padding": 10., "gap": 10., "children": []any{"a", "b", "c"}}
	s["containers"] = []any{c}
	Obj(s["base"])["elements"] = []any{tile("a"), tile("b"), tile("c")}
	return d, s, c
}
func TestFlowIntent(t *testing.T) {
	d, s, c := containerDoc()
	a, b, k := Definition(s, "a"), Definition(s, "b"), Definition(s, "c")
	c["align"] = "center"
	a["layout"] = O{"w": "fixed", "h": "fixed"}
	b["layout"] = O{"w": "fit", "naturalWidth": 125.}
	k["layout"] = O{"w": "fill"}
	v := Copy(d)
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	e := p.Base.Elements
	if Num(e["a"]["x"], 0) != 35. || Num(e["a"]["y"], 0) != 53. || Num(e["b"]["w"], 0) != 125 || Num(e["c"]["x"], 0) != 260 || Num(e["c"]["w"], 0) != 175 || !reflect.DeepEqual(v, d) {
		t.Fatal(e)
	}
	a["layout"] = O{"minWidth": 230.}
	b["layout"] = O{"maxWidth": 50.}
	k["layout"] = O{"maxWidth": 50.}
	p, err = Compile(d)
	if err != nil || Num(p.Base.Elements["a"]["w"], 0) != 280 {
		t.Fatal(err)
	}
	a["meta"] = O{"lockedLayout": true}
	delete(a, "layout")
	p, err = Compile(d)
	if err != nil || Num(p.Base.Elements["a"]["x"], 0) != 10 || Num(p.Base.Elements["a"]["y"], 0) != 10 {
		t.Fatal(err)
	}
	c["wrap"] = true
	c["mode"] = "column"
	c["minHeight"] = 65.
	p, err = Compile(d)
	if err != nil || Num(p.Base.Elements["c"]["x"], 0) <= Num(p.Base.Elements["b"]["x"], 0) {
		t.Fatal(err)
	}
}
func TestGridSpansAndErrors(t *testing.T) {
	d, s, c := containerDoc()
	c["mode"] = "grid"
	c["columns"] = 3.
	c["rows"] = 2.
	e := Definition(s, "b")
	e["layout"] = O{"column": 0., "row": 0., "colSpan": 2.}
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	if p.Base.Elements["c"]["x"] != 35. || p.Base.Elements["b"]["w"].(float64) < 262 || p.Base.Elements["a"]["x"].(float64) < 307 {
		t.Fatal(p.Base.Elements)
	}
	c["rows"] = 1.
	if _, err = Compile(d); err == nil || err.(*Problem).Code != "UNSATISFIABLE_LAYOUT" || !slices.Contains(err.(*Problem).IDs, "s1") {
		t.Fatal(err)
	}
	c["rows"] = 2.
	c["children"] = []any{"a", "a"}
	if _, err = Compile(d); err == nil || err.(*Problem).Code != "LAYOUT_CONFLICT" {
		t.Fatal(err)
	}
	c["children"] = []any{"sub"}
	s["containers"] = append(List(s["containers"]), O{"id": "sub", "mode": "column", "children": []any{"holder"}})
	if _, err = Compile(d); err == nil || err.(*Problem).Code != "LAYOUT_CYCLE" || len(err.(*Problem).IDs) != 3 {
		t.Fatal(err)
	}
}
