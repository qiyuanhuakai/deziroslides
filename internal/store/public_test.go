package store

import (
	"bytes"
	"testing"
)

// A table is delivered as a whole. A binding only exposes one explicitly
// selected cell, even if other cells in the same row are private.
func TestPublicTableAndFieldPrivacy(t *testing.T) {
	d := sampleBook()
	row := O{"id": "row", "connection": "HIDDEN-DETAILS", "values": O{"note": "KEEP-VALUE", "y": "HIDDEN-CELL"}}
	column := O{"id": "y", "x-private": true}
	table := O{"id": "sheet", "columns": []any{O{"id": "note"}, column}, "rows": []any{row}, "x-comments": []any{"HIDDEN-COMMENT"}}
	d["datasets"] = []any{table}
	s := Find(d, "scenes", "s1")
	base := Obj(s["base"])
	root := List(base["elements"])
	chart := item("table", "values", O{"datasetId": "sheet", "x-note": "HIDDEN-NOTE"})
	base["elements"] = append(root, chart)
	compile := func() *Plan {
		t.Helper()
		p, err := Compile(d)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	checkBlocked := func() {
		t.Helper()
		p := compile()
		if _, err := p.Playback(false); err == nil || FileError(err).Code != "PRIVATE_DATASET" {
			t.Fatal(err)
		}
		b, err := MakeTemplate(p, true, "en")
		if err != nil || b.Ready() == nil {
			t.Fatal("private chart in example", err)
		}
	}
	checkBlocked()
	delete(column, "x-private")
	row["private"] = true
	checkBlocked()
	delete(row, "private")
	table["x-private"] = true
	checkBlocked()
	delete(table, "x-private")
	p := compile()
	wire, err := p.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	raw := asJSON(t, wire)
	if bytes.Contains(raw, []byte("HIDDEN-DETAILS")) || bytes.Contains(raw, []byte("HIDDEN-COMMENT")) || bytes.Contains(raw, []byte("HIDDEN-NOTE")) || !bytes.Contains(raw, []byte("KEEP-VALUE")) || !Has(table, "x-comments") || !Has(chart, "x-note") {
		t.Fatal("stripped a value, leaked an annotation or mutated source")
	}
	b, err := MakeTemplate(p, true, "en")
	if err != nil || b.Ready() != nil {
		t.Fatal("valid template blocked", err)
	}
	raw = asJSON(t, b.Doc)
	if !bytes.Contains(raw, []byte("KEEP-VALUE")) || bytes.Contains(raw, []byte("HIDDEN-NOTE")) {
		t.Fatal("template changed a normal column or kept a note")
	}
	base["elements"] = root
	column["x-private"] = true
	expr := O{"datasetId": "sheet", "rowId": "row", "columnId": "note"}
	s["bindings"] = []any{O{"targetId": "A", "property": "text", "expr": expr}}
	wire, err = compile().Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	raw = asJSON(t, wire)
	if bytes.Contains(raw, []byte("HIDDEN-")) || !bytes.Contains(raw, []byte("KEEP-VALUE")) {
		t.Fatal("incorrect cell selection")
	}
	expr["columnId"] = "y"
	if _, err = compile().Playback(false); err == nil || FileError(err).Code != "PRIVATE_DATASET" {
		t.Fatal(err)
	}
}

func TestPublicDesignAndCitation(t *testing.T) {
	d := sampleBook()
	theme := Find(d, "themes", "academic")
	theme["x-private"] = true
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Playback(false); err == nil || FileError(err).Code != "PRIVATE_CONTENT" {
		t.Fatal(err)
	}
	delete(theme, "x-private")
	d["references"] = []any{O{"id": "internal", "title": "HIDDEN-REF", "x-private": true}}
	Obj(Find(d, "scenes", "s1")["base"])["elements"] = []any{item("citation", "cite", O{"citationIds": []any{"internal"}})}
	p, err = Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Playback(false); err == nil || FileError(err).Code != "PRIVATE_CITATION" {
		t.Fatal(err)
	}
}

func TestPublicExtensionProjection(t *testing.T) {
	stage := O{"id": "test", "stages": O{"note": O{"step": "s", "x-trace": "gone"}, "x-hop": O{"step": "next"}}, "x-draft": "gone", "x-layerId": "keep", "values": O{"x-score": 2., "token": "yes", "note": "ok"}}
	v := Obj(publicInfo(stage))
	if v["x-layerId"] != "keep" || v["x-draft"] != nil || len(Obj(v["values"])) != 3 || len(Obj(v["stages"])) != 2 || len(Obj(Obj(v["stages"])["note"])) != 1 || stage["x-draft"] != "gone" {
		t.Fatal(v)
	}
}
