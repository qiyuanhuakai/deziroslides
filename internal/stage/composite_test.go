package stage

import (
	"bytes"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func layerFixture() *Frame {
	makeShape := func(id string, x float32) *Node {
		return &Node{ID: id, Kind: "shape", Type: "shape", Shape: "rect", Alpha: 1, Width: 30, Height: 20, Transform: [8]float32{1, 0, 0, 1, x, 28}, Box: [4]float32{x, 28, 30, 20}, Style: store.O{"bg": "#FFFFFF", "radius": 0.}}
	}
	return &Frame{Scene: "a", Width: 156, Height: 96, Background: "#000000", Nodes: []*Node{makeShape("one", 30), makeShape("two", 94), makeShape("other", 152)}, Composites: []store.O{{"id": "halo", "targets": []any{"one", "two"}, "effects": []any{store.O{"kind": "glow", "color": "#00FFFF", "radius": 4., "strength": 3.}, store.O{"kind": "mask", "scope": "effect", "region": store.O{"x": -.2, "y": -1., "w": .7, "h": 3.}}}}}}
}
func checkCompositeGlow(t *testing.T, img *image.RGBA) {
	t.Helper()
	if img.RGBAAt(45, 35).R < 248 || img.RGBAAt(107, 35).R < 248 || img.RGBAAt(43, 25).G < 30 || img.RGBAAt(108, 25).G > 8 {
		t.Fatalf("expected two crisp originals, only the first with a halo: %v %v %v %v", img.RGBAAt(45, 35), img.RGBAAt(107, 35), img.RGBAAt(43, 25), img.RGBAAt(108, 25))
	}
}
func TestCompositeScopeAndInvalidation(t *testing.T) {
	f := layerFixture()
	r := NewRenderer()
	defer r.Release()
	render := func() *image.RGBA { return r.Render(&Delta{Frame: *f}, 156, 96) }
	first := render()
	checkCompositeGlow(t, first)
	f.Nodes[2].Style["bg"] = "#3356FF"
	checkCompositeGlow(t, render())
	if r.FilterStats().Reused != 1 {
		t.Fatal("unrelated dependency", r.FilterStats())
	}
	f.Nodes[0].Style["bg"] = "#12FFEE"
	if after := render(); after.RGBAAt(45, 35).R > 50 || bytes.Equal(after.Pix, first.Pix) {
		t.Fatal("stale target")
	}
	f.Nodes[0].Style["bg"] = "#FFFFFF"
	checkCompositeGlow(t, render())
	split := f.CompositeRuns()
	if len(split) != 1 || len(split[0].Members()) != 2 {
		t.Fatal(split)
	}
	crop := r.RenderComposite(split[0], 156, 96, 1, 0, 0)
	checkCompositeGlow(t, crop)
	if crop.RGBAAt(153, 41).A != 0 {
		t.Fatal("leaked an unrelated object")
	}
	f.Nodes[2], f.Nodes[1] = f.Nodes[1], f.Nodes[2]
	if len(f.CompositeRuns()) != 2 {
		t.Fatal("crossed unrelated object")
	}
}
func TestCompositeShaderPasses(t *testing.T) {
	// Execute the shipped shader through MyGo's software shader interpreter,
	// including its render-to-texture paths on CI without a GPU or window.
	layerProgram()
	f := layerFixture()
	r := NewRenderer()
	defer r.Release()
	render := func() *image.RGBA {
		run := f.CompositeRuns()[0]
		b := run.area(1)
		return ui.RenderDraw(156, 96, 1, func(p *ui.Painter, rect ui.Rect) {
			p.Fill(rect, colorOf("#000000", "", 1), 0)
			bmp := r.gpuComposite(p, b, run, func(cp *ui.Painter) {
				mat := b.transform()
				cp.Transform(mat, func() { part := *f; part.Nodes = run.Members(); r.paintNodes(cp, &part, 1, nil, mat) })
			})
			p.ImageRegion(bmp, ui.Rect{W: float32(b.w), H: float32(b.h)}, b.region, ui.ImageOptions{})
		})
	}
	checkCompositeGlow(t, render())
	f.Composites[0]["effects"] = []any{store.O{"kind": "texture", "pattern": "checks", "color": "#000000", "opacity": .75}, store.O{"kind": "motionBlur", "dx": -12., "dy": 0., "samples": 4.}, store.O{"kind": "blend", "mode": "normal", "opacity": .8}}
	img := render()
	if img.RGBAAt(24, 36).R == 0 || img.RGBAAt(42, 36).A == 0 {
		t.Fatal("missing motion coverage")
	}
}

func TestCompositeBackdropsUseOnePassPerRun(t *testing.T) {
	f := layerFixture()
	base := f.Nodes[0]
	base.Style["bg"] = "#4080C0"
	base.TimeFields = true // A dynamic dependency must not be read from a stale cache.
	f.Nodes = []*Node{base}
	f.Composites = []store.O{{"id": "base", "targets": []any{base.ID}, "effects": []any{store.O{"kind": "blur", "radius": 0.}}}}
	for i := range 10 {
		n := *base
		n.TimeFields = false
		n.ID = string(rune('a' + i))
		n.Style = store.O{"bg": "#FFFFFF", "radius": 0.}
		f.Nodes = append(f.Nodes, &n)
		f.Composites = append(f.Composites, store.O{"id": "blend-" + n.ID, "targets": []any{n.ID}, "effects": []any{store.O{"kind": "blend", "mode": "multiply"}}})
	}
	r := NewRenderer()
	defer r.Release()
	for _, red := range []byte{0x40, 0xC0} {
		if red == 0xC0 {
			base.Style["bg"] = "#C08040"
		}
		img := r.Render(&Delta{Frame: *f}, 156, 96)
		if s := r.FilterStats(); s.Draws != len(f.Nodes) || s.Skipped != 0 || s.Reused != 0 {
			t.Fatal("repeated or stale backdrop", s)
		}
		if x := img.RGBAAt(45, 35); x.R != red {
			t.Fatal("blend backdrop", x)
		}
		layers := f.CompositeRuns()
		crop := r.RenderComposite(layers[len(layers)-1], 156, 96, 1, 0, 0)
		if x := crop.RGBAAt(45, 35); x.R != red {
			t.Fatal("office backdrop", x)
		}
	}
}
