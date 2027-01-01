package stage

import (
	"image"
	"math"
	"slices"
	"strconv"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestPathOverPremultiplied(t *testing.T) {
	for a := range uint32(256) {
		for k := range uint32(256) {
			ink := s.RGB(byte(k), byte(k*7), byte(k*13))
			dest := [4]byte{byte(255 - k), byte(k * 3), byte(k * 9), byte(127 + k)}
			got := dest
			pathOver(got[:], ink, a)
			for i, channel := range [4]byte{ink.R, ink.G, ink.B, 255} {
				want := byte((uint32(channel)*a + uint32(dest[i])*(255-a) + 127) / 255)
				if got[i] != want {
					t.Fatalf("alpha %d, input %d, channel %d: got %d want %d", a, k, i, got[i], want)
				}
			}
		}
	}
}

func TestPathStreamCoverageAndClipping(t *testing.T) {
	// Every pixel is blended once per path. Compare the actual shader with
	// the scanline compositor, including partially covered and reversed edges.
	cases := []struct {
		name   string
		radius float32
		lines  []pathLine
	}{
		{"stroke", 2.1, []pathLine{{-18, 1, 62, 37}, {62, 37, 19, 37}, {19, 37, 52, -8}, {52, -8, 52, 49}}},
		{"polygon", 0, []pathLine{{-5, 1.2, 49, 28.6}, {49, 28.6, 46.25, 39}, {46.25, 39, -5, 39}, {-5, 39, -5, 1.2}}},
		{"ring", 0, []pathLine{{-5, -1, 80, -1}, {80, -1, 80, 48}, {80, 48, -5, 48}, {-5, 48, -5, -1}, {15, 12, 15, 30}, {15, 30, 38, 30}, {38, 30, 38, 12}, {38, 12, 15, 12}}},
		{"ribbon", 0, []pathLine{{-23, 12, 33, 15.5}, {33, 15.5, 85, 19.875}, {85, 19.875, 88, 29.1}, {88, 29.1, 31.9, 22.3}, {31.9, 22.3, -23, 12}}},
		{"column", 0, []pathLine{{13, -12, 18, 29.3}, {18, 29.3, 35, 75}, {35, 75, 46, 75}, {46, 75, 24, -12}, {24, -12, 13, -12}}},
		{"slant", 0, []pathLine{{5.3, 2.1, 27.1, 42.3}, {27.1, 42.3, 66.1, 28.5}, {66.1, 28.5, 5.3, 2.1}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var c pathStream
			c.lines = tc.lines
			ink := pathStyle{s.RGBA(255, 90, 75, .65), tc.radius}
			clip := image.Rect(4, 3, 62, 39)
			// Check the disjointness property independently of blending.
			used := map[image.Point]bool{}
			c.spans(clip, ink, func(b image.Rectangle, ink pathStyle, winding float32, edges []pathEdge) {
				if !b.In(clip) || b.Empty() {
					t.Fatal("bad bounds", b)
				}
				for y := b.Min.Y; y < b.Max.Y; y++ {
					for x := b.Min.X; x < b.Max.X; x++ {
						pt := image.Pt(x, y)
						if used[pt] {
							t.Fatal("overlapping spans", pt)
						}
						used[pt] = true
					}
				}
				c.soft.emit(b, ink, winding, edges)
			})
			if len(used) == 0 {
				t.Fatal("nothing recorded")
			}
			got := ui.RenderDraw(66, 44, 1, func(p *ui.Painter, box ui.Rect) {
				p.Fill(box, s.RGB(0, 0, 0), 0)
				c.device.begin(p, ui.Matrix{A: 1, D: 1})
				c.spans(clip, ink, c.device.emit)
				c.device.flush()
			})
			want := image.NewRGBA(image.Rectangle{Max: c.soft.bounds.Size()})
			c.soft.raster(want)
			for y := 0; y < 44; y++ {
				for x := 0; x < 66; x++ {
					a := got.RGBAAt(x, y)
					b := want.RGBAAt(x-c.soft.bounds.Min.X, y-c.soft.bounds.Min.Y)
					if math.Abs(float64(a.R)-float64(b.R)) > 2 {
						t.Fatalf("%d,%d shader=%+v software=%+v", x, y, a, b)
					}
					if tc.name == "ring" {
						in := image.Pt(x, y).In(clip) && !image.Pt(x, y).In(image.Rect(15, 12, 38, 30))
						if (a.R > 127) != in {
							t.Fatal("winding", x, y, a)
						}
					}
				}
			}
		})
	}
}

func streamNode(id string) *Node {
	return &Node{ID: id, Kind: "shape", Type: "shape", Shape: "polyline", Width: 120, Height: 80, Alpha: .5,
		Transform: [8]float32{1, 0, 0, 1, 0, 0, 0, 1e-19}, Style: store.O{"border": "#ff0000", "borderWidth": 4.},
		Appearance: store.O{"geometry": store.O{"motionId": "warp"}},
		Geometry:   &ShapeGeometry{Open: true, Ops: [][]float32{{0, -300, -300}, {1, 300, 300}, {1, 300, -260}, {1, -260, 300}}}}
}
func TestPathStreamAvoidsPerShapeSurfaces(t *testing.T) {
	d := &Delta{Frame: Frame{Scene: "geometry", Width: 120, Height: 80, Background: "#000000", Nodes: []*Node{streamNode("x")}}}
	r := NewRenderer()
	defer r.Release()
	img := r.Render(d, 120, 80)
	if red := img.RGBAAt(20, 20).R; red < 126 || red > 129 {
		t.Fatal("translucent crossing darkened or missing", red)
	}
	if img.RGBAAt(12, 60).R != 0 {
		t.Fatal("paint outside stroke")
	}
	for i := 1; i < 32; i++ {
		n := streamNode(strconv.Itoa(i))
		n.Transform[4] = float32(2 * i)
		d.Nodes = append(d.Nodes, n)
	}
	for k := range 8 {
		d.Nodes[0].Geometry.Ops[1][2] += float32(k)
		r.Render(d, 240, 160)
		stats := r.StreamStats()
		if stats.Paths != len(d.Nodes) || stats.Draws != 1 || stats.Segments != len(d.Nodes)*3 || stats.Spans == 0 {
			t.Fatalf("not one shared run: %+v", stats)
		}
		if r.CacheBytes()["surfaces"] != 0 || r.used != 0 {
			t.Fatal("allocated a per-shape layer")
		}
	}
}

func TestPathStreamClosedStrokeAndCurves(t *testing.T) {
	// A rescaled unit contour must keep a uniform stroke width around
	// the ellipse. A clipped left half must not leave a chord through it.
	n := streamNode("outline")
	n.Shape, n.Geometry, n.Appearance = "ellipse", nil, nil
	n.Style["bg"] = "transparent"
	n.Transform = [8]float32{1, 0, 0, 1, -60, 0}
	var c pathStream
	style, ok := streamStyle(n, 1)
	if !ok || !c.projectScaled(unitOutlines[n.Shape], n.Matrix().Then(ui.Matrix{A: 2, D: 2}), &style, n.Width, n.Height) {
		t.Fatal("a plain curved outline did not enter the path stream")
	}
	if style.radius != 4 || len(c.lines) < 12 || len(c.lines) > pathMaxEdges {
		t.Fatalf("invalid contour radius %v with %d edges", style.radius, len(c.lines))
	}
	clip := image.Rect(0, 0, 128, 160)
	if !c.spans(clip, style, c.soft.emit) || c.soft.bounds.Empty() || !c.soft.bounds.In(clip) {
		t.Fatal("unexpected bounds", c.soft.bounds)
	}
	dst := image.NewRGBA(image.Rectangle{Max: c.soft.bounds.Size()})
	c.soft.raster(dst)
	for _, test := range []struct {
		x, y int
		on   bool
	}{
		{0, 0, true}, {0, 80, false}, {0, 159, true}, {100, 80, false}, {116, 80, true}, {123, 80, true}, {124, 80, false},
	} {
		got := dst.RGBAAt(test.x-c.soft.bounds.Min.X, test.y-c.soft.bounds.Min.Y)
		if test.on && (got.R < 110 || got.R > 129) || !test.on && got.R != 0 {
			t.Fatalf("%d,%d expected covered=%v: %v", test.x, test.y, test.on, got)
		}
	}
}

func TestPathStreamOrientedFillBudget(t *testing.T) {
	clip := image.Rect(0, 0, 2400, 1260)
	// The same broad contour has a very different cost after clipping.
	c := pathStream{lines: []pathLine{{-2, 2, 2399, 2}, {2399, 2, 2399, 1258}, {2399, 1258, -2, 1258}, {-2, 1258, -2, 2}}}
	if c.fillBands() != columnBands {
		t.Fatal("expected column strips")
	}
	c.device.p = &ui.Painter{}
	draw := func(b image.Rectangle, wantColumn bool) {
		t.Helper()
		calls := 0
		if !c.spans(b, pathStyle{}, func(r image.Rectangle, s pathStyle, base float32, edges []pathEdge) {
			if !r.In(b) || r.Empty() || (s.radius < 0) != wantColumn {
				t.Fatalf("unexpected span %v, %v", r, s)
			}
			if wantColumn && len(edges) != 2 {
				t.Fatal("offscreen contour did not supply both sides")
			}
			calls++
		}) || calls == 0 {
			t.Fatal("missing fill")
		}
	}
	draw(clip, false)
	draw(image.Rect(512, 238, 640, 995), true)
	draw(clip, false)
}

func TestPathStreamBoundsCrossingsBeforeDrawing(t *testing.T) {
	var c pathStream
	for i := range pathMaxEdges {
		v := float32(i)
		c.lines = append(c.lines, pathLine{v, 0, 16384 - v, 16384})
	}
	ok := c.spans(image.Rect(0, 0, 16384, 16384), pathStyle{radius: 2}, c.soft.emit)
	if ok || len(c.soft.runs) != 0 || cap(c.bands) != 0 {
		t.Fatal("excessive fan-out emitted a partial shape or retained its scratch space")
	}
	if !c.spans(image.Rect(0, 0, 96, 96), pathStyle{radius: 2}, c.soft.emit) || len(c.soft.runs) == 0 {
		t.Fatal("a normal clipped viewport was not usable afterwards")
	}
}

func TestPathStreamEligibility(t *testing.T) {
	n := streamNode("x")
	var stream pathStream
	check := func(want bool) {
		ink, ok := streamStyle(n, 1)
		if (ok && stream.project(n.Geometry, n.Matrix(), &ink)) != want {
			t.Fatalf("wrong eligibility for shape %+v", n)
		}
	}
	check(true)
	n.Transform[7] = .003
	check(false)
	n.Transform[7] = 0
	n.Transform[3] = 2
	check(false)
	n.Transform[3] = 1
	n.Text = "caption"
	check(false)
	n.Text = ""
	n.Style["borderDash"] = 2
	check(false)
	delete(n.Style, "borderDash")
	n.Geometry.Ops[1] = []float32{2, 0, 0, 1, 1}
	check(true)
	n.Geometry.Ops[1] = []float32{3, 120, 15, 40, 22, 64, 80}
	check(true)
	n.Geometry.Ops[1] = []float32{3, 12, 40}
	check(false)
	n.Geometry.Ops[1] = []float32{1, 1, 1}
	n.Geometry.Open = false
	check(false)
}

func TestPreparedVertexAndStyleChannels(t *testing.T) {
	// Standalone page below the historical track-count cutoff.
	p := densePlaybackPlan(t, 12)
	st := &p.Steps[0]
	id := "moving11"
	first := []any{store.O{"x": .125, "y": .25}, store.O{"x": .5, "y": 0.}, store.O{"x": 1., "y": .5}}
	last := slices.Clone(first)
	last[0] = store.O{"x": .125, "y": .95}
	o := p.Base.Elements[id]
	o["shape"] = "polyline"
	o["x-appearance"] = store.O{"geometry": store.O{"points": first}}
	st.Motion = append(st.Motion, store.MotionTrack{Start: 100, End: 1300, Spec: store.O{
		"kind": "shapePath", "id": "stretch", "targets": []any{id}, "ease": "smooth", "reverse": true,
		"shapeKeys": []any{store.O{"t": 0., "points": trajectory.PackVertices(first)}, store.O{"t": 1., "keepStart": true, "points": trajectory.PackVertices(last)}}}})
	for i, key := range []string{"x", "y", "w", "h", "opacity", "position", "style.bg"} {
		a, b := any(10.), any(30.)
		switch key {
		case "position":
			a, b = store.O{"x": 40., "y": 25.}, store.O{"x": 23., "y": 21.}
		case "opacity":
			a, b = .2, .85
		case "style.bg":
			a, b = "#114477", "#faed81"
		}
		st.Motion = append(st.Motion, store.MotionTrack{Start: 160, End: 1000, Spec: store.O{"kind": "keyframes", "property": key, "id": "keys" + strconv.Itoa(i), "targets": []any{id}, "ease": "in", "keys": []any{store.O{"t": 0., "value": a}, store.O{"t": 1., "value": b}}}})
	}
	matchDensePlayback(t, p)
	// Keep one frame in the presenter and an independent snapshot alive
	// while two other slots alternate between forward and backward seeks.
	live, err := NewPlaybackEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	var slots [3]PlaybackBuffer
	ref := fullSamples(t, p)
	held, err := live.SamplePlayback(1, 420, nil, nil, &slots[0])
	if err != nil {
		t.Fatal(err)
	}
	owned, err := live.SampleDelta(1, 676, nil, held)
	if err != nil {
		t.Fatal(err)
	}
	lastFrame := owned
	for i, ms := range []float64{674, 180, 300, 300, 1000, 900, 750, 1600, 100, 0, 240, 1600, 900} {
		d, err := live.SamplePlayback(1, ms, nil, lastFrame, &slots[1+i%2])
		if err != nil {
			t.Fatal(err)
		}
		expectFullSample(t, &d.Frame, ref(1, ms, nil))
		lastFrame = d
	}
	expectFullSample(t, &held.Frame, ref(1, 420, nil))
	expectFullSample(t, &owned.Frame, ref(1, 676, nil))
	e, err := NewCanvasEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	full := fullSamples(t, p)
	for _, ms := range []float64{0, 170.25, 832, 1600, 20} {
		opt := store.O{"handles": true, "edit": store.O{id: store.O{"w": 123.5, "x": 55.25}}}
		got, err := e.SampleDelta(1, ms, opt, nil)
		if err != nil || e.eval != nil {
			t.Fatal("editor did not prepare vertex channels", ms, err)
		}
		expectFullSample(t, &got.Frame, full(1, ms, opt))
	}
}
