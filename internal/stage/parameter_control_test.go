package stage

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
)

func TestLiveEmitterParameter(t *testing.T) {
	doc, err := store.NewExample("waves", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	hash := store.Digest(doc)
	p, err := store.Compile(doc)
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
		info := store.Obj(store.Obj(store.Obj(plan.Doc["meta"])["x-scenes"])["scene"])
		controls := store.List(info["controls"])
		if len(controls) != 3 || len(store.List(info["variables"])) != 3 || len(store.List(info["motionControls"])) != 36 {
			t.Fatal(public, len(controls), len(store.List(info["variables"])), len(store.List(info["motionControls"])))
		}
		runner, err := NewCanvasEvaluator(plan)
		if err != nil {
			t.Fatal(err)
		}
		get := func(option store.O) store.O {
			f, err := runner.Sample(1, 2400, option)
			if err != nil {
				t.Fatal(err)
			}
			n := f.ByID("ribbon05")
			if n == nil || len(n.Motion) != 1 {
				t.Fatalf("public %t: missing emitter, frame %v, controls %v", public, f.Step, len(f.Controls))
			}
			return n.Motion[0]
		}
		before := get(nil)
		after := get(store.O{"interactions": []any{store.O{"type": "widget", "controlId": store.Obj(controls[1])["id"], "value": 2.7}}})
		if before["rate"] != 1.4 || after["rate"] != 2.7 || after["seed"] != before["seed"] || after["raw"] != before["raw"] || get(nil)["rate"] != 1.4 {
			t.Fatal(public, before["rate"], after["rate"], before["seed"], after["seed"], before["raw"], after["raw"])
		}
	}
	if hash != store.Digest(doc) {
		t.Fatal("changed authored state")
	}
}
