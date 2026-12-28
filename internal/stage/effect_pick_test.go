package stage

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestEffectPickTrace(t *testing.T) {
	m := store.O{"id": "trail", "kind": "trace", "r": .5, "controlPoints": &motionPoints{coords: []ui.Point{{X: 0, Y: 0}, {X: 80, Y: 0}, {X: 80, Y: 120}}}}
	n := &Node{ID: "shape", Kind: "shape", Alpha: 1, Transform: [8]float32{0, 2, -2, 0, 350, 100}, Motion: []store.O{m}}
	f := &Frame{Width: 1000, Height: 600, Nodes: []*Node{n}}
	check := func(x, y float32, want string) {
		t.Helper()
		u, v := n.Point(x, y)
		if hit := f.PickEffect(u, v, 1); hit.Action != want {
			t.Fatal(x, y, hit)
		}
	}
	check(10, 0, "trail")
	check(80, 19, "trail")
	check(80, 40, "")
	m["reverse"] = true
	m["r"] = .75
	check(48, 0, "trail")
	check(55, 0, "")
	n.Alpha = 0
	check(48, 0, "")
	n.Alpha = 1
	n.Master = true
	check(48, 0, "")
	n.Master = false
	n.Width = 50
	n.Height = 40
	n.Motion = []store.O{{"id": "halo", "kind": "glow", "raw": .5}}
	check(-8, 10, "halo")
	check(-60, 10, "")
	n.Transform = [8]float32{1, 0, 0, 0, 125, 130}
	check(0, 0, "")
}
func TestEffectPickSeed(t *testing.T) {
	m := store.O{"kind": "particles", "id": "fall", "active": true, "raw": .5, "amount": 2., "count": 1., "rate": 0., "trail": .05, "path": []any{store.O{"x": 50., "y": 88.}, store.O{"x": 950., "y": 88.}}}
	f := &Frame{Width: 1000, Height: 500, Nodes: []*Node{{ID: "owner", Alpha: 1, Motion: []store.O{m}}}}
	x := 50 + 900*seedAt(1, 0)
	if f.PickEffect(x, 88, 0).Action != "fall" || f.PickEffect(x-9, 88, 0).Action != "fall" || f.PickEffect(x+8, 88, 0).Action != "" {
		t.Fatal("missing dot or trail", x)
	}
	m["active"] = false
	if f.PickEffect(x, 88, 1).Action != "" {
		t.Fatal("inactive effect")
	}
	m["active"] = true
	m["raw"] = 1.
	if f.PickEffect(x, 88, 1).Action != "" {
		t.Fatal("zero gain")
	}
	m["raw"] = .5
	m["path"] = &motionPoints{coords: []ui.Point{{X: 50, Y: 88}, {X: 950, Y: 88}}}
	if f.PickEffect(x, 88, 0).Action != "fall" {
		t.Fatal("catalog path")
	}
	// The paint budget includes trail segments. Later invisible emitters
	// must never intercept clicks.
	f.Nodes = append([]*Node{{ID: "prior", Alpha: 1, Motion: []store.O{store.With(m, store.O{"id": "many", "path": []any{store.O{"x": 0., "y": 17.}, store.O{"x": 50., "y": 17.}}, "count": float64(particleBudget)})}}}, f.Nodes...)
	if f.PickEffect(x, 88, 1).Action != "" {
		t.Fatal("invisible over-budget particle")
	}
}
