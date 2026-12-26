package stage

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func plotExample(t *testing.T, kind string, motions ...store.O) (*Evaluator, *Renderer) {
	t.Helper()
	o := store.NewPresentation()
	o["datasets"] = []any{store.O{"id": "stats", "title": "Change", "columns": []any{
		store.O{"id": "key", "title": "Name"}, store.O{"id": "v", "title": "Delta"}, store.O{"id": "year", "title": "Year"},
	}, "rows": []any{
		store.O{"id": "s", "values": store.O{"key": "South", "v": "-1.25", "year": "2024"}},
		store.O{"id": "n", "values": store.O{"key": "North", "v": "3.50", "year": "2025"}},
		store.O{"id": "w", "values": store.O{"key": "West", "v": "", "year": "2024"}},
		store.O{"id": "e", "values": store.O{"key": "East", "v": "1.25", "year": "2025"}},
	}}}
	sc := store.Find(o, "scenes", "s1")
	data := store.O{"x": "key", "series": []any{"v"}}
	if kind == "chart" {
		data["chartType"] = "bar"
	}
	store.Obj(sc["base"])["elements"] = []any{store.O{"id": "signed", "type": kind, "x": 140, "y": 102, "w": 1000, "h": 516, "datasetId": "stats", "data": data}}
	var steps []any
	for i, m := range motions {
		id := fmt.Sprint("op", i)
		a := store.With(m, store.O{"id": id, "version": 1, "targets": []any{"signed"}, "durationMs": 400})
		steps = append(steps, store.O{"id": "frame" + id, "ops": []any{}, "motion": []any{a}})
	}
	sc["steps"] = steps
	plan, err := store.Compile(o)
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEvaluator(plan)
	if err != nil {
		t.Fatal(err)
	}
	_, r := Select(plan, "stageNative")
	return e, r
}

func TestNativeDataMorphReversible(t *testing.T) {
	forms := []string{"table", "cards", "bars", "radial", "summary", "table"}
	var motions []store.O
	for i, form := range forms[1:] {
		motions = append(motions, store.O{"kind": "dataMorph", "form": form, "fromForm": forms[i], "columnId": "v", "unit": "%"})
	}
	e, r := plotExample(t, "table", motions...)
	var base, prior []byte
	sample := func(i int, ms float64, name string) []byte {
		frame, err := e.Sample(i, ms, nil)
		if err != nil {
			t.Fatal(err)
		}
		n := frame.ByID("signed")
		if n == nil {
			t.Fatal("missing data", i, frame.Issues)
		}
		plot := n.Plot
		if name == "origin" || name == "return" {
			if plot != nil || len(store.List(n.Dataset["columns"])) != 3 {
				t.Fatal("lost table", i, plot)
			}
		} else if plot == nil || len(plot.Items) != 4 || plot.Items[2].Present || plot.Items[1].Content != "3.50%" || plot.Items[2].Content != "–" || !plot.Items[1].Focus || plot.Items[0].Focus {
			t.Fatalf("wrong values %d %+v", i, plot)
		}
		if name == "bars" || name == "summary" {
			if plot.Items[0].Q.Height >= 0 || plot.Items[1].Q.Height <= 0 {
				t.Fatal("sign lost", plot.Items)
			}
		}
		if name != "" {
			outputFrame(t, r, frame, "forms-"+name)
		}
		return r.Render(&Delta{Frame: *frame}, 640, 360).Pix
	}
	base = sample(0, 0, "origin")
	prior = base
	for i, form := range forms[1:] {
		mid := sample(i+1, 200, fmt.Sprint("motion", i))
		if form == "table" {
			form = "return"
		}
		end := sample(i+1, math.Inf(1), form)
		if bytes.Equal(mid, prior) || bytes.Equal(mid, end) || bytes.Equal(end, prior) {
			t.Fatal("didn't animate", i)
		}
		if again := sample(i+1, 200, ""); !bytes.Equal(again, mid) {
			t.Fatal("non-deterministic seek", i)
		}
		prior = end
	}
	if !bytes.Equal(base, prior) {
		t.Fatal("table cells did not return to the original pose")
	}
}

func TestNativeChartGrowth(t *testing.T) {
	e, r := plotExample(t, "chart", store.O{"kind": "grow"}, store.O{"kind": "max", "color": "#ff6b4a"})
	var before []byte
	for _, ms := range []float64{0, 200, 400} {
		f, err := e.Sample(1, ms, nil)
		if err != nil {
			t.Fatal(err)
		}
		img := r.Render(&Delta{Frame: *f}, 640, 360)
		if bytes.Equal(before, img.Pix) {
			t.Fatal("missing growth", ms)
		}
		before = img.Pix
		outputFrame(t, r, f, fmt.Sprint("grow-", ms))
	}
	f, err := e.Sample(2, 200, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.ByID("signed").Chart, "#ff6b4a") {
		t.Fatal("max highlight missing")
	}
}
