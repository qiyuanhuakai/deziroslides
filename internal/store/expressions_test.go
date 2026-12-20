package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublicEventData(t *testing.T) {
	d := sampleBook()
	d["variables"] = []any{O{"id": "size", "type": "number", "initial": 4}, O{"id": "omit", "type": "string", "initial": "PRIVATE-GLOBAL", "private": true}}
	d["datasets"] = []any{O{"id": "sheet", "columns": []any{O{"id": "x"}, O{"id": "y"}}, "rows": []any{O{"id": "row", "values": O{"x": "VISIBLE-VALUE", "y": "PRIVATE-CELL"}}}}}
	d["links"] = []any{O{"id": "PRIVATE-LINK", "members": []any{O{"sceneId": "s1", "elementId": "A"}, O{"sceneId": "s2", "elementId": "A"}}}}
	s := Find(d, "scenes", "s1")
	s["variables"] = []any{O{"id": "note", "type": "string", "initial": "PRIVATE-LOCAL", "private": true}}
	expr := O{"datasetId": "sheet", "rowId": "row", "columnId": "x"}
	binding := O{"targetId": "A", "property": "text", "expr": expr}
	s["bindings"] = []any{binding}
	Find(d, "slides", "p2")["hidden"] = true
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	public, e := p.Playback(false)
	if e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal(public)
	if strings.Contains(string(data), "PRIVATE-") || !strings.Contains(string(data), "VISIBLE-VALUE") {
		t.Fatal("incorrect runtime data selection")
	}
	binding["expr"] = O{"var": "note"}
	p, e = Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Playback(false); e == nil || !strings.Contains(e.Error(), "PRIVATE_VARIABLE") {
		t.Fatal(e)
	}
}
func TestExpressionDiagnostics(t *testing.T) {
	for code, expr := range map[string]O{
		"DANGLING_VARIABLE":  {"var": "missing"},
		"DANGLING_BINDING":   {"ref": "A.style.bg"},
		"DANGLING_DATASET":   {"datasetId": "missing", "columnId": "x", "rowId": "r"},
		"INVALID_ARITY":      {"op": "not", "args": []any{true, false}},
		"INVALID_OPERATOR":   {"op": "eval", "args": []any{"x"}},
		"INVALID_EXPRESSION": {"script": "arbitrary"},
	} {
		d := sampleBook()
		Find(d, "scenes", "s1")["bindings"] = []any{O{"targetId": "A", "property": "visible", "expr": expr}}
		_, e := Compile(d)
		if e == nil || e.(*Problem).Code != code || !strings.Contains(e.(*Problem).Path, "/bindings/0/expr") {
			t.Fatalf("expected %s, got %v", code, e)
		}
	}
}

func TestIsolatedPreviewJumpTargets(t *testing.T) {
	d := sampleBook()
	jump := O{"type": "jump", "slideId": "p2", "stepId": "two"}
	Find(d, "scenes", "s1")["events"] = []any{O{"id": "entry", "on": O{"type": "activate", "elementId": "A"}, "actions": []any{jump}}}
	Find(d, "slides", "p2")["hidden"] = true
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	q, err := p.InspectScene("s1")
	if err != nil {
		t.Fatal(err)
	}
	m := Obj(q.Doc["meta"])
	targets, aux := Obj(m["x-previewTargets"]), Obj(m["x-subplans"])
	if len(targets) != 1 || targets["p2"] != "s2" || len(aux) != 1 || aux["s2"].(*Plan).Index("two") != 2 {
		t.Fatal("preview must include only declared jump targets")
	}
	if _, err = p.Playback(false); err == nil || err.(*Problem).Code != "EXCLUDED_TARGET" {
		t.Fatal("public show must keep route checks", err)
	}
	jump["stepId"] = "missing"
	if _, err = Compile(d); err == nil || err.(*Problem).Code != "DANGLING_STEP" {
		t.Fatal(err)
	}
}
