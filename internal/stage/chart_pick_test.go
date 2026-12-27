package stage

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"strings"
	"testing"
)

func TestChartDraftModel(t *testing.T) {
	d := store.NewPresentation()
	data := store.O{"id": "sheet", "columns": []any{store.O{"id": "region", "title": "Zone"}, store.O{"id": "last", "title": "2025"}}, "rows": []any{store.O{"id": "a", "values": store.O{"region": "River", "last": 52.}}, store.O{"id": "b", "values": store.O{"region": "Hill", "last": 63.}}}}
	d["datasets"] = []any{data}
	store.Obj(store.Find(d, "scenes", "s1")["base"])["elements"] = []any{store.O{"type": "chart", "id": "plot", "datasetId": "sheet", "x": 150., "y": 110., "w": 700., "h": 400., "data": store.O{"x": "region", "series": []any{"last"}, "chartType": "bar", "values": true, "title": "Stations"}}}
	plan, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	eval, err := NewEvaluator(plan.Book.Scenes["s1"])
	if err != nil {
		t.Fatal(err)
	}
	frame, err := eval.Sample(0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := frame.ByID("plot")
	if n == nil || frame.ChartDraft != nil {
		t.Fatal("pick information retained during playback")
	}
	view, err := eval.ChartScene(n, true, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if view.SVG != n.Chart || len(view.Parts) < 10 {
		t.Fatal("different layout", len(view.SVG), len(n.Chart), len(view.Parts))
	}
	var point, label *ChartPart
	for i := range view.Parts {
		p := &view.Parts[i]
		if p.Row == "a" && p.Kind == "point" {
			point = p
		}
		if p.Kind == "chartTitle" {
			label = p
		}
	}
	if point == nil || label == nil || view.Series("last") == nil {
		t.Fatal("missing parts", view.Parts)
	}
	box := point.Bounds(n)
	if got := view.Hit(n, ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 3); got != point {
		t.Fatal(got, point)
	}
	ghost, err := eval.ChartScene(n, true, false, label.Key)
	if err != nil || len(ghost.Parts) > 0 || strings.Contains(ghost.SVG, "Stations") {
		t.Fatal("ghost retained title", err)
	}
	n2 := *n
	n2.Data = store.With(n.Data, store.O{"chartType": "pie"})
	v, err := eval.ChartScene(&n2, false, true, "")
	if err != nil || v.SVG != "" {
		t.Fatal("unnecessary SVG", err)
	}
	arc := v.Part(point.Key)
	if arc == nil || arc.Shape != "arc" || !arc.Hit(arc.Path[0]+arc.Path[2]*.5, arc.Path[1], 1) || arc.Hit(arc.Path[0]+arc.Path[2], arc.Path[1]+arc.Path[2], 1) {
		t.Fatal(arc)
	}
}
