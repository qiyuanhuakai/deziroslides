package webplayer

import (
	"bytes"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/playwire"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestProjectionSurvivesMountAndSpeakerHandoff(t *testing.T) {
	keys := make([]any, 42)
	for i := range keys {
		p := make([]any, 96)
		for j := range p {
			p[j] = store.O{"x": float64(i) / 42, "y": float64(j) / 100}
		}
		keys[i] = store.O{"t": float64(i) / 41, "points": p, "keepStart": true}
	}
	step := store.Step{Duration: 1000, Motion: []store.MotionTrack{{Spec: store.O{"kind": "shapePath", "shapeKeys": keys}, End: 1000}}}
	sub := &store.Plan{Doc: store.O{"meta": store.O{}}, Steps: []store.Step{step, {Duration: 1000, Span: []store.Step{step}}}}
	root := &store.Plan{Doc: store.O{"meta": store.O{"x-subplans": store.O{"sub": sub}}}, Steps: []store.Step{step, step, step, step, step}}
	orig := encode(t, root)
	q := playwire.Project(root)
	if len(q.Series) == 0 || !bytes.Equal(orig, encode(t, root)) {
		t.Fatal("lossy projection")
	}
	raw := playwire.Join(encode(t, q.Plan), q.Series)
	for _, b := range [][]byte{raw, encode(t, q)} {
		plan, err := Decode(b)
		if err != nil || !bytes.Equal(orig, encode(t, plan)) {
			t.Fatal("bad reconstruction", err)
		}
	}
	for _, b := range [][]byte{raw[:4], raw[:len(raw)-1], append(bytes.Clone(raw), 0), playwire.Join(encode(t, q), q.Series), encode(t, q.Plan)} {
		if _, err := Decode(b); err == nil {
			t.Fatal("accepted bad packet")
		}
	}
}

func TestDecodedContourStorageOnAllPages(t *testing.T) {
	points := []any{store.O{"x": 0.0, "y": .1234567}, store.O{"x": .375, "y": 1.0}}
	makeShape := func(rows []any) store.O { return store.O{"x-appearance": store.O{"geometry": store.O{"points": rows}}} }
	base := store.State{Elements: map[string]store.O{"a": makeShape(points), "handles": makeShape([]any{points[0], store.O{"x": 1.0, "y": .5, "z": 1.0}})}, Order: []string{"a", "handles"}}
	jump := store.Step{Transition: &store.Transition{Type: "cut", Base: base}}
	sub := &store.Plan{Doc: store.O{"meta": store.O{}}, Base: base, Steps: []store.Step{jump}}
	doc := &store.Plan{Doc: store.O{"meta": store.O{"x-subplans": store.O{"p": sub}}}, Base: base, Steps: []store.Step{jump, {Span: []store.Step{jump}}}}
	raw := encode(t, doc)
	q, err := Decode(raw)
	if err != nil || !bytes.Equal(raw, encode(t, q)) {
		t.Fatal("decoded shape changed", err)
	}
	child := q.Doc["meta"].(store.O)["x-subplans"].(store.O)["p"].(*store.Plan)
	for i, b := range []store.State{q.Base, q.Steps[0].Transition.Base, q.Steps[1].Span[0].Transition.Base, child.Base, child.Steps[0].Transition.Base} {
		points := func(id string) any { return b.Elements[id]["x-appearance"].(store.O)["geometry"].(store.O)["points"] }
		if _, ok := points("a").(*trajectory.Path); !ok {
			t.Errorf("base %d kept individual maps", i)
		}
		if _, ok := points("handles").([]any); !ok {
			t.Errorf("base %d lost extended geometry", i)
		}
	}
}
