package pose

import "testing"

func TestLocalFaceStability(t *testing.T) {
	fresh := func() poseItem {
		return poseItem{base: Node{ID: "X", Source: "s/X", Kind: "shape", Shape: "rect", Text: "A", Width: 96, Height: 40}}
	}
	it := fresh()
	it.channels = []poseChannel{{key: "opacity"}, {key: "position"}}
	it.edits = []poseEdit{{keys: poseAngle | poseZ | poseAlpha | poseScale}}

	if !it.stableFace() {
		t.Fatal("movement invalidated the drawing")
	}
	for _, modify := range []func(*poseItem){
		func(p *poseItem) { p.edits = []poseEdit{{keys: poseText}} },
		func(p *poseItem) { p.edits = []poseEdit{{keys: poseW}} },
		func(p *poseItem) { p.edits = []poseEdit{{colors: &poseColors{}}} },
		func(p *poseItem) { p.channels = []poseChannel{{key: "style.bg"}} },
		func(p *poseItem) { p.channels = []poseChannel{{key: "h"}} },
		func(p *poseItem) { p.channels = []poseChannel{{}} },
		func(p *poseItem) { p.effect = &poseCue{} },
	} {
		x := fresh()
		modify(&x)
		if x.stableFace() {
			t.Fatal("reused a changing face")
		}
	}
}
