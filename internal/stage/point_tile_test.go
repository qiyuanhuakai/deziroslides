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
