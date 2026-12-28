package stage

import (
	"strconv"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTracePointCoverage(t *testing.T) {
	d := &Delta{Frame: Frame{Scene: "spark", Width: 180, Height: 102, Background: "#192036"}}
	for i := 0; i < 120; i++ {
		width := float32(7.92)
		if i%3 == 0 {
			width = 11.13
		}
		n := &Node{Kind: "shape", Shape: "ellipse", Width: width, Height: 7.92, Alpha: float32(i%9+1) / 10,
			ID: "dot" + strconv.Itoa(i), Style: store.O{"bg": []string{"#29daff", "#d04c8955", "#000000", "#ffa306"}[i%4]},
			Transform: [8]float32{1.09, .093, -.01, 1, float32(i%12)*11 + .2, float32(i/12)*8 + 5.65}}
		d.Nodes = append(d.Nodes, n)
	}
	ref, got := NewRenderer(), NewRenderer()
	defer ref.Release()
	defer got.Release()
	for i := 0; i < 4; i++ {
		for _, n := range d.Nodes {
			// An angle without a gradient has no visible effect. It forces
			// the original independent full-opacity canvases in the reference.
			n.Appearance = store.O{"angle": 125.}
			n.Transform[4] += .139
		}
		expected := ref.Render(d, 270, 153)
		for _, n := range d.Nodes {
			n.Appearance = nil
		}
		result := got.Render(d, 270, 153)
		q := got.TraceStats()
		want := 0
		if i == 0 {
			want = 2
		}
		if q.PointBuilds != want || q.PointHits != 120-want {
			t.Fatalf("frame %d did not reuse translucent point surfaces: %+v", i, q)
		}
		checkTracePixels(t, expected, result, 3)
	}
	for _, n := range d.Nodes {
		n.Style["border"] = "#f5f6ff"
	}
	for i := 0; i < 4; i++ {
		got.Render(d, 270, 153)
	}
	if q := got.TraceStats(); q.PointHits+q.PointBuilds != 0 || len(got.points.used) != 0 {
		t.Fatalf("outlined face or retired radii retained: %+v", q)
	}
}

func TestTracePointRetainsContent(t *testing.T) {
	d := traceDemo(1)
	n := d.Nodes[0]
	n.Shape = "ellipse"
	n.Width = 40
	n.Height = 27
	n.Style["bg"] = "#ff5533"
	n.Motion = nil
	r := NewRenderer()
	defer r.Release()
	r.Render(d, 132, 88)
	if r.TraceStats().PointBuilds != 1 {
		t.Fatal("no tile")
	}
	n.SourceText = "present"
	r.Render(d, 132, 88)
	if r.TraceStats().PointHits != 0 {
		t.Fatal("skipped text")
	}
	n.SourceText = ""
	n.Appearance = store.O{"gradient": "#ffffff"}
	r.Render(d, 132, 88)
	if r.TraceStats().PointHits != 0 {
		t.Fatal("skipped gradient")
	}
	n.Appearance = nil
	n.Alpha = .000001
	clearImage := r.Render(d, 132, 88)
	n.Alpha = 0
	checkTracePixels(t, clearImage, r.Render(d, 132, 88), 0)
}

// Dense runs with many subpixel radii should use one sheet, stay independent
// of paint order, release it when unused, and not mutate the source nodes.
func TestPointSheetMatchesIndependentCoverage(t *testing.T) {
	d := &Delta{Frame: Frame{Scene: "dots", Width: 320, Height: 180, Background: "#192036"}}
	for i := 0; i < 160; i++ {
		size := float32(i%80)*.147 + 1.8
		n := &Node{ID: "dot" + strconv.Itoa(i), Kind: "shape", Shape: "ellipse", Width: size, Height: size + .625, Alpha: float32(1+i%15) / 16, Style: store.O{"bg": []string{"#29daff", "#da24559a", "#010101"}[i%3]}, Transform: [8]float32{1.04, .091, -.023, 1, float32(i%18)*13 + 7.125, float32(i/18)*12 + 6.89}}
		d.Nodes = append(d.Nodes, n)
	}
	r := NewRenderer()
	defer r.Release()
	plain := NewRenderer()
	defer plain.Release()
	for i := range 3 {
		for _, n := range d.Nodes {
			n.Appearance = store.O{"angle": 121.}
		}
		expected := plain.Render(d, 480, 270)
		for _, n := range d.Nodes {
			n.Appearance = nil
		}
		got := r.Render(d, 480, 270)
		checkTracePixels(t, expected, got, 4)
		work := r.TraceStats()
		if i == 0 && (work.PointSheets != 1 || work.PointBuilds != 80 || work.PointHits != 80) || i > 0 && (work.PointSheets != 0 || work.PointHits != 160) {
			t.Fatal(i, work)
		}
		if len(r.points.active) > 0 {
			t.Fatal("active sheet references escaped paint")
		}
		for _, n := range d.Nodes {
			n.Transform[4] += 1.5
		}
	}
	d.Nodes = nil
	for range 4 {
		r.Render(d, 480, 270)
	}
	if len(r.points.recent) != 0 || r.CacheBytes()["surfaces"] != 0 {
		t.Fatal("retired sheets retained")
	}
}
