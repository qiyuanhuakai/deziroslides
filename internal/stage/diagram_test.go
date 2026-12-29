package stage

import (
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestSineFrameAndSeek(t *testing.T) {
	d, err := store.NewExample("sine", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, public := range []bool{false, true} {
		var plan *store.Plan
		if public {
			plan, err = p.Playback(false)
		} else {
			plan, err = p.InspectScene("scene")
		}
		if err != nil {
			t.Fatal(err)
		}
		evaluator, err := NewCanvasEvaluator(plan)
		if err != nil {
			t.Fatal(err)
		}
		get := func(ms float64, opts store.O) *Frame {
			f, err := evaluator.Sample(1, ms, opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Issues) != 0 {
				t.Fatal(public, ms, f.Issues)
			}
			if f.ByID("wave") == nil || f.ByID("wave").Geometry == nil || len(f.ByID("wave").Geometry.Ops) < 35 {
				t.Fatal(public, "missing curve", ms)
			}
			return f
		}
		widgets := store.O{"interactions": []any{store.O{"type": "widget", "controlId": "amplitude", "value": 1.6}, store.O{"type": "widget", "controlId": "omega", "value": 2.}}}
		first := get(1500, nil)
		if first.ByID("height").Text != "y = 1.00" || first.ByID("period").Text != "T = 6.28 s" {
			t.Fatal(public, first.ByID("height").Text, first.ByID("period").Text)
		}
		get(9500, widgets)
		next := get(1500, widgets)
		if next.ByID("height").Text != "y = 0.00" || next.ByID("period").Text != "T = 3.14 s" || next.ByID("seconds").Text != "t = 1.57 s" {
			t.Fatal(public, next.ByID("height").Text, next.ByID("period").Text, next.ByID("seconds").Text)
		}
		if math.Abs(float64(next.ByID("probe").Box[1]-first.ByID("probe").Box[1])-337/4.5) > .01 || get(1500, nil).ByID("probe").Box != first.ByID("probe").Box {
			t.Fatal(public, "point failed to follow", first.ByID("probe").Box, next.ByID("probe").Box)
		}
	}
}

func TestAlgorithmMilestones(t *testing.T) {
	p := sample(t, "sortCompare")
	ev, err := NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		n           int
		left, right string
	}{{0, "0", "0"}, {1, "1", "1"}, {2, "3", "3"}, {3, "4", "5"}, {4, "5", "6"}, {1, "1", "1"}} {
		f, err := ev.Sample(check.n, math.Inf(1), nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Panes) != 2 {
			t.Fatalf("got %d panes", len(f.Panes))
		}
		for _, pane := range f.Panes {
			if pane.Missing || pane.Frame == nil || pane.Frame.ByID("counter") == nil {
				t.Fatal("missing pane", pane.ID)
			}
			want := check.left
			if pane.ID == "bubble" {
				want = check.right
			}
			if got := pane.Frame.ByID("counter").Text; got != want {
				t.Errorf("milestone %d / %s: got %s, want %s", check.n, pane.ID, got, want)
			}
		}
	}
}

func TestTransformReadouts(t *testing.T) {
	for _, name := range []string{"linear", "tangent"} {
		t.Run(name, func(t *testing.T) {
			p := sample(t, name)
			ev, err := NewEvaluator(p)
			if err != nil {
				t.Fatal(err)
			}
			show := func(ms float64, control string, v float64) *Frame {
				opt := store.O{}
				if control != "" {
					opt["interactions"] = []any{store.O{"type": "widget", "controlId": control, "value": v}}
				}
				f, err := ev.Sample(1, ms, opt)
				if err != nil || len(f.Issues) > 0 {
					t.Fatal(err, f.Issues)
				}
				return f
			}
			hidden := func(f *Frame, id string) bool { return f.ByID(id) == nil || f.ByID(id).Alpha < .001 }
			if name == "linear" {
				start := show(0, "", 0)
				middle := show(1800, "", 0)
				end := show(3600, "", 0)
				edited := show(3600, "a11", 1.2)
				if start.ByID("det").Text != "det A  =  1.00" || middle.ByID("a11Value").Text != "1.30" || end.ByID("a11Value").Text != "1.60" || edited.ByID("a11Value").Text != "1.20" || edited.ByID("e1").Text != "Ae₁  =  (1.20,  0.50)" {
					t.Fatal(start.ByID("det").Text, middle.ByID("a11Value").Text, end.ByID("a11Value").Text, edited.ByID("e1").Text)
				}
				if edited.ByID("column0").Alpha <= end.ByID("column0").Alpha || edited.ByID("column1").Alpha != end.ByID("column1").Alpha ||
					edited.ByID("uLabel").Box == end.ByID("uLabel").Box || edited.ByID("vLabel").Box != end.ByID("vLabel").Box || store.Digest(end.ByID("lattice").Geometry) == store.Digest(edited.ByID("lattice").Geometry) {
					t.Fatal("matrix edit was not synchronized")
				}
				if show(1800, "", 0).ByID("uLabel").Box != middle.ByID("uLabel").Box {
					t.Fatal("cannot seek")
				}
				return
			}
			mid := show(2400, "a", .8)
			end := show(4800, "a", .8)
			if mid.ByID("slope").Text != "2a + h  =  2.20" || mid.ByID("derivative").Text != "f′(a) = 2a  =  1.60" || hidden(mid, "Q") || hidden(mid, "secant") || !hidden(mid, "limit") {
				t.Fatal(mid.ByID("slope").Text, mid.ByID("derivative").Text)
			}
			if !hidden(end, "secant") || !hidden(end, "Q") || !hidden(end, "slope") || hidden(end, "limit") || hidden(end, "P") || hidden(end, "tangent") {
				t.Fatal("undefined secant at h=0")
			}
			if show(2400, "a", .8).ByID("Q").Box != mid.ByID("Q").Box {
				t.Fatal("re-seeking lost Q")
			}
		})
	}
}

func TestTermVisibility(t *testing.T) {
	p := sample(t, "rearrange")
	ev, err := NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 1, 2, 3, 2, 0} {
		f, err := ev.Sample(i, math.Inf(1), nil)
		if err != nil {
			t.Fatal(err)
		}
		for id, seen := range map[string]bool{"xFirst": true, "xSecond": true, "first": i == 1, "second": i == 1, "minusThree": i == 1, "twice": i == 2, "six": i == 2, "solution": i == 3, "answer": i == 3} {
			n := f.ByID(id)
			if (n != nil && n.Alpha > .9) != seen {
				t.Errorf("step %d term %s want visible=%v", i, id, seen)
			}
		}
	}
}

func TestShapePathPortsHitAndSeek(t *testing.T) {
	p := sample(t, "contours")
	ev, err := NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	var mid [2]float32
	for _, ms := range []int{-1, 0, 1800, 3600, 1800, 0} {
		index, clock := 1, float64(ms)
		if ms < 0 {
			index = 0
			clock = math.Inf(1)
		}
		f, err := ev.Sample(index, clock, nil)
		if err != nil {
			t.Fatal(err)
		}
		ring, curve, pen, label := f.ByID("ring"), f.ByID("curve"), f.ByID("pen"), f.ByID("pointLabel")
		if ring == nil || curve == nil || pen == nil || label == nil {
			t.Fatal(ms, "missing shape")
		}
		if ring.hitOutline(ring.Width*(.4+.21*float32(max(ms, 0))/3600), ring.Height/2, 0, true) || !ring.hitOutline(.2*ring.Width, .5*ring.Height, 0, true) && ms > 0 {
			t.Fatal(ms, "hole and fill hit regions", ring.Geometry)
		}
		verts := curve.Ports()
		end := verts[len(verts)-1]
		x, y := curve.Point(curve.Width*end[0], curve.Height*end[1])
		check := func(n *Node, dx, dy float32) {
			u, v := n.Point(n.Width/2, n.Height/2)
			if math.Hypot(float64(x+dx-u), float64(y+dy-v)) > .4 {
				t.Fatal(ms, n.ID, x, y, u, v, dx, dy)
			}
		}
		check(pen, 0, 0)
		check(label, 20, -36)
		switch ms {
		case -1, 0:
			if end[0] > .002 || end[1] < .79 {
				t.Fatal("premature stroke", ms, end)
			}
		case 1800:
			if end[0] < .2 || end[0] > .7 || mid[0] != 0 && mid != end {
				t.Fatal("unstable", mid, end)
			}
			mid = end
		case 3600:
			if end[0] < .99 || end[1] > .11 {
				t.Fatal(end)
			}
		}
	}
}

func TestSortingCardCrossings(t *testing.T) {
	d, err := store.NewExample("sort", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := NewCanvasEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, ms := range []float64{0, 72, 110, 160, 212, 240, 276, 355, 421, 480, 240, 0} {
		f, err := ev.Sample(2, ms, nil)
		if err != nil {
			t.Fatal(err)
		}
		a, b := f.ByID("item_A").Box, f.ByID("item_B").Box
		la, lb := f.ByID("identity_A").Box, f.ByID("identity_B").Box
		if la[0] != a[0] || lb[0] != b[0] || la[1]-a[1] != lb[1]-b[1] {
			t.Fatal("stable identity did not follow card", ms, a, la, b, lb)
		}
		if a[0] < b[0]+b[2] && b[0] < a[0]+a[2] && lb[1]+lb[3] > a[1] {
			t.Fatal("swap obscured a value or badge", ms, a, la, b, lb)
		}
	}
}
