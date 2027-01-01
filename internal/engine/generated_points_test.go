package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestGeneratedPointsMatchEditableGeometry(t *testing.T) {
	box := Object{"x": 12.5, "y": -51.25, "w": 230.5, "h": 102.75}
	// Enumerate all placements of pen lifts and closes on a short path.
	for mask := range 1 << 8 {
		pts := make([]vertex, 4)
		want := make([]any, len(pts))
		for i := range pts {
			p := vertex{float64(i)*91 - 7, float64(i%3)*57 - 24, mask&(1<<i) != 0, mask&(16<<i) != 0}
			pts[i] = p
			v := Object{"x": (p.x - 12.5) / 230.5, "y": (p.y + 51.25) / 102.75}
			if p.move {
				v["move"] = true
			}
			if p.close {
				v["close"] = true
			}
			want[i] = v
		}
		path := localPoints(box, pts)
		pts[0].x = 923
		wire, err := json.Marshal(path)
		raw, _ := json.Marshal(want)
		if err != nil || !bytes.Equal(wire, raw) || !reflect.DeepEqual(list(path), want) {
			t.Fatalf("wire representation changed for flags %08b", mask)
		}
		for _, closed := range []bool{false, true} {
			g := func(v any) *ShapeGeometry {
				return BuildShape("polyline", 230.5, 102.75, Object{"points": v, "closed": closed, "generated": true})
			}
			src, dst := g(want), g(path)
			if !reflect.DeepEqual(src, dst) {
				t.Fatalf("flags=%08b closed=%t: want %#v, got %#v", mask, closed, src, dst)
			}
			for _, op := range dst.Ops {
				if len(op) != cap(op) {
					t.Fatal("unbounded command")
				}
			}
			dst.Ops[0][1] = 17
			list(path)[0].(Object)["x"] = 47.
			if !reflect.DeepEqual(src, g(path)) {
				t.Fatal("another frame modified the source")
			}
		}
	}
}
