package stage

import (
	"bytes"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestLayerVersions(t *testing.T) {
	fresh := func() poseItem {
		return poseItem{base: Node{ID: "X", Source: "s/X", Kind: "shape", Shape: "rect", Text: "A", Width: 96, Height: 40}}
	}
	it := fresh()
	it.channels = []poseChannel{{key: "opacity"}, {key: "position"}}
	it.edits = []poseEdit{{keys: poseAngle | poseZ | poseAlpha | poseScale}}
	it.bindFace()
	if it.base.faceID == nil {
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
		func(p *poseItem) { p.base.Kind = "image" },
		func(p *poseItem) { p.base.TimeFields = true },
		func(p *poseItem) { p.base.EditingSource = true },
		func(p *poseItem) { p.base.Motion = []store.O{{"kind": "match"}} },
	} {
		x := fresh()
		modify(&x)
		x.bindFace()
		if x.base.faceID != nil {
			t.Fatalf("reused changing face %+v", x)
		}
	}
	a, b := it.base, fresh().base
	b.bindFace()
	if a.faceID == b.faceID || b.faceID == nil {
		t.Fatal("same ID across binds must not imply equal content")
	}
	r := NewRenderer()
	defer r.Release()
	r.frameID = 1
	first, hit := r.canvas("same", 48, 22, a.faceID)
	if hit {
		t.Fatal("cold hit")
	}
	if s, hit := r.canvas("same", 48, 22, a.faceID); s != first || !hit || r.used != 2*48*22 {
		t.Fatal("layer not retained or not budgeted")
	}
	if second, hit := r.canvas("same", 48, 22, b.faceID); hit || first == second {
		t.Fatal("aliased revisions")
	}
	r.frameID++
	if _, hit := r.canvas("same", 49, 22, b.faceID); hit {
		t.Fatal("aliased sizes")
	}
	r.frameID++
	if _, hit := r.canvas("same", 49, 22, nil); hit {
		t.Fatal("unknown content")
	}
	r.frameID++
	if _, hit := r.canvas("same", 49, 22, b.faceID); hit {
		t.Fatal("reused overwritten pixels")
	}
}

func TestLayerOpacityAndReverse(t *testing.T) {
	ref, r := NewRenderer(), NewRenderer()
	defer r.Release()
	defer ref.Release()
	d := &Delta{Frame: Frame{Width: 174, Height: 94, Background: "#152136"}}
	for i, label := range []string{"A", "B"} {
		n := &Node{Kind: "shape", ID: label, Source: "s/" + label, Text: label, Shape: "rect", Style: store.O{"color": "#c8eeff", "bg": "#c65317", "border": "#76f4bb", "borderWidth": 3., "fontSize": 18.}, Width: 92, Height: 55, Transform: [8]float32{1, 0, 0, 1, 4 + float32(54*i), 5 + float32(i*22)}}
		n.bindFace()
		d.Nodes = append(d.Nodes, n)
	}
	for i, a := range []float32{.22, .94, 1, .65, .32, .66, .11, .99, .87, .65} {
		for j, n := range d.Nodes {
			n.Transform[4] += 1
			n.Alpha = a
			if i == 5 && j == 0 {
				n.Text = "C"
				n.Style = store.O{"color": "#ffffff", "bg": "#2617c6", "border": "#76f4bb", "borderWidth": 3., "fontSize": 18.}
				n.bindFace()
			}
		}
		copyD := *d
		copyD.Nodes = nil
		for _, n := range d.Nodes {
			m := *n
			m.faceID = nil
			copyD.Nodes = append(copyD.Nodes, &m)
		}
		got := r.Render(d, 348, 188)
		want := ref.Render(&copyD, 348, 188)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("wrong color, position or opacity at frame %d", i)
		}
	}
}

func TestPlaybackLayerIdentity(t *testing.T) {
	plan := densePlaybackPlan(t, minPoseTracks)
	plan.Steps[0].Tracks[17].Patch = store.O{"opacity": .4, "x": 208.}
	sample := func() *faceVersion {
		e, err := NewPlaybackEvaluator(plan)
		if err != nil {
			t.Fatal(err)
		}
		var prev *Delta
		var slots [2]PlaybackBuffer
		var stamp *faceVersion
		for i, ms := range []float64{227, 635, 1107, 635, 227} {
			d, err := e.SamplePlayback(1, ms, nil, prev, &slots[i%2])
			if err != nil {
				t.Fatal(err)
			}
			var found bool
			for _, n := range d.Nodes {
				switch n.ID {
				case "moving17":
					if n.faceID == nil || stamp != nil && stamp != n.faceID {
						t.Fatal("opacity and translation should keep the local drawing")
					}
					found = true
					stamp = n.faceID
				case "moving27":
					if n.faceID != nil {
						t.Fatal("keyed content and width require a fresh drawing")
					}
				}
			}
			if !found {
				t.Fatal("missing node")
			}
			prev = d
		}
		return stamp
	}
	id := sample()
	plan.Base.Elements["moving17"]["content"] = "edited"
	if next := sample(); next == id {
		t.Fatal("an edited plan reused a previous recording")
	}
}
