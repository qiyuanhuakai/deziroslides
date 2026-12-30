package engine

import (
	"math"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestPackedEmitterCoordinates(t *testing.T) {
	for _, timed := range []bool{true, false} {
		for _, curve := range []string{"linear", "bezier"} {
			data := make([]any, 32)
			for i := range data {
				v := Object{"x": float64(i * 13), "y": float64(i * i % 87), "z": float64(i % 3)}
				if timed {
					v["t"] = float64(i*i) / 961
				}
				data[i] = v
			}
			packed := trajectory.Pack(data)
			if packed == nil {
				t.Fatal("expected uniform data")
			}
			plain, p := NewPath(data, curve), NewPath(packed, curve)
			if p.packed != packed || p.points != nil {
				t.Fatal("expanded trajectory")
			}
			if !reflect.DeepEqual(p.distance, plain.distance) {
				t.Fatal("different lengths")
			}
			for j := range 151 {
				u := float32(j) / 150
				a, b := plain.Sample(float64(u)), p.Sample(float64(u))
				x, y := p.XY(u)
				if !reflect.DeepEqual(a, b) || float32(num(a["x"], 0)) != x || float32(num(a["y"], 0)) != y {
					t.Fatalf("timed=%t %s at %v %v vs %v (%v %v)", timed, curve, u, a, b, x, y)
				}
			}
		}
	}
}
func TestParticleBudgetAndRewind(t *testing.T) {
	spec := Object{"seed": 99., "rate": 0., "color": "#abc", "count": 10000., "trail": .04}
	e := NewEmitter(spec, .5, 0)
	points := func(t float32) (float32, float32) { return t * 100, t * 50 }
	sample := func(limit int) []Spark {
		var buf []Spark
		n := e.Emit(limit, points, func(s Spark) { buf = append(buf, s) })
		if n != limit || len(buf) != n {
			t.Fatal("incorrect budget", n, limit)
		}
		return buf
	}
	old := sample(45)
	if old[0].Trail || !old[1].Trail || old[1].U >= old[0].X || math.Abs(float64(old[0].X)-SeedAt(99, 0)*100) > .00001 {
		t.Fatal(old[:2])
	}
	if !reflect.DeepEqual(old[:3], sample(3)) || !reflect.DeepEqual(old, sample(45)) {
		t.Fatal("non-deterministic trail")
	}
	for _, v := range []float64{0, 1} {
		if NewEmitter(spec, v, 0).Emit(1, points, nil) != 0 {
			t.Fatal("invisible spark")
		}
	}
}
