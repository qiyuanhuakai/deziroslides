package trajectory

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestColumnEligibility(t *testing.T) {
	type row = map[string]any
	for _, sample := range []any{1., row{"x": .1, "y": 1.}, "#0a3Bff40"} {
		rows := []any{row{"t": 0., "value": sample}, row{"t": .3, "value": sample}, row{"t": 1., "value": sample}}
		k := PackLinear(rows)
		if k == nil || !reflect.DeepEqual(k.JSONList(), rows) || !k.EqualTrack(PackLinear(k.JSONList())) {
			t.Fatal(sample)
		}
		k.Row(0)["t"] = .9
		if k.Time(0) != 0 {
			t.Fatal("row reused")
		}
		rows[1].(row)["ease"] = "hold"
		if PackLinear(rows) != nil {
			t.Fatal("lost property")
		}
	}
	for _, v := range []any{nil, true, 1e7 + 1., math.Inf(1), math.NaN(), "#abcx", "bad", row{"x": 0., "y": 3., "z": 1.}, row{"x": 0.}} {
		if PackLinear([]any{row{"t": 0., "value": v}, row{"t": 1., "value": v}}) != nil {
			t.Fatal("unsupported", v)
		}
	}
	for _, ts := range [][]float64{nil, {0.}, {0., 1., 1.}, {0., .4}, {.1, 1.}, {0., math.NaN(), 1.}, {0., .9, .1, 1.}} {
		if TakeNumbers(ts, ts, nil) != nil {
			t.Fatal(ts)
		}
	}
}
func TestContourFlagsAndEdits(t *testing.T) {
	type row = map[string]any
	p := PackVertices([]any{row{"x": 0., "y": .4}, row{"x": .5, "y": .2}})
	rows := []any{row{"t": 0., "points": p}, row{"t": 1., "points": p, "closed": false, "keepStart": true}}
	k := PackContours(rows)
	if k == nil || !reflect.DeepEqual(k.JSONList(), rows) || k.Closed() || !k.EqualTrack(PackContours(k.JSONList())) {
		t.Fatal("flags changed")
	}
	a, _ := json.Marshal(rows)
	b, _ := json.Marshal(k)
	if string(a) != string(b) {
		t.Fatal("changed JSON")
	}
	for _, flags := range [][]byte{{0, 0}, {0, 15}, {12, 8}, {3, 17}, {0, 8}, {}} {
		if TakeContours([]float64{0, 1}, []*Path{p, p}, flags) != nil {
			t.Fatal(flags)
		}
	}
	rows[1].(row)["order"] = []any{0.}
	if PackContours(rows) != nil {
		t.Fatal("lost order")
	}
}
