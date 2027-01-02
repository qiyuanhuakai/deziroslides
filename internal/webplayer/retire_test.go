package webplayer

import (
	"bytes"
	"encoding/json"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"testing"
)

func TestStreamingFramesDoNotReviseEarlierPackets(t *testing.T) {
	s := New(retainedPlan("fade"))
	defer s.Close()
	var first *Packet
	var original []byte
	var base uint32
	for _, ms := range []float64{1, 440, 900, 400, 700, 1} {
		v, e := s.Call("frame", Request{Index: 1, MS: ms, Stream: true, Base: base})
		if e != nil {
			t.Fatal(e)
		}
		p := v.(*Packet)
		if first == nil {
			first = p
			original, e = json.Marshal(p)
			if e != nil {
				t.Fatal(e)
			}
		} else {
			if p.Patch == nil {
				t.Fatal("lost incremental base")
			}
			now, err := json.Marshal(first)
			if err != nil || !bytes.Equal(now, original) {
				t.Fatal("earlier snapshot changed", ms, err)
			}
		}
		base = p.Sequence
	}
	f := &engine.Surface{Nodes: []engine.PaintNode{{Text: "42", Projected: &engine.Projection{}, Object: Object{"content": "counter"}}}}
	n := paintNode(&f.Nodes[0])
	s.deck.RetirePaint(f)
	if n.Text == nil || *n.Text != "42" {
		t.Fatal("retained reference into borrowed list")
	}
}
