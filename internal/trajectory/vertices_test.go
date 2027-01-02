package trajectory

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

func TestExactVertexStorage(t *testing.T) {
	for _, n := range []int{2, 5, 6, 7, 8, 255, 511, 512} {
		for _, special := range []float64{1., math.Copysign(0, -1), .33333333333333, math.Nextafter(.5, .6), math.SmallestNonzeroFloat64} {
			values := make([]float64, 2*n)
			for i := range values {
				values[i] = float64((7937*i)%1000001) / 1e6
			}
			values[2*n-2] = special
			p := ReadVertices(n, func(i, j int) (byte, float64, bool) { return "xy"[j], values[i*2+j], true })
			if p == nil || p.Len() != n || p.NumberCount() != len(values) || !p.UnitVertices() {
				t.Fatal(n, special)
			}
			if (n >= 6 && special == 1) != (p.fixedLen != 0) {
				t.Fatal("unexpected representation", n, special)
			}
			q := &Path{fields: "xy", values: values}
			if !p.Equal(q) || !q.Equal(p) || !p.EqualRows(q.JSONList()) {
				t.Fatal("equality failed")
			}
			reverse := p.ReverseRing()
			restored := reverse.ReverseRing()
			for i, v := range values {
				for _, x := range []*Path{p, restored} {
					if math.Float64bits(x.NumberAt(i)) != math.Float64bits(v) || math.Float64bits(x.At(i/2, i%2)) != math.Float64bits(v) {
						t.Fatal(n, i, v, x.NumberAt(i))
					}
				}
			}
			if !reverse.Equal(q.ReverseRing()) {
				t.Fatal("winding mismatch")
			}
			for _, v := range []float64{0, .002, .531, 1} {
				want := q.Between(q.ReverseRing(), v)
				for _, got := range []*Path{p.Between(reverse, v), p.Between(q.ReverseRing(), v), q.Between(reverse, v)} {
					if !want.Equal(got) {
						t.Fatal("sample changed", n, special, v)
					}
				}
			}
			before, _ := json.Marshal(q.JSONList())
			after, _ := json.Marshal(p)
			if !bytes.Equal(before, after) {
				t.Fatal("JSON changed", n)
			}
		}
	}
}
