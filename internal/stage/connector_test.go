package stage

import (
	"bytes"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestConnectorLabelStacking(t *testing.T) {
	type obj = store.O
	dot := obj{"id": "dot", "type": "shape", "shape": "ellipse", "x": 100., "y": 317., "w": 20., "h": 20.}
	tag := obj{"id": "tag", "type": "shape", "shape": "rect", "x": 210., "y": 200., "w": 144., "h": 50., "text": "Label", "style": obj{"bg": "#ffce69", "color": "#141627", "fontSize": 22.}}
	edge := obj{"id": "lead", "type": "edge", "from": "dot", "to": "tag", "style": obj{"color": "#ffce69", "strokeWidth": 4.}, "curve": 8.}
	frame := func(elements ...any) *Frame {
		t.Helper()
		doc := store.NewPresentation()
		store.Obj(store.Find(doc, "scenes", "s1")["base"])["elements"] = elements
		raw, err := store.Compile(doc)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := raw.Playback(false)
		if err != nil {
			t.Fatal(err)
		}
		ev, err := NewEvaluator(plan)
		if err != nil {
			t.Fatal(err)
		}
		f, err := ev.Sample(0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	t.Run("stacking flags alone do not create center anchors", func(t *testing.T) {
		auto := frame(dot, tag, edge).ByID("lead")
		for _, behind := range []bool{false, true} {
			f := frame(dot, tag, store.With(edge, obj{"anchor": obj{"behind": behind}}))
			line := f.ByID("lead")
			if line.Path != auto.Path || line.Path[4] > 210 && line.Path[4] < 354 && line.Path[5] > 200 && line.Path[5] < 250 {
				t.Fatalf("behind=%t: connector penetrated the label or changed path: %v vs %v", behind, line.Path, auto.Path)
			}
			if (line.Z < f.ByID("dot").Z) != behind {
				t.Fatal("wrong background layer", line.Z)
			}
		}
	})
	t.Run("explicit center anchor respects the label layer", func(t *testing.T) {
		fixed := store.With(edge, obj{"anchor": obj{"from": obj{"u": .5, "v": .5}, "to": obj{"u": .5, "v": .5}}})
		back, top := frame(dot, tag, fixed), frame(dot, fixed, tag)
		for _, f := range []*Frame{back, top} {
			n := f.ByID("lead")
			if n.Path[4] != 282 || n.Path[5] != 225 {
				t.Fatal("lost explicit center", n.Path)
			}
		}
		if top.ByID("lead").Z >= top.ByID("tag").Z || back.ByID("lead").Z <= back.ByID("tag").Z {
			t.Fatal("connector ignored the authored layer order")
		}
		if hit := top.Hit(282, 225, 0, nil); hit.ID() != "tag" {
			t.Fatalf("hit %s behind the top label", hit.ID())
		}
		// Compare the full label to a control drawn without a connector.
		// This checks the actual painted glyphs as well as the hit test.
		r := NewRenderer()
		defer r.Release()
		crop := func(f *Frame) []byte {
			img := r.Render(&Delta{Frame: *f}, 1280, 720)
			var out []byte
			for y := 206; y < 244; y++ {
				out = append(out, img.Pix[img.PixOffset(230, y):img.PixOffset(334, y)]...)
			}
			return out
		}
		if !bytes.Equal(crop(top), crop(frame(dot, tag))) {
			t.Fatal("connector altered the foreground label")
		}
	})
}
