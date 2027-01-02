package webplayer

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func animatedPage(dx float64) (store.State, store.Step) {
	a := store.State{Camera: Object{"x": 640, "y": 360, "zoom": 1, "roll": 0, "tiltX": 0, "tiltY": 0, "perspective": 1200}, Elements: map[string]Object{}}
	step := store.Step{Duration: 1300}
	for i := 0; i < 128; i++ {
		id := fmt.Sprintf("p%d", i)
		x := dx + float64(i)*3.51
		a.Order = append(a.Order, id)
		if i == 5 {
			a.Elements[id] = Object{"id": id, "type": "text", "x": x, "y": 60., "w": 54., "h": 24., "content": "Label"}
			continue
		}
		a.Elements[id] = Object{"id": id, "type": "shape", "shape": "rect", "x": x, "y": 12., "w": 11.5, "h": 40.25, "rotateZ": 36.2, "style": Object{"bg": "#d2d9ef", "radius": 2.}}
		step.Tracks = append(step.Tracks, &store.Track{ID: id, Action: "update", Start: 0, End: 1100, Patch: Object{"x": x + 100.5, "opacity": .65}, Anim: Object{"type": "morph", "ease": "linear"}})
	}
	return a, step
}
func retainedPlan(mode string) *store.Plan {
	a, x := animatedPage(0)
	b, y := animatedPage(25)
	t := store.Step{Duration: 320, Transition: &store.Transition{Type: mode, Base: b}}
	p := &store.Plan{Base: a, Steps: []store.Step{x, t, y}, Doc: Object{"meta": Object{}, "steps": []any{Object{"id": "one"}, Object{"id": "page"}, Object{"id": "two"}}}}
	p.Stops = []store.Stop{{SceneID: "a", Background: "#123"}, {SceneID: "a", Background: "#123"}, {SceneID: "b", Background: "#456"}, {SceneID: "b", Background: "#456"}}
	return p
}
func TestRetainedPaintOrderAndClock(t *testing.T) {
	for _, mode := range []string{"fade", "slide", "pushIn", "pullOut", "cover"} {
		t.Run(mode, func(t *testing.T) {
			p := retainedPlan(mode)
			s, ref := New(p), New(p)
			var base uint32
			buf := make([]byte, 0, 32<<10)
			for _, t0 := range []struct {
				i  int
				ms float64
			}{{1, 400}, {1, 1170}, {1, 90}, {2, 190}, {2, 310}, {2, 21}, {2, 320}, {3, 57}, {2, 251}} {
				r := Request{Index: t0.i, MS: t0.ms}
				want := render(t, ref, r)
				r.Retain, r.Sheet, r.Scratch = true, base, buf
				got := render(t, s, r)
				if got.Sheet == nil || got.Sheet.Count+len(got.Nodes) != len(want.Nodes) || len(got.Nodes) == 0 {
					t.Fatalf("missed retained frame %v: %d DOM, expected %d", t0, len(got.Nodes), len(want.Nodes))
				}
				if (got.Sheet.ID != base) != (len(got.Sheet.Faces) > 0) {
					t.Fatal("unacknowledged definition table")
				}
				base = got.Sheet.ID
				if got.Background != want.Background {
					t.Fatal("background", t0, got.Background, want.Background)
				}
				b := got.AppendBuffers(buf)
				if len(b) == 0 || len(b) != 60*got.Sheet.Count || &b[0] != &buf[:cap(buf)][0] {
					t.Fatal("scratch reuse or shape stride", len(b))
				}
				for i := 0; i < len(b); i += 60 {
					word := func(j int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i+4*j:]))) }
					j := int(word(1))
					n := want.Nodes[j]
					if n.ID == "p5" || math.Abs(n.Alpha-word(2)) > 1e-6 {
						t.Fatal("alpha/order", t0, j, n.ID, n.Alpha, word(2))
					}
					for k, v := range n.Transform[:6] {
						if math.Abs(v-word(3+k)) > 1e-4 {
							t.Fatalf("at %v: %s[%d] want %.6g got %.6g", t0, n.ID, k, v, word(3+k))
						}
					}
				}
			}
			x := engine.InitExplore(p, 1)
			store.Obj(x["local"])["viewport"] = Object{"zoom": 1.5}
			if s.sampleSheet(Request{Index: 1, Options: Object{"explore": x}}) != nil {
				t.Fatal("ignored live zoom")
			}
			if s.sampleSheet(Request{Index: 1, Options: Object{"edit": Object{}}}) != nil {
				t.Fatal("editing requires the full frame")
			}
			if got := render(t, s, Request{Index: 1, MS: 411, Stream: true}); got.Patch != nil || got.Sheet != nil || len(got.Nodes) != 128 {
				t.Fatal("did not restore ordinary DOM")
			}
		})
	}
}
func TestRetainedUnsupportedPaint(t *testing.T) {
	for _, apply := range []func(Object){func(o Object) { o["content"] = "Keep me" }, func(o Object) { o["x-alt"] = "Description" }, func(o Object) { o["style"] = Object{"shadow": true} }} {
		p := retainedPlan("fade")
		apply(p.Base.Elements["p1"])
		if render(t, New(p), Request{Retain: true, Index: 1}).Sheet != nil {
			t.Fatal("unsupported draw skipped fallback")
		}
	}
}

func TestPreparedSheetIsBoundToAcknowledgedStep(t *testing.T) {
	s := New(retainedPlan("fade"))
	r := Request{Index: 1, MS: 1300, Retain: true}
	r.Sheet = render(t, s, r).Sheet.ID
	prepare := func(index int, id uint32, want bool) {
		t.Helper()
		if ok, err := s.Call("prepare", Request{Index: index, Sheet: id}); err != nil || ok != want {
			t.Fatalf("idle signal %v, want %v, error %v", ok, want, err)
		}
	}
	prepare(1, r.Sheet+1, false)
	prepare(3, r.Sheet, false)
	if s.prelude[0].id != 0 {
		t.Fatal("stale acknowledgement")
	}
	prepare(1, r.Sheet, true)
	cut, next := s.prelude[0].id, s.prelude[1].id
	if cut == 0 || next == 0 || cut == next || s.sheet.id != r.Sheet {
		t.Fatal("missed warm-up or touched live clock")
	}
	prepare(1, r.Sheet, false)
	if cut != s.prelude[0].id || next != s.prelude[1].id {
		t.Fatal("repeated warm-up")
	}
	r.Index, r.MS = 2, 160
	if got := render(t, s, r); got.Sheet.ID != cut || got.Sheet.Faces == nil {
		t.Fatal("unused transition")
	}
	r.Sheet, r.Index, r.MS = cut, 3, 123
	if got := render(t, s, r); got.Sheet.ID != next || got.Sheet.Faces == nil {
		t.Fatal("unused successor")
	}
	r.Index = 1
	got := render(t, s, r)
	if got.Sheet.ID == cut || got.Sheet.ID == next || s.prelude[0].id != 0 || s.prelude[1].id != 0 {
		t.Fatal("stale prepared sheets survived seek")
	}
}

func TestRetainedLabelAcknowledgement(t *testing.T) {
	p := retainedPlan("fade")
	s := New(p)
	r := Request{Stream: true, Index: 1, MS: 10, Retain: true}
	a := render(t, s, r)
	if a.Sheet == nil || len(a.Nodes) != 1 || a.Sequence == 0 {
		t.Fatal("missing DOM keyframe")
	}
	r.Base, r.Sheet, r.MS = a.Sequence, a.Sheet.ID, 314
	b := render(t, s, r)
	if b.Patch == nil || len(b.Nodes) != 0 || len(b.Patch.Values) != 0 || b.Sequence == r.Base {
		t.Fatal("resent a stationary label")
	}
	c := render(t, s, r)
	if c.Patch != nil || len(c.Nodes) != 1 || c.Sequence == b.Sequence {
		t.Fatal("accepted stale receipt")
	}
	r.Base = c.Sequence
	render(t, s, Request{Index: 3, Stream: true})
	if d := render(t, s, r); d.Patch != nil || len(d.Nodes) != 1 {
		t.Fatal("base from another display")
	}
}

func TestVideoPosterTransitionKeepsMediaAndWarmsFromDOM(t *testing.T) {
	p := retainedPlan("fade")
	n := p.Base.Elements["p5"]
	n["x-kind"] = "image"
	n["x-assetId"] = "poster"
	n["x-alt"] = "Video introduction"
	n["x-data"] = Object{"videoAssetId": "movie", "playback": Object{"muted": true, "volume": .5}}
	s := New(p)
	warm := func(want bool) {
		t.Helper()
		if ok, e := s.Call("prepare", Request{Index: 1}); e != nil || ok != want {
			t.Fatalf("DOM idle signal %v, want %v, error %v", ok, want, e)
		}
	}
	warm(false)
	if s.prelude[0].id != 0 {
		t.Fatal("unsolicited warmup")
	}
	r := Request{Index: 1, MS: 1300, Options: Object{"interactive": true}, Retain: true, Stream: true}
	if got := render(t, s, r); got.Sheet != nil {
		t.Fatal("expected DOM source")
	}
	warm(false)
	if s.prelude[0].id != 0 {
		t.Fatal("streaming DOM frame armed warmup")
	}
	r.Stream = false
	render(t, s, r)
	warm(true)
	warm(false)
	id := s.prelude[0].id
	if id == 0 || s.prelude[0].program == nil || s.prelude[1].program == nil {
		t.Fatal("missing prepared sequence")
	}
	for _, ms := range []float64{180, 296, 25} {
		r.Index, r.MS = 2, ms
		active := render(t, s, r)
		if active.Sheet == nil || active.Sheet.ID != id {
			t.Fatal("poster forced a full transition")
		}
		original := render(t, New(p), Request{Index: r.Index, MS: ms})
		matched := false
		for _, media := range active.Nodes {
			el := active.State.Elements[media.ID]
			if el["x-assetId"] != "poster" {
				continue
			}
			matched = true
			if el["x-alt"] != n["x-alt"] || store.Digest(el["x-data"]) != store.Digest(n["x-data"]) {
				t.Fatal("missing click/clip options")
			}
			standard := original.Nodes[media.Z]
			if standard.ID != media.ID || math.Abs(standard.Alpha-media.Alpha) > 1e-5 {
				t.Fatal("different order or opacity")
			}
		}
		if !matched {
			t.Fatal("missing DOM poster")
		}
	}
	warm(false)
	if s.prelude[0].id != 0 {
		t.Fatal("last media page warmed after a seek")
	}
	// Unrecognized live image metadata cannot be frozen into a static poster.
	store.Obj(n["x-data"])["other"] = true
	if got := render(t, New(p), Request{Index: 2, MS: 225, Retain: true}); got.Sheet != nil {
		t.Fatal("unknown image playback accepted")
	}
}

func TestPlaybackPalettePreservesCSSAndTransferBoundaries(t *testing.T) {
	colors := make([]string, 48)
	for i := range colors {
		colors[i] = fmt.Sprintf("#%02x007f%02x", i, 255-i)
	}
	for _, last := range []string{"#00000000", "#ff8800fe", "transparent", "#FF8800FE", "#fed", "invalid!!"} {
		colors[len(colors)-1] = last
		raw := make([]byte, 60, 320)
		raw[3] = 99
		s := &Sheet{Colors: colors, data: raw}
		p := Packet{Sheet: s}
		b := p.AppendBuffers(nil)
		if &b[0] != &raw[0] || b[3] != 99 {
			t.Fatal("lost shape data")
		}
		if last != "#00000000" && last != "#ff8800fe" {
			if len(b) != len(raw) || s.RGBA != 0 || len(s.Colors) != len(colors) || s.Colors[len(colors)-1] != last {
				t.Fatal("CSS fallback", last)
			}
			continue
		}
		if s.RGBA != len(colors) || len(s.Colors) != 0 || len(b) != 60+4*s.RGBA {
			t.Fatal("palette size", len(b), s)
		}
		for i, want := range colors {
			if got := fmt.Sprintf("#%08x", binary.BigEndian.Uint32(b[60+4*i:])); got != want {
				t.Fatal(i, want, got)
			}
		}
	}
}
