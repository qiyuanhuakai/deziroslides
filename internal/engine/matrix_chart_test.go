package engine

import (
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/internal/marks"
)

func TestMatrixVisibleHitKeysAndCursorCache(t *testing.T) {
	m := marks.Matrix{Data: core.Grid{Type: "number", Rows: []string{"r1", "r2"}, Columns: []string{"a", "b"}, Cells: []core.Cell{{Row: "r1", Column: "a", Value: 0}, {Row: "r1", Column: "b", Value: nil}}}, Events: []marks.CellEvent{
		{ID: "v", Kind: "value.set", Row: "r2", Column: "a", Value: 9},
		{ID: "p", Kind: "cell.visit", Row: "r2", Column: "a"},
	}}
	cfg := Object{"chartType": "matrix", "matrix": &m}
	o := Object{"id": "m", "w": 300., "h": 200., "x-data": cfg, "x-dataset": Object{}}
	d := &Deck{}
	a := d.chart(o, nil, true)
	if !strings.Contains(a, ">0<") || !strings.Contains(a, `data-state="missing"`) || !strings.Contains(a, `data-state="pending"`) || strings.Contains(a, ">9<") {
		t.Fatal(a)
	}
	ix := d.charts["m"].index
	o["x-gridCursor"] = "p"
	b := d.chart(o, nil, true)
	if ix == nil || d.charts["m"].index != ix || !strings.Contains(b, ">9<") || !strings.Contains(b, `data-visit="1"`) {
		t.Fatal(b)
	}
	o["config"] = cfg
	draft := ChartDraft(o)
	if len(draft.Parts) != 5 || draft.Parts[3].Key != chartKey("point", "a", "r2") || draft.Parts[3].Text != "9" {
		t.Fatal(draft.Parts)
	}
	delete(o, "x-gridCursor")
	if d.chart(o, nil, true) != a {
		t.Fatal("reverse changed tile")
	}
	d.paintGeneration++
	d.expireCharts()
	if len(d.charts) != 0 {
		t.Fatal("stale matrix")
	}
}
