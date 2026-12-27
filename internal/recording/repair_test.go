package recording

import (
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func repairPlan(step, target string, ms int) *store.Plan {
	return &store.Plan{Doc: O{}, Steps: []store.Step{{Duration: ms, Tracks: []*store.Track{{ID: target, Action: "set", End: ms, Patch: O{"x": 24}}}}},
		Stops: []store.Stop{{SlideID: "page", SceneID: "s"}, {SlideID: "page", SceneID: "s", Key: step, Index: 1, StepID: step}}}
}

func brokenVisit(p *store.Plan) Take {
	c := New(p, "doc", 4, "", "show")
	step := p.ID(1)
	state := presenter.State{Step: &step, Duration: 3400, Status: "playing", Direction: "forward"}
	c.Sample(0, state, presenter.Input{})
	state.Position = 900
	c.Sample(900, state, presenter.Input{Type: "laser"})
	state.Position, state.Status = 1200, "paused"
	c.Sample(1200, state, presenter.Input{})
	state.Direction, state.Status = "reverse", "playing"
	c.Sample(2100, state, presenter.Input{})
	t := c.End(3800)
	v := t.Visits[0]
	v.ID = "again"
	t.Visits = append(t.Visits, v)
	return t
}

func TestRepairIntervalsKeepVisitAndDirection(t *testing.T) {
	plan := repairPlan("pulse", "title", 3400)
	take := brokenVisit(plan)
	before, _ := take.Object()
	for _, data := range []struct {
		ms   int
		code string
	}{{1700, "RECORDING_MOTION_SHORTER"}, {6800, "RECORDING_MOTION_LONGER"}, {1201, "RECORDING_MOTION_SHORTER"}} {
		newPlan := repairPlan("pulse", "title", data.ms)
		first := Resolve(newPlan, take)
		if len(first.Issues) != 2 || first.Issues[0].Code != data.code {
			t.Fatal(first.Issues)
		}
		seg := first.Segments[1]
		if len(seg.Faults) != 3 || seg.Faults[0].End != 1200 || seg.Faults[1].Event != 2 || seg.Faults[1].End != 2100 || seg.Faults[2].End != 3800 {
			t.Fatal(seg.Faults)
		}
		report := Report(newPlan, take)
		v := report["visits"].([]O)[1]
		intervals := v["intervals"].([]O)
		rev := intervals[2]
		if rev["startMs"] != 5900. || rev["endMs"] != 7600. || rev["sourceMs"] != 1200. || rev["sourceEndMs"] != 0. || rev["stepId"] != "pulse" || rev["count"] != 3 {
			t.Fatal(rev)
		}
		partial, err := Repair(newPlan, take, "again", 2, "pulse", 1, false)
		if err != nil {
			t.Fatal(err)
		}
		after := Resolve(newPlan, partial)
		if len(after.Segments[1].Faults) != 2 || len(after.Segments[0].Faults) != 3 {
			t.Fatal("fixed unrelated intervals")
		}
		fixed, err := Repair(newPlan, partial, "again", 0, "pulse", 1, true)
		if err != nil {
			t.Fatal(err)
		}
		if fixed.Duration() != 7600 || store.Digest(fixed.Visits[0]) != store.Digest(take.Visits[0]) {
			t.Fatal("retimed visit")
		}
		serial, _ := fixed.Object()
		loaded, err := Read(serial)
		if err != nil {
			t.Fatal(err)
		}
		restored := Resolve(newPlan, loaded)
		if len(restored.Issues) != 1 || len(restored.Segments[1].Faults) != 0 {
			t.Fatal(restored.Issues)
		}
		holds := restored.Segments[1].Rests()
		if len(holds) != 2 || math.Abs(holds[1].Start-3300) > 1e-5 || holds[1].End != 3800 || holds[0].Start != 1200 || holds[0].End != 2100 {
			t.Fatal(holds)
		}
		var c Cursor
		for _, sample := range [][2]float64{{800, 800}, {1199, 1199}, {1200, 1200}, {2100, 1200}, {2400, 900}, {3300, 0}, {3799, 0}, {1460, 1200}} {
			st := restored.Frame(&c, 3800+sample[0]).State
			if math.Abs(st.Position-sample[1]*float64(data.ms)/3400) > 1e-6 {
				t.Fatal(sample, st.Position)
			}
		}
		if _, err := Repair(newPlan, fixed, "again", 2, "pulse", 1, false); err == nil {
			t.Fatal("rebound a good reference")
		}
	}
	after, _ := take.Object()
	if store.Digest(after) != store.Digest(before) {
		t.Fatal("source recording was mutated")
	}
}

func TestRepairTargetsAndStepIdentity(t *testing.T) {
	plan := repairPlan("pulse", "title", 3400)
	take := brokenVisit(plan)
	plan.Steps[0].Tracks[0].Patch = O{"color": "red", "content": "Changed"}
	if issues := Resolve(plan, take).Issues; len(issues) > 0 {
		t.Fatal("style or text changed identity", issues)
	}
	swap := repairPlan("pulse", "logo", 3400)
	if result := Resolve(swap, take); len(result.Issues) != 2 || result.Issues[0].Code != "RECORDING_TARGET_CHANGED" {
		t.Fatal("target change was lost", result.Issues)
	}
	if _, err := Repair(swap, take, "again", 0, "pulse", 1, true); err != nil {
		t.Fatal(err)
	}
	split := repairPlan("joined", "title", 3400)
	split.Stops = append(split.Stops, store.Stop{SlideID: "other", SceneID: "s", StepID: "pulse", Key: "elsewhere"})
	split.Steps = append(split.Steps, split.Steps[0])
	if result := Resolve(split, take); len(result.Issues) != 2 || result.Issues[0].Code != "RECORDING_STOP_MISSING" {
		t.Fatal("guessed step", result.Issues)
	}
	for _, args := range [][2]int{{-1, 1}, {0, 2}, {0, -1}, {1, 1}, {30, 0}} {
		if _, err := Repair(split, take, "again", args[0], "pulse", args[1], true); err == nil {
			t.Fatal("accepted invalid binding", args)
		}
	}
	if _, err := Repair(split, take, "again", 0, "other", 1, true); err == nil {
		t.Fatal("ignored stale selection")
	}
	fixed, err := Repair(split, take, "again", 0, "pulse", 1, true)
	if err != nil || fixed.Visits[1].Events[0].Pose.StepID != "joined" || fixed.Visits[0].Events[0].Pose.StepID != "pulse" {
		t.Fatal(err)
	}
	// A stable ID moved in the route. It must follow that ID.
	reorder := repairPlan("extra", "logo", 3400)
	reorder.Steps = append(reorder.Steps, plan.Steps[0])
	reorder.Stops = append(reorder.Stops, plan.Stops[1])
	if rr := Resolve(reorder, take); len(rr.Issues) != 0 || rr.Segments[0].Poses[0].Index != 2 {
		t.Fatal("reorder broke stable step", rr.Issues)
	}
}

func TestRepairSoloAndLocalClock(t *testing.T) {
	for _, solo := range []bool{false, true} {
		plan := repairPlan("root", "title", 5000)
		child := repairPlan("split", "trace", 800)
		plan.Doc = O{"meta": O{"x-subplans": O{"local": child}, "x-scenes": O{"s": O{"views": []any{O{"id": "left", "sceneId": "local"}}}}}}
		local := O{"sceneId": "local", "step": 1}
		if solo {
			local = O{"sceneId": "s", "step": 1, "columns": O{"left": O{"sceneId": "local", "step": 1}}, "soloClock": O{"viewId": "left"}}
		}
		capture := New(plan, "doc", 1, "", "focus")
		capture.Sample(0, presenter.State{Duration: 800, Position: 500, Status: "playing", Direction: "reverse", Explore: O{"index": 1, "local": local}}, presenter.Input{})
		take := capture.End(600)
		if issues := Resolve(plan, take).Issues; len(issues) > 0 {
			t.Fatal(issues)
		}
		store.Obj(store.Obj(plan.Doc["meta"])["x-subplans"])["local"] = repairPlan("join", "trace", 1600)
		v := take.Visits[0]
		if rr := Resolve(plan, take); len(rr.Issues) != 1 {
			t.Fatal(rr.Issues)
		}
		fixed, err := Repair(plan, take, v.ID, 0, "split", 1, true)
		if err != nil {
			t.Fatal(err)
		}
		b, err := Resolve(plan, fixed).Locate(120)
		if err != nil || b.SceneID != "local" || b.StepID != "join" || b.SourceMS != 760 {
			t.Fatal(b, err)
		}
		if activeAddress(v.Events[0].Pose).step != "split" || fixed.Visits[0].Events[0].Pose.StepID != "root" {
			t.Fatal("wrote through to the parent or input")
		}
	}
}

func TestRepairTargetMembership(t *testing.T) {
	plan := repairPlan("pulse", "title", 3400)
	plan.Steps[0].Tracks[0].OpID = "size"
	plan.Steps[0].Tracks = append(plan.Steps[0].Tracks, &store.Track{ID: "other", OpID: "color", End: 800})
	plan.Steps[0].Motion = []store.MotionTrack{{Spec: O{"id": "follow", "targets": "logo"}}}
	take := brokenVisit(plan)
	plan.Steps[0].Motion[0].Spec["targets"] = []any{"logo"}
	if issues := Resolve(plan, take).Issues; len(issues) > 0 {
		t.Fatal("equivalent target formats", issues)
	}
	plan.Steps[0].Motion[0].Spec["targets"] = "title"
	if issues := Resolve(plan, take).Issues; len(issues) != 2 {
		t.Fatal("ignored motion target change")
	}
	plan.Steps[0].Motion[0].Spec["targets"] = "logo"
	plan.Steps[0].Tracks[0].ID = "other"
	plan.Steps[0].Tracks[1].ID = "title"
	if issues := Resolve(plan, take).Issues; len(issues) != 2 {
		t.Fatal("ignored swapped targets")
	}
}
