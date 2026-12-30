package stage

import (
	"bytes"
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestNativeVectorTransition(t *testing.T) {
	asset := func(svg string) store.O {
		a, err := store.Resource("vector.svg", "image/svg+xml", "vector", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">`+svg+"</svg>"))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	one := asset(`<rect x="10" y="10" width="80" height="80" rx="6" fill="#078782" stroke="#035967" stroke-width="4"/>`)
	two := asset(`<polygon points="90 90 10 90 50 10" fill="#5944ea" stroke="#13288b" stroke-width="4"/>`)
	node := func(id string, art store.O) store.O {
		return store.O{"id": id, "assetId": art["id"], "type": "svg", "x": 400, "y": 120, "w": 480, "h": 480}
	}
	start, end := node("from", one), node("to", two)
	e, r := matchDeck(t, []any{start, end}, store.O{"kind": "transform", "to": "to"}, one, two)
	draw := func(position float64, id string) []byte {
		f, err := e.Sample(1, position, nil)
		if err != nil {
			t.Fatal(err)
		}
		if problem := r.Check(f); problem != nil {
			t.Fatal(problem)
		}
		if id != "" {
			outputFrame(t, r, f, "vector-"+id)
		}
		return r.Render(&Delta{Frame: *f}, 640, 360).Pix
	}
	a := draw(0, "base")
	b := draw(165, "moving")
	c := draw(math.Inf(1), "end")
	if bytes.Equal(a, b) || bytes.Equal(b, c) || len(r.blends) != 1 {
		t.Fatal("not a geometric transform", len(r.blends))
	}
	if !bytes.Equal(b, draw(165, "")) || !bytes.Equal(a, draw(0, "")) {
		t.Fatal("reverse changed pixels")
	}
	e, r = matchDeck(t, []any{start}, store.O{"kind": "trace", "color": "#0a4367"}, one)
	tr := draw(142, "stroke")
	if bytes.Equal(tr, a) || !bytes.Equal(a, draw(600, "")) {
		t.Fatal("stroke did not restore the SVG")
	}
	if len(r.contours) == 0 {
		t.Fatal("expected actual contour tracing")
	}
	r.Bind(&store.Plan{Doc: store.O{}})
	if len(r.contours) != 0 || len(r.vectors) != 0 || len(r.blends) != 0 {
		t.Fatal("stale vector cache")
	}
}
