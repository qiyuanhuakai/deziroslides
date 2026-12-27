package store

import (
	"reflect"
	"strings"
	"testing"
)

func gridFixture() O {
	return O{"id": "sheet", "columns": []any{O{"id": "name", "title": "Group"}, O{"id": "amount", "title": "Value"}}, "rows": []any{O{"id": "r1", "values": O{"name": "A", "amount": 3.}}, O{"id": "r2", "values": O{"name": "B", "amount": 5.}}}}
}
func gridBook() O {
	d := sampleBook()
	d["datasets"] = []any{gridFixture()}
	for i, k := range []string{"table", "chart"} {
		sid := []string{"s1", "s2"}[i]
		Obj(Find(d, "scenes", sid)["base"])["elements"] = []any{item(k, "display", O{"datasetId": "sheet"})}
	}
	return d
}
func TestGridSharedDatasetChoice(t *testing.T) {
	d := gridBook()
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	p := db.Read()
	uses := DatasetUses(p.Doc, "sheet")
	if len(uses) != 2 {
		t.Fatal(uses)
	}
	cmd := O{"type": "edit_grid", "dataset_id": "sheet", "scene_id": "s1", "element_id": "display", "edits": []any{O{"kind": "set", "row_id": "r1", "column_id": "amount", "value": 7., "expected": "3"}}}
	run := func() error { _, e := db.Commands(db.Read().Revision, []any{cmd}, true, false); return e }
	if err = run(); err == nil || !strings.Contains(err.Error(), "SHARED_DATASET") || db.Read().Revision != p.Revision {
		t.Fatalf("missing sharing protection: %v", err)
	}
	cmd["mode"] = "shared"
	if err = run(); err != nil {
		t.Fatal(err)
	}
	check := func(id string, expected float64) {
		t.Helper()
		if got := GridValue(Find(db.Read().Doc, "datasets", id), 1, 1); got != expected {
			t.Fatal(id, got, expected)
		}
	}
	check("sheet", 7.)
	if err = run(); err == nil {
		t.Fatal("stale grid write")
	}
	cmd["mode"] = "local"
	cmd["new_dataset_id"] = "other"
	Obj(List(cmd["edits"])[0])["expected"] = 7.
	Obj(List(cmd["edits"])[0])["value"] = 12.
	if err = run(); err != nil {
		t.Fatal(err)
	}
	check("sheet", 7.)
	check("other", 12.)
	if Definition(Find(db.Read().Doc, "scenes", "s1"), "display")["datasetId"] != "other" || Definition(Find(db.Read().Doc, "scenes", "s2"), "display")["datasetId"] != "sheet" {
		t.Fatal("wrong scene")
	}
	if GridValue(Find(p.Doc, "datasets", "sheet"), 1, 1) != 3. {
		t.Fatal("history modified")
	}
}
func TestGridPasteAndStyles(t *testing.T) {
	d := gridFixture()
	GridColumn(d, 1)["type"] = "number"
	snap := Copy(d)
	edit := O{"kind": "paste", "row_id": "r2", "column_id": "name", "expand": true, "values": []any{[]any{"C", "0.123", "new"}, []any{"D", "invalid"}}}
	if _, e := EditGrid(d, []any{edit}); e == nil || !reflect.DeepEqual(d, snap) || !strings.Contains(e.Error(), "/grid/3/2") {
		t.Fatal(e, d)
	}
	edit["values"] = []any{[]any{"C", "0.123", "new"}, []any{"D", "10"}}
	out, e := EditGrid(d, []any{edit})
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(d, snap) || GridValue(out, 2, 2) != "new" || GridValue(out, 3, 1) != 10. || GridLabel(GridValue(out, 2, 1), O{"percent": true, "precision": 1.}) != "12.3%" {
		t.Fatal(d, out)
	}
	style := O{"rowStyles": O{"r1": O{"ink": "row"}}, "columnStyles": O{"name": O{"ink": "col", "fill": "global"}}, "cellStyles": O{CellKey("r2", "name"): O{"ink": "cell"}}}
	if GridStyle(style, "r1", "name")["ink"] != "row" || GridStyle(style, "r2", "name")["ink"] != "cell" || GridStyle(style, "r1", "name")["fill"] != "global" || CellKey(nil, "a&b") != `[null,"a&b"]` {
		t.Fatal("override precedence")
	}
	GridColumn(d, 1)["expression"] = "sum"
	if _, e = EditGrid(d, []any{edit}); e == nil {
		t.Fatal("derived write")
	}
}
func TestGridReorderRetainsLabelsAndAnimation(t *testing.T) {
	d := gridBook()
	sc := Find(d, "scenes", "s1")
	obj := Definition(sc, "display")
	obj["data"] = O{"heights": []any{2., 3., 4.}}
	action := O{"targets": []any{"display"}, "index": 0., "kind": "rowHighlight"}
	sc["steps"] = []any{O{"motion": []any{action}}}
	cmd := O{"dataset_id": "sheet", "element_id": "display", "mode": "shared", "edits": []any{O{"kind": "move_row", "row_id": "r1", "to_id": "r2"}}}
	if e := editGridCommand(d, cmd, "s1", func(string) {}); e != nil {
		t.Fatal(e)
	}
	if GridValue(Find(d, "datasets", "sheet"), 1, 0) != "B" || Num(action["index"], -1) != 1 || List(Obj(obj["data"])["heights"])[1] != 4. {
		t.Fatal(action, obj)
	}
	cmd["edits"] = []any{O{"kind": "delete_row", "row_id": "r1"}}
	if e := editGridCommand(d, cmd, "s1", func(string) {}); e == nil {
		t.Fatal("lost animation reference")
	}
}

func TestGridColumnUseAndWidths(t *testing.T) {
	d := gridBook()
	sc := Find(d, "scenes", "s1")
	table := Definition(sc, "display")
	table["data"] = O{"widths": []any{35., 65.}}
	edit := O{"dataset_id": "sheet", "element_id": "display", "mode": "shared", "edits": []any{O{"kind": "insert_column", "column_id": "amount", "id": "units"}}}
	run := func() error { return editGridCommand(d, edit, "s1", func(string) {}) }
	if err := run(); err != nil {
		t.Fatal(err)
	}
	sizes := List(Obj(table["data"])["widths"])
	if len(sizes) != 3 || Num(sizes[2], 0) < 30 {
		t.Fatal("collapsed column", sizes)
	}
	edit["edits"] = []any{O{"kind": "set", "row_id": "r1", "column_id": "amount", "value": "not numeric"}}
	if err := run(); err == nil {
		t.Fatal("invalid shared chart data")
	}
	edit["edits"] = []any{O{"kind": "move_column", "column_id": "units", "to_id": "name"}}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	graph := Definition(Find(d, "scenes", "s2"), "display")
	if Obj(graph["data"])["x"] != "name" {
		t.Fatal("lost category key")
	}
}

func TestDataOrderFollowsItemIdentity(t *testing.T) {
	d := gridBook()
	row := O{"version": 1., "id": "r", "targets": []any{"display"}, "kind": "rows", "dataOrder": []any{"r2", "r1"}}
	cols := O{"version": 1., "id": "c", "targets": []any{"display"}, "kind": "columns", "dataOrder": []any{"name", "amount"}}
	Find(d, "scenes", "s1")["steps"] = []any{O{"id": "build", "ops": []any{}, "motion": []any{row, cols}}}
	if _, err := Compile(d); err != nil {
		t.Fatal(err)
	}
	cmd := O{"dataset_id": "sheet", "element_id": "display", "mode": "shared", "edits": []any{O{"kind": "move_row", "row_id": "r1", "to_id": "r2"}}}
	if err := editGridCommand(d, cmd, "s1", func(string) {}); err != nil {
		t.Fatal(err)
	}
	cmd["edits"] = []any{O{"kind": "delete_row", "row_id": "r1"}}
	if err := editGridCommand(Copy(d), cmd, "s1", func(string) {}); err == nil || !strings.Contains(err.Error(), "GRID_MEMBER_IN_USE") {
		t.Fatal(err)
	}
	isolateData(d)
	first := Obj(List(Find(d, "datasets", "sheet")["rows"])[0])
	if List(row["dataOrder"])[0] != first["id"] || first["id"] == "r2" || List(cols["dataOrder"])[0] != "name" {
		t.Fatal(row, cols, first)
	}
	if _, err := Compile(d); err != nil {
		t.Fatal(err)
	}
	row["dataOrder"] = []any{"missing"}
	if _, err := Compile(d); err == nil || !strings.Contains(err.Error(), "MOTION_TARGET") {
		t.Fatal(err)
	}
}
