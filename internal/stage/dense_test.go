package stage

import (
	"bytes"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestDenseShapesKeepGeometryAndPicking(t *testing.T) {
	p := sample(t, "vortex")
	e, err := NewCanvasEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := e.Sample(1, 1825, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	defer r.Release()
	d := &Delta{Frame: *f}
	first := f.ByID("gen8_velocity_n0")
	if first == nil {
		t.Fatal("missing vector")
	}
	x, y := first.Point(first.Width/2, first.Height/2)
	hit := f.Hit(x, y, 0, nil)
	if hit.Node == nil || hit.Node.ID != first.ID {
		t.Fatal("sampling hid a member", hit)
	}
	img := r.Render(d, 1280, 720)
	b := r.BatchStats()
	if b.Objects < 164 || b.Draws >= 8 {
		t.Fatal(b, first.Kind, first.Shape, first.Style, first.Appearance, first.Alpha, first.Transform, first.Geometry)
	}
	if !bytes.Equal(img.Pix, r.Render(d, 1280, 720).Pix) || r.BatchStats().Reused == 0 {
		t.Fatal("did not reuse static geometry")
	}
	d.Highlights = []store.O{{"sceneId": "different"}}
	reference := r.Render(d, 1280, 720)
	// Transforming contours before tessellation changes antialiasing
	// coverage at edges. No full arrow may disappear. Compare the center
	// and the summed RGB difference on just the 470 by 470 plot.
	sum := 0
	for i, v := range reference.Pix {
		d := int(v) - int(img.Pix[i])
		sum += max(d, -d)
		if d > 48 || d < -48 {
			t.Fatalf("coverage mismatch at channel %d: %d", i, d)
		}
	}
	if sum > 470*470*3 {
		t.Fatalf("mean error over one level per channel (%d)", sum)
	}
	for _, node := range f.Nodes {
		if node.Shape != "blockArrow" {
			continue
		}
		x, y := node.Point(.5*node.Width, .5*node.Height)
		a, b := reference.RGBAAt(int(x), int(y)), img.RGBAAt(int(x), int(y))
		if a.B > 120 && b.B < 90 {
			t.Fatal("lost vector", node.ID)
		}
	}
	fresh := r.BatchStats()
	if fresh.Objects != 0 {
		t.Fatal("highlight reference was batched")
	}
	d.Highlights = nil
	first.Transform[4] += 6
	changed := r.Render(d, 1280, 720)
	freshRenderer := NewRenderer()
	defer freshRenderer.Release()
	if bytes.Equal(img.Pix, changed.Pix) || !bytes.Equal(changed.Pix, freshRenderer.Render(d, 1280, 720).Pix) {
		t.Fatal("stale shape batch")
	}
	first.Alpha = .5
	r.Render(d, 1280, 720)
	if r.BatchStats().Objects == 196 {
		t.Fatal("included a translucent face")
	}
}
