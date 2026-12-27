package exporter

import (
	"archive/zip"
	"bytes"
	"context"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"io/fs"
	"strings"
	"testing"
)

func TestGridTableNativePPTX(t *testing.T) {
	doc := store.NewPresentation()
	doc["datasets"] = []any{O{"id": "sheet", "columns": []any{O{"id": "left", "title": "Tier"}, O{"id": "right", "title": "Value"}}, "rows": []any{O{"id": "low", "values": O{"left": "Alpha", "right": .75}}, O{"id": "high", "values": O{"left": "Beta", "right": "Gamma"}}}}}
	store.Obj(store.Find(doc, "scenes", "s1")["base"])["elements"] = []any{O{"id": "table", "type": "table", "datasetId": "sheet", "x": 34., "y": 30., "w": 800., "h": 400., "data": O{"widths": []any{25., 75.}, "heights": []any{20., 30., 50.}, "merges": []any{O{"row": 2., "column": 0., "rows": 1., "combine": true, "cols": 2.}}, "cellStyles": O{store.CellKey("low", "right"): O{"percent": true, "precision": 1., "color": "#1359a0"}}}}}
	plan, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	d, err := PlanDelivery(plan, "pptx", Options{PPTXMode: "editable"})
	if err != nil {
		t.Fatal(err)
	}
	renderer := stage.NewRenderer()
	defer renderer.Release()
	renderer.Bind(d.Plan)
	evaluator, err := stage.NewEvaluator(d.Plan)
	if err != nil {
		t.Fatal(err)
	}
	f, err := evaluator.Sample(0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	page := NativeOffice(f, renderer, false)
	if err = d.ResolvePage(0, page, nil); err != nil {
		t.Fatal(err)
	}
	if len(page.Objects) != 1 || page.Objects[0].MapKind != "table" {
		t.Fatalf("not a native table: %+v", page.Objects[0])
	}
	table := page.Objects[0].Table
	if table.Widths[1]/table.Widths[0] != 3 || table.Heights[2]/table.Heights[0] != 2.5 || len(table.Cells) != 5 {
		t.Fatal(table.Widths, table.Heights, len(table.Cells))
	}
	var out bytes.Buffer
	writer, err := NewPowerPoint(&out, 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	if err = writer.AppendObjects(d, 0, page); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err = VerifyPowerPoint(context.Background(), bytes.NewReader(out.Bytes()), int64(out.Len()), 1); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(z, "ppt/slides/slide1.xml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<a:tbl>", "75.0%", "Beta", "Gamma", `gridSpan="2"`, "1359A0"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("missing %s", want)
		}
	}
}
