package webplayer

import (
	"bytes"
	"fmt"
	"testing"
)

func TestPathExtentDoesNotAdvanceTheVisibleSheet(t *testing.T) {
	p := retainedPlan("fade")
	points := make([]any, 101)
	for j := range points {
		points[j] = Object{"x": float64(j) / 100, "y": .3 + float64(j%2)*.6}
	}
	for i := 0; i < 13; i++ {
		if i == 5 {
			continue
		}
		id := fmt.Sprintf("p%d", i)
		shape := p.Base.Elements[id]
		shape["shape"] = "polyline"
		shape["x-appearance"] = Object{"geometry": Object{"points": points}}
		shape["style"] = Object{"border": "#ff0033", "borderWidth": 2.}
		shape["w"] = 600.
		shape["rotateZ"] = 0.
		shape["y"] = 50. + float64(i)*30
	}
	s, ref := New(p), New(p)
	r := Request{Retain: true, Stream: true}
	base := render(t, s, r)
	if base.Sheet == nil || base.Sheet.PathStep != 1 {
		t.Fatal("empty entry sheet")
	}
	render(t, ref, r)
	ack := base.Sheet.ID
	probe := func(at int, id uint32) [2]float32 {
		t.Helper()
		out, err := s.Call("pathExtent", Request{Index: at, Sheet: id})
		if err != nil {
			t.Fatal(err)
		}
		return out.([2]float32)
	}
	empty := [2]float32{}
	if probe(0, 0) != empty || probe(0, ack+1) != empty || probe(1, ack) != empty {
		t.Fatal("stale receipt or wrong index reserved a surface")
	}
	first := probe(0, ack)
	if first[0] < 600 || first[0] > 670 || first[1] < 360 || first[1] > 410 || first != probe(0, ack) {
		t.Fatal("swept or missing bounds", first)
	}
	r.Sheet, r.Base, r.Index = ack, base.Sequence, 1
	for _, ms := range []float64{27, 913, 441, 0, 1300} {
		r.MS = ms
		got, want := render(t, s, r), render(t, ref, r)
		if got.Sheet == nil || want.Sheet == nil || len(got.Sheet.data) == 0 || !bytes.Equal(got.Sheet.data, want.Sheet.data) || !bytes.Equal(encode(t, got), encode(t, want)) {
			t.Fatalf("idle probe changed visible frame or delta at %.1f", ms)
		}
		r.Base = got.Sequence
	}
	render(t, s, Request{Retain: true, Index: 3, MS: 340})
	if probe(0, ack) != empty {
		t.Fatal("retired sheet returned bounds")
	}
}
