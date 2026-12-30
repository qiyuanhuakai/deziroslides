package stage

import (
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"testing"
)

func TestGlyphOrigin(t *testing.T) {
	for _, v := range [][4]int{{2, 5, 1, 4}, {0, 2, 0, 1}, {1, 3, 0, 2}, {2, 99, 0, 0}} {
		if a, b := sourceRunes("🌍ATG", v[0], v[1]); a != v[2] || b != v[3] {
			t.Fatalf("%v got %d..%d", v, a, b)
		}
	}
	data, err := os.ReadFile("../engine/testdata/glyphs.deziro.json")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := store.LoadPlayback(data, dzs.Desktop(), "")
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEvaluator(plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, ms := range []float64{400, 790, 100, 400} {
		f, err := e.Sample(1, ms, nil)
		if err != nil {
			t.Fatal(err)
		}
		token := f.ByID("token")
		if token == nil || token.origin == nil || token.origin.Transform[4] != 50 || f.ByID("label").Transform[4] <= 50 {
			t.Fatalf("source changed at %v ms: %+v", ms, token)
		}
		key := store.Str(token.Spawn["key"])
		f, err = e.Sample(1, ms, store.O{"textPoints": store.O{key: []any{100., 90.}}})
		if err != nil {
			t.Fatal(err)
		}
		token = f.ByID("token")
		x, y := token.Point(50, 30)
		if token.Spawn != nil || x != float32(100+600*ms/800) || y != float32(90+360*ms/800) {
			t.Fatalf("%v: point %v %v", ms, x, y)
		}
	}
}
