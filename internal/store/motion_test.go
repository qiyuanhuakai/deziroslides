package store

import (
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func motionFixture() (O, O) {
	d := NewPresentation()
	s := Find(d, "scenes", "s1")
	for i, id := range []string{"a", "b", "c"} {
		base := Obj(s["base"])
		base["elements"] = append(List(base["elements"]), O{"id": id, "type": "text", "x": 100. + float64(i)*200, "y": 200., "w": 180., "h": 80., "content": id})
	}
	return d, s
}
func cue(id, k, to string) O { return O{"id": id, "kind": k, "targets": []any{to}, "version": 1.} }
func TestMotionScheduleAndIntegrity(t *testing.T) {
	d, s := motionFixture()
	a, b, c := cue("r", "fade", "a"), cue("p", "pulse", "b"), cue("e", "fadeOut", "b")
	b["trigger"] = "with"
	b["delayMs"] = 50.
	b["durationMs"] = 200.
	c["at"] = "<"
	c["locked"] = true
	c["durationMs"] = 300.
	Obj(d["meta"])["motionStyle"] = O{"style": "Cinematic"}
	s["steps"] = []any{O{"id": "show", "motion": []any{a, b, c}, "ops": []any{}}}
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	tracks := p.Steps[0].Motion
	if len(tracks) != 3 || tracks[0].End != 900 || tracks[1].Start != 50 || tracks[2].End != 550 || p.Steps[0].Duration != 900 {
		t.Fatal(tracks)
	}
	play, err := p.Playback(false)
	if err != nil || len(play.Steps[0].Motion) != 3 {
		t.Fatal(err)
	}
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Commands(db.Read().Revision, []any{O{"type": "set_motion", "scene_id": "s1", "replace": true, "steps": []any{}}}, true, false); err != nil {
		t.Fatal(err)
	}
	if len(db.Read().Steps) != 1 || len(db.Read().Steps[0].Motion) > 0 || len(p.Steps[0].Motion) != 3 {
		t.Fatal("handwritten step lost")
	}
	db.History(false)
	if !reflect.DeepEqual(db.Read().Doc, d) {
		t.Fatal("undo changed source")
	}
	c["targets"] = []any{"a"}
	c["at"] = 0.
	if _, err := Compile(d); err == nil || !strings.Contains(err.Error(), "MOTION_CONFLICT") {
		t.Fatal("collision missed", err)
	}
	c["kind"] = "follow"
	c["followId"] = "b"
	b["kind"] = "follow"
	b["followId"] = "a"
	if _, err := Compile(d); err == nil || !strings.Contains(err.Error(), "MOTION_CYCLE") {
		t.Fatal("cycle missed", err)
	}
}
func TestMotionStyleAndFeatureRoundTrip(t *testing.T) {
	d, s := motionFixture()
	s["namedViews"] = []any{O{"id": "detail", "title": "Detail", "camera": O{"x": 140., "y": 220., "zoom": 2.}, "targets": []any{"a"}}}
	a := cue("camera", "camera.move", "a")
	a["viewId"] = "detail"
	b := cue("flash", "glow", "b")
	step := O{"id": "reveal", "actions": []any{a, b}}
	err := setMotion(d, s, []any{step}, true)
	if err != nil {
		t.Fatal(err)
	}
	req, opt := dzs.Features(d)
	if !slices.Contains(req, any(dzs.Timeline)) || !slices.Contains(req, any(dzs.Geometry)) || !slices.Contains(req, any(dzs.SpaceMap)) || !slices.Contains(opt, any(dzs.Decoration)) {
		t.Fatal(req, opt)
	}
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	if p.Steps[0].Motion[0].Spec["camera"] == nil {
		t.Fatal("view missing")
	}
	clip := Copy(d)
	isolateElements(clip)
	if _, err := Compile(clip); err != nil {
		t.Fatal("rebase", err)
	}
	if err := setMotion(d, s, []any{}, true); err != nil || len(List(s["steps"])) != 0 {
		t.Fatal("empty automatic step survived")
	}
}

func TestLockedCascadesAndNamedTiming(t *testing.T) {
	d, s := motionFixture()
	Obj(d["meta"])["motionStyle"] = O{"style": "Cinematic", "durationMs": 834.}
	s["motionStyle"] = O{"style": "Technical", "locked": true}
	shot := O{"id": "dolly", "title": "Detail", "camera": O{"x": 90., "y": 110., "zoom": 2.}, "path": []any{O{"x": 200., "y": 200., "t": 0.}, O{"x": 110., "y": 110., "t": 0.45}, O{"x": 90., "y": 110., "t": 1.}}, "targets": []any{"a"}}
	s["namedViews"] = []any{shot}
	a := cue("go", "camera.move", "a")
	a["targets"] = []any{}
	a["viewId"] = "dolly"
	b := cue("back", "fade", "b")
	b["locked"] = true
	s["steps"] = []any{O{"id": "play", "motion": []any{a, b}, "ops": []any{}}}
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	m := p.Steps[0].Motion
	if m[0].End != 400 || m[1].End != 680 || m[0].Spec["style"] != "Technical" || m[1].Spec["style"] != "Academic" {
		t.Fatal(m)
	}
	mid := Obj(List(shot["path"])[1])
	for _, bad := range []float64{0, 1} {
		mid["t"] = bad
		if _, err = Compile(d); err == nil || !strings.Contains(err.Error(), "MOTION_KEY_TIME") {
			t.Fatal(err)
		}
	}
	mid["t"] = .5
	shot["targets"] = []any{"gone"}
	if _, err = Compile(d); err == nil || !strings.Contains(err.Error(), "MOTION_TARGET") {
		t.Fatal(err)
	}
}

func TestMotionClearingRespectsExternalStops(t *testing.T) {
	d, s := motionFixture()
	id := Str(Obj(List(d["slides"])[0])["id"])
	var original []any
	for _, key := range []string{"open", "manual", "quiet", "jump", "pane", "last"} {
		step := O{"id": key, "ops": []any{}}
		if key == "manual" {
			step["note"] = "keep me"
		} else {
			step["autoMotion"] = true
			step["motion"] = []any{cue(key+"in", "pulse", "a")}
		}
		if key == "last" {
			step["x-stop"] = O{"future": true}
		}
		original = append(original, step)
	}
	s["steps"] = original
	stages := O{"mark": []any{5., "last"}}
	other := O{"id": "other", "views": []any{O{"sceneId": "s1", "stages": stages}}, "events": []any{O{"actions": []any{O{"type": "jump", "slideId": id, "stepId": "jump"}}}}}
	d["scenes"] = append(List(d["scenes"]), other)
	// Merely changing one cue leaves all handwritten and referenced positions alone.
	r := []any{}
	for _, s := range original {
		st := Obj(s)
		if st["autoMotion"] == true {
			r = append(r, O{"id": st["id"], "actions": st["motion"]})
		}
	}
	ids := func() []string {
		out := []string{}
		for _, x := range List(s["steps"]) {
			out = append(out, Str(Obj(x)["id"]))
		}
		return out
	}
	before := ids()
	if err := setMotion(d, s, r, true); err != nil || !slices.Equal(ids(), before) {
		t.Fatal("reordered", err, ids())
	}
	if err := setMotion(d, s, []any{}, true); err != nil || !slices.Equal(ids(), []string{"manual", "jump", "pane", "last"}) {
		t.Fatal("lost stops", err, ids())
	}
	if !reflect.DeepEqual(stages["mark"], []any{3., "last"}) {
		t.Fatal("numeric address changed target", stages)
	}
	for _, st := range List(s["steps"]) {
		if Has(Obj(st), "motion") {
			t.Fatal("uncleared motion")
		}
	}
}
