package compose

import (
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func view(t *testing.T, name string) lessonFixture {
	t.Helper()
	opt := Local()
	opt.Manager = pkgmanager.Manager{Dir: t.TempDir(), Capabilities: pkgmanager.HostCapabilities()}
	raw, err := dzsp.PackFS(t.Context(), os.DirFS("../../examples/extensions/views"))
	if err != nil {
		t.Fatal(err)
	}
	desc, err := opt.Manager.Install(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	return lessonFixture{opt, desc.Package.ID, lessonJSON(t, "views-data/"+name), name}
}

func TestViewGraph(t *testing.T) {
	l := view(t, "graph")
	m, s := l.open(t)
	if len(m.Initial.Relations) != 4 || len(m.Tracks) != 2 {
		t.Fatal("missing topology")
	}
	initial, _ := s.Step(0)
	merged, _ := s.Step(2)
	original, _ := initial.Pose("node/A")
	moved, err := s.Sample(t.Context(), 1, .5, nil)
	if err != nil {
		t.Fatal(err)
	}
	x, ok := moved.Pose("node/X")
	if !ok || x.Y != 210.5 {
		t.Fatal("midpoint", x.Y)
	}
	if len(merged.Relations()) != 4 || merged.Active("node/X") {
		t.Fatal(merged.Relations())
	}
	if r, ok := merged.Relation("edge/A-R"); !ok || r.To != "node/R" {
		t.Fatal(r)
	}
	for _, k := range []int{4, 1, 2, 3, 0} {
		f, e := s.Step(k)
		if e != nil {
			t.Fatal(e)
		}
		p, ok := f.Pose("node/A")
		if !ok || p.X != original.X || p.Y != original.Y {
			t.Fatal(p)
		}
	}
	_, p := l.insert(t)
	page := store.Find(p.Doc, "scenes", "lesson")
	el := store.Definition(page, "unit/node/R")
	if len(store.List(el["x-sourceEntities"])) != 2 {
		t.Fatal("missing provenance", el)
	}
	if _, err := p.Playback(false); err != nil {
		t.Fatal(err)
	}
}

func TestViewIntervals(t *testing.T) {
	l := view(t, "intervals")
	for _, dir := range []float64{1, -1} {
		l.input["direction"] = dir
		_, s := l.open(t)
		for _, step := range []int{0, 2, 3, 1, 2, 0} {
			f, err := s.Step(step)
			if err != nil {
				t.Fatal(err)
			}
			wide, ok := f.Mark("widespot", "selected")
			zoom, zok := f.Mark("zoomspot", "selected")
			if !ok || !zok || wide.Y != zoom.Y || math.Abs(zoom.Y-(538-93.*1.6)) > 1e-8 || (wide.Opacity == 0) != (step == 2) || (zoom.Opacity == 0) == (step == 2) {
				t.Fatal(step, wide, zoom)
			}
			if math.Abs((wide.X-691)/dir+1016.*10/240) > 1e-8 || math.Abs((zoom.X-691)/dir-1016.*6/48) > 1e-8 {
				t.Fatal(dir, wide, zoom)
			}
			for _, test := range []struct {
				layer string
				n     int
			}{{"widevalues", 40}, {"zoomvalues", 48}} {
				last, ok := f.MarkAt(test.layer, test.n-1)
				_, out := f.MarkAt(test.layer, test.n)
				if !ok || out || last.Key == "" {
					t.Fatal("wrong number of groups", test)
				}
			}
		}
	}
	l.insert(t)
	l.input["pin"] = l.input["to"]
	if _, err := l.build(t); err == nil {
		t.Fatal("accepted exclusive endpoint")
	}
}
func TestViewComparison(t *testing.T) {
	l := view(t, "comparison")
	m, s := l.open(t)
	if len(m.Initial.Layers) != 2 || m.Initial.Layers[0].Revision != "table-r1" {
		t.Fatal("source lost")
	}
	for _, n := range []int{1, 4, 3, 2, 4, 1, 2, 3} {
		f, err := s.Step(n)
		if err != nil {
			t.Fatal(err)
		}
		sorted := n == 2 || n == 3
		grid := "all"
		if sorted {
			grid = "ranked"
		}
		a, _ := f.Pose(grid)
		if !a.Visible {
			t.Fatal("active matrix hidden")
		}
		window, err := f.GridWindow(grid, nil)
		if err != nil {
			t.Fatal(err)
		}
		order := []string{"row01", "row02", "row03", "row04", "row05", "row06"}
		if sorted {
			order = []string{"row04", "row01", "row06"}
		}
		if len(window.Rows) != len(order) {
			t.Fatal(window.Rows)
		}
		for j, id := range order {
			cell := window.Cells[j*2+1]
			point, ok := f.Mark("points", id)
			if id == "row03" {
				if ok || !cell.Present || cell.Value != nil {
					t.Fatal("fabricated point for missing Y", point, cell)
				}
				continue
			}
			label, ok2 := f.Mark("names", id)
			chosen := n >= 3 && id == "row04" || n < 3 && id == "row01"
			if window.Rows[j].Key != id || !ok || !ok2 || point.Value != cell.Value || label.Label != window.Rows[j].Label ||
				point.Opacity != 1 || label.Opacity != 1 || cell.Active != chosen || (point.Width == 24) != chosen {
				t.Fatal(n, id, cell, point, label)
			}
		}
		other, _ := f.Mark("points", "row02")
		if sorted != (other.Opacity == 0) {
			t.Fatal("filter", n, other)
		}
	}
	l.insert(t)
	l.input["next"] = "row03"
	if _, err := l.build(t); err == nil {
		t.Fatal("selected missing value")
	}
}
func TestViewFigure(t *testing.T) {
	l := view(t, "figure")
	m, s := l.open(t)
	if len(m.Resources) != 1 || len(m.Tracks) != 10 {
		t.Fatal("unexpected assets or tracks")
	}
	start, _ := s.Step(0)
	after, _ := s.Step(3)
	x, _ := start.Pose("detail")
	y, _ := after.Pose("detail")
	in, err := s.Sample(t.Context(), 1, .5, nil)
	if err != nil {
		t.Fatal(err)
	}
	mid, _ := in.Pose("detail")
	if !reflect.DeepEqual(x, y) || mid.Width <= x.Width || mid.X <= x.X || mid.Resource != x.Resource {
		t.Fatal("return or motion mismatch", x, mid, y)
	}
	if active, _ := in.Pose("prompt"); active.Visible {
		t.Fatal("prompt obscures detail")
	}
	_, plan := l.insert(t)
	assets := store.List(plan.Doc["assets"])
	page := store.Find(plan.Doc, "scenes", "lesson")
	img := store.Definition(page, "unit/detail")
	if len(assets) != 1 || store.Obj(assets[0])["x-license"] != "LicenseRef-MITNC-1.0" || store.Obj(assets[0])["x-credit"] == nil ||
		img["assetId"] != "a_"+x.Resource || store.Obj(img["crop"])["width"] != 470./1280 {
		t.Fatal("lost crop or credit")
	}
	l.input["pin"] = O{"x": 0., "y": 0.}
	if _, err := l.build(t); err == nil {
		t.Fatal("annotation outside original crop accepted")
	}
}
func TestViewTopologySubsteps(t *testing.T) {
	head, err := NewDocument("lesson")
	if err != nil {
		t.Fatal(err)
	}
	b := newBuilder(t.Context(), head, "lesson", Local(), nil, Binding{ID: "unit", Kind: "package"})
	a := core.Entity{ID: "a", Kind: "rect", Width: 20, Height: 20}
	e := a
	e.ID = "b"
	e.X = 130
	link := core.Relation{ID: "link", From: "a", To: "b"}
	doc := core.Snapshot{Initial: core.Initial{Entities: []core.Entity{a}}, Stops: []core.Stop{{ID: "edit", Duration: 800}}, Events: []core.Event{
		{Kind: "entity.add", ID: "show", Target: core.Target{Entity: "b"}, New: &e, Milestone: "edit", At: .25},
		{Kind: "relation.set", ID: "join", Target: core.Target{Entity: "link"}, Relation: &link, Milestone: "edit", At: .5},
		{Kind: "relation.remove", ID: "cut", Target: core.Target{Entity: "link"}, Milestone: "edit", At: .625},
		{Kind: "relation.set", ID: "again", Target: core.Target{Entity: "link"}, Relation: &link, Milestone: "edit", At: .875},
	}}
	if err := b.materialize(Instance{ID: "unit", Scale: 1}, doc, ""); err != nil {
		t.Fatal(err)
	}
	ops := b.lists["ops/unit/edit"]
	if len(ops) != 4 {
		t.Fatal(ops)
	}
	for i, w := range []float64{200, 400, 500, 700} {
		if store.Obj(ops[i])["at"] != w {
			t.Fatal(i, ops)
		}
	}
	if store.Obj(store.Obj(ops[2])["set"])["visible"] != false || store.Obj(store.Obj(ops[3])["set"])["visible"] != true {
		t.Fatal("relation identity not reused")
	}
}
