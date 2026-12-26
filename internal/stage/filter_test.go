package stage

import (
	"bytes"
	"image"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func sampleFace(n *Node, transparent bool) *image.RGBA {
	d := &Delta{Frame: Frame{Width: 320, Height: 180, Background: "#ffffff", Nodes: []*Node{n}}}
	return NewRenderer().RenderMovie(d, 320, 180, transparent, nil)
}
func coloredBox() *Node {
	return &Node{ID: "rect", Kind: "shape", Width: 180, Height: 100, Alpha: 1, Style: store.O{"bg": "#ff0000", "radius": 0}, Box: [4]float32{70, 40, 180, 100}, Transform: [8]float32{1, 0, 0, 1, 70, 40}}
}
func TestBlurAndFeather(t *testing.T) {
	n := coloredBox()
	base := sampleFace(n, true)
	n.Motion = []store.O{{"kind": "blur", "raw": .5, "r": .5}}
	soft := sampleFace(n, true)
	outside, inside := soft.RGBAAt(68, 90), soft.RGBAAt(75, 90)
	if outside.A < 4 || outside.A > 142 || inside.A <= outside.A || int(outside.R)+2 < int(outside.A) || base.RGBAAt(68, 90).A > 1 {
		t.Fatalf("invalid premultiplied coverage %v %v %v", base.RGBAAt(68, 90), outside, inside)
	}
	n.Motion = []store.O{{"kind": "mask", "r": .5, "effect": "circle", "feather": 16}}
	masked := sampleFace(n, true)
	a, b, c := masked.RGBAAt(160, 90).A, masked.RGBAAt(201, 90).A, masked.RGBAAt(217, 90).A
	if a != 255 || b > 242 || b < 10 || c != 0 {
		t.Fatal("radial mask", a, b, c)
	}
	n.Motion[0]["invert"] = true
	inv := sampleFace(n, true)
	if inv.RGBAAt(160, 90).A != 0 || inv.RGBAAt(217, 90).A < 250 {
		t.Fatal("inverted mask")
	}
	n.Motion = nil
	n.Appearance = store.O{"mask": "hexagon", "feather": 8, "gradient": "#0000ff", "angle": 90}
	cut := sampleFace(n, true)
	if cut.RGBAAt(73, 42).A > 5 || cut.RGBAAt(122, 90).R < cut.RGBAAt(122, 90).B || cut.RGBAAt(201, 90).R >= cut.RGBAAt(201, 90).B {
		t.Fatal("appearance missing", cut.RGBAAt(73, 42), cut.RGBAAt(122, 90), cut.RGBAAt(201, 90))
	}
}
func TestStrokeAndFlow(t *testing.T) {
	n := coloredBox()
	n.Style["bg"] = "transparent"
	n.Motion = []store.O{{"kind": "trace", "r": .4, "amount": 6, "color": "#333333", "controlPoints": []any{store.O{"x": 10, "y": 30}, store.O{"x": 165, "y": 30}, store.O{"x": 165, "y": 80}}}}
	line := sampleFace(n, false)
	if line.RGBAAt(120, 70).R > 100 || line.RGBAAt(235, 105).R < 251 {
		t.Fatal("stroke not trimmed")
	}
	n.Motion[0]["reverse"] = true
	n.Motion[0]["r"] = .6
	if !bytes.Equal(line.Pix, sampleFace(n, false).Pix) {
		t.Fatal("reverse trace changed path")
	}
	n = &Node{ID: "edge", Kind: "edge", Alpha: 1, Draw: 1, Path: [7]float32{30, 40, 130, 220, 293, 42, 0}, Style: store.O{"strokeWidth": 4}, Motion: []store.O{{"kind": "flow", "dash": 9, "rate": .8, "r": 0}}}
	zero := sampleFace(n, false)
	n.Motion[0]["r"] = .1
	move := sampleFace(n, false)
	if bytes.Equal(zero.Pix, move.Pix) {
		t.Fatal("no change in flow phase")
	}
	n.Motion = nil
	if bytes.Equal(sampleFace(n, false).Pix, zero.Pix) {
		t.Fatal("lost dashes")
	}
}
