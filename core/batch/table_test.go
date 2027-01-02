package batch_test

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

type row = batch.Record

func table(t *testing.T, rows ...row) *batch.Table {
	t.Helper()
	d, e := batch.Rows(t.Context(), "results", "row_id", rows)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func dataset(t *testing.T) *batch.Table {
	return table(t,
		row{"row_id": "c", "x": 21, "y": 40, "value": 0, "selected": false, "g": "control"},
		row{"row_id": "a", "x": 10, "y": 20, "value": 2, "selected": true, "g": "control"},
		row{"row_id": "b", "x": 30, "y": 10, "value": 4, "selected": true, "g": "case"},
		row{"row_id": "d", "x": 40, "y": 5, "value": nil, "selected": false, "g": "control"})
}
func TestTablePlan(t *testing.T) {
	d := dataset(t)
	s := d.Summary(0)
	if len(s.Sample) != 0 || s.Rows != 4 || s.Fields[3].Missing != 1 {
		t.Fatal(s)
	}
	ext, err := batch.Rows(t.Context(), "notes", "id", []row{{"id": "control", "marker": 2}, {"id": "case", "marker": 3}})
	if err != nil {
		t.Fatal(err)
	}
	ops := []batch.Op{
		{Op: "join", Right: "notes", LeftOn: "g", RightOn: "id", Cardinality: "m:1", Unmatched: "error", Columns: []string{"marker"}},
		{Op: "sort", Columns: []string{"g"}},
		{Op: "filter", Expr: row{"op": "gt", "args": []any{row{"input": "value"}, 0}}, Missing: "ignore"},
		{Op: "map", Name: "scaled", Expr: row{"op": "mul", "args": []any{row{"input": "value"}, row{"input": "marker"}}}},
		{Op: "transform", Name: "scaled", Expr: row{"op": "sqrt", "args": []any{row{"input": "scaled"}}}},
		{Op: "select", Columns: []string{"g", "scaled"}},
		{Op: "group_by", Columns: []string{"g"}},
		{Op: "aggregate", Measures: []batch.Measure{{Name: "average", Op: "mean", Column: "scaled"}, {Name: "n", Op: "count"}}},
	}
	input := map[string]*batch.Table{"notes": ext}
	a, stat, err := d.Run(t.Context(), ops, input)
	if err != nil || len(stat) != len(ops) || stat[2].Missing != 1 || stat[3].Shared != len(d.Names())+1 {
		t.Fatal(err, stat)
	}
	if a.Len() != 2 || a.At(0, "g") != "case" || a.At(0, "average") != math.Sqrt(12) || a.At(1, "average") != 2. {
		t.Fatal(a.Data())
	}
	b, _, _ := d.Run(t.Context(), ops, input)
	if !reflect.DeepEqual(a.Data(), b.Data()) || a.Revision() != b.Revision() {
		t.Fatal("unstable result")
	}
	for _, o := range []batch.Op{{Op: "join", Right: "notes"}, {Op: "transform", Name: "row_id", Expr: "x"}, {Op: "map", Name: "x", Expr: "y"}, {Op: "group_by", Columns: []string{"g"}}, {Op: "filter", Expr: "g"}, {Op: "map", Name: "test", Expr: "xyz()"}} {
		if r, _, e := d.Run(t.Context(), []batch.Op{o}, input); e == nil || r != nil {
			t.Fatal(o, r)
		}
	}
	if d.Len() != 4 || d.RowKey(0) != "c" || len(d.Names()) != 6 {
		t.Fatal("input mutated")
	}
}
func TestLayerProjectionReorderRemoval(t *testing.T) {
	a := dataset(t)
	mapping := batch.Mapping{ID: "observations", Kind: "circle", Role: "data-point", Key: "row_id", X: "x", Y: "y", Group: "g", Value: "value", Missing: "mark", Bind: row{"opacity": "selected ? 1 : 0.2"}}
	l, report, e := a.Map(t.Context(), mapping)
	if e != nil || report.Missing != 1 {
		t.Fatal(e, report)
	}
	b, e := l.Index()
	if e != nil || b.At(0).Opacity != .2 || b.At(1).Opacity != 1 {
		t.Fatal(e, b)
	}
	q := batch.Query{Role: "data-point", Group: "control", Max: contract.Ptr(3)}
	sel, e := b.Select(q)
	if e != nil || !slices.Equal(sel.Keys, []string{"c", "a", "d"}) {
		t.Fatal(sel, e)
	}
	if mark, hit := b.Hit(10, 20, 1); !hit || mark.Key != "a" {
		t.Fatal(mark)
	}
	if _, e = b.Select(batch.Query{Region: &batch.Region{Space: "local"}}); e == nil {
		t.Fatal("implicit sampling time")
	}
	region := batch.Region{Space: "local", MS: contract.Ptr(0.), W: 40, H: 40}
	tiles, e := b.Tiles(region, 1, 1)
	if e != nil || len(tiles) != 1 || tiles[0].Count != 4 || tiles[0].Min != 0 || tiles[0].Max != 4 || tiles[0].Missing != 1 {
		t.Fatal(tiles, e)
	}
	l, e = b.Edit(sel, batch.Change{Fill: "#888888", DX: 1}, "author")
	if e != nil {
		t.Fatal(e)
	}
	b, _ = l.Index()
	if _, e = b.Edit(sel, batch.Change{DX: 1}, "author"); contract.Code(e) != "stale_selection" {
		t.Fatal(e)
	}
	one, e := b.Select(batch.Query{Keys: []string{"a"}})
	if e != nil {
		t.Fatal(e)
	}
	l, e = b.Edit(one, batch.Change{DY: -12, Fill: "#AC1326"}, "manual")
	if e != nil {
		t.Fatal(e)
	}
	d := table(t, a.Row(1), a.Row(2), row{"row_id": "new", "x": 77, "y": 23, "g": "control", "value": 2, "selected": true})
	v, _, e := d.Map(t.Context(), mapping)
	if e != nil {
		t.Fatal(e)
	}
	v, missing, e := v.Rebind(l)
	if e != nil || !slices.Equal(missing, []string{"c", "d"}) {
		t.Fatal(e, missing)
	}
	b, e = v.Index()
	if e != nil {
		t.Fatal(e)
	}
	if m, ok := b.Hit(11, 8, 0); !ok || m.Key != "a" || m.Fill != "#AC1326" {
		t.Fatal(m, ok)
	}
	if b.At(2).Fill == "#888888" || b.At(2).Opacity != 1 {
		t.Fatal("new member inherited one-shot edit or lost binding")
	}
	if _, e := b.Select(batch.Query{Group: "outside"}); contract.Code(e) != "selection_empty" {
		t.Fatal(e)
	}
}
func TestMissingAndInputErrors(t *testing.T) {
	d := dataset(t)
	for _, v := range []any{false, math.Inf(1), math.NaN()} {
		p := d.Data()
		p.Columns["x"][2] = v
		if _, e := batch.New(t.Context(), p); e == nil || !strings.Contains(e.Error(), "x[b]") {
			t.Fatal(e)
		}
	}
	p := d.Data()
	p.Columns["row_id"][1] = "c"
	if _, e := batch.New(t.Context(), p); contract.Code(e) != "duplicate_key" {
		t.Fatal(e)
	}
	op := batch.Op{Op: "map", Name: "logv", Expr: row{"op": "log", "args": []any{row{"input": "value"}}}}
	if _, _, e := d.Run(t.Context(), []batch.Op{op}, nil); e == nil {
		t.Fatal("silently accepted invalid log")
	}
	op.Missing = "mark"
	a, stats, e := d.Run(t.Context(), []batch.Op{op}, nil)
	if e != nil || stats[0].Missing != 2 || a.At(0, "logv") != nil {
		t.Fatal(e, stats)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, e := d.Run(ctx, nil, nil); e == nil {
		t.Fatal("missed cancellation")
	}
	b, _ := json.Marshal(a.Data())
	if len(b) == 0 {
		t.Fatal("unserializable")
	}
}
