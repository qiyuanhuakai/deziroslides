package series

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestNumbersAreBitExact(t *testing.T) {
	r := rand.New(rand.NewPCG(2027, 4))
	for _, n := range []int{1, 2, 6, 65, 263, 1024} {
		for _, mode := range []int{0, 1, 2, 3, 4, 5} {
			v := make([]float64, n)
			for i := range v {
				x := float64(i)
				switch mode {
				case 0:
					v[i] = x / 1e5
				case 1:
					v[i] = (r.Float64() - .5) * 1e7
				case 2:
					v[i] = math.Cos(x * .02)
				case 3:
					v[i] = float64(i%17*i%17) / 1000.
				case 4:
					v[i] = []float64{-1, math.Copysign(0, -1), 1, math.SmallestNonzeroFloat64, 1e-29, safe, -safe, math.Pi, integerLimit, -integerLimit}[i%10]
				case 5:
					v[i] = .1242
				}
			}
			raw := column(nil, v, 17)
			d := reader{raw}
			out := make([]float64, n)
			if !d.column(out, 17) || len(d.data) > 0 {
				t.Fatal(mode, n)
			}
			for i := range v {
				if math.Float64bits(v[i]) != math.Float64bits(out[i]) {
					t.Fatalf("%d %d %g vs %g", mode, i, v[i], out[i])
				}
			}
		}
	}
}
func example(k Kind) []any {
	var a []any
	for i := 0; i < 36; i++ {
		t := float64(i) / 35
		switch k {
		case Points, Vertices:
			a = append(a, obj{"x": t, "y": 1 - t})
		case Keys:
			a = append(a, obj{"t": t, "value": obj{"x": math.Cos(t), "y": 1 - t}})
		case Contours:
			o := obj{"t": t, "points": []any{obj{"x": t, "y": .55}, obj{"x": .3, "y": 1 - t}}}
			if i%2 == 0 {
				o["closed"] = i%4 == 0
			}
			if i%3 == 0 {
				o["keepStart"] = true
			}
			a = append(a, o)
		}
	}
	return a
}
func TestSeriesScopedDecode(t *testing.T) {
	for _, k := range []Kind{Contours, Keys, Points, Vertices} {
		src := example(k)
		b := Pack(k, src)
		if len(b) == 0 {
			t.Fatal(k)
		}
		budget := 1 << 20
		got, ok := Decode(k, b, false, 4, &budget)
		if !ok || !reflect.DeepEqual(got, src) {
			t.Fatal(k)
		}
		exact := 1<<20 - budget
		check := exact
		compact, ok := Decode(k, b, true, 4, &check)
		one, _ := json.Marshal(compact)
		two, _ := json.Marshal(src)
		if !ok || check != 0 || !bytes.Equal(one, two) || !bytes.Equal(b, Pack(k, compact)) {
			t.Fatalf("compact %d remaining %d", k, check)
		}
		for n := 0; n < len(b); n++ {
			limit := exact
			if _, ok = Decode(k, b[:n], false, 4, &limit); ok || limit != exact {
				t.Fatal("prefix accepted", k, n)
			}
		}
		for _, bad := range [][]byte{append(bytes.Clone(b), 0), append([]byte{9}, b[1:]...)} {
			if _, ok := Decode(k, bad, true, 4, &budget); ok {
				t.Fatal(k, "accepted invalid block")
			}
		}
		limit := exact - 1
		if _, ok := Decode(k, b, true, 4, &limit); ok {
			t.Fatal(k, "node limit")
		}
		if _, ok := Decode(k, b, true, 1, &exact); ok {
			t.Fatal(k, "depth")
		}
		src[0].(obj)["x-project"] = true
		if Pack(k, src) != nil {
			t.Fatal(k, "discarded extension")
		}
	}
}
func FuzzRead(f *testing.F) {
	for k := Points; k <= Vertices; k++ {
		f.Add([]byte(Pack(k, example(k))))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) == 0 {
			return
		}
		budget := 1 << 16
		if v, ok := Decode(Kind(b[0]), b, true, 12, &budget); ok {
			raw := Pack(Kind(b[0]), v)
			if len(raw) == 0 || budget < 0 {
				t.Fatal("non-canonical output")
			}
		}
	})
}
