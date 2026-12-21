package presenter

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
)

func timingLeader(t *testing.T) *Leader {
	t.Helper()
	type O = store.O
	d := store.NewPresentation()
	store.Find(d, "slides", "p1")["advanceMs"] = 1000
	sc := store.Find(d, "scenes", "s1")
	sc["steps"] = []any{O{"id": "one", "advanceMs": 500, "ops": []any{}}, O{"id": "two", "advanceMs": 800, "ops": []any{}}}
	sc["events"] = []any{O{"id": "details", "on": O{"type": "activate"}, "actions": []any{O{"type": "openScene", "sceneId": "child"}}}}
	d["scenes"] = append(store.List(d["scenes"]), O{"id": "child", "base": O{"elements": []any{}}, "steps": []any{}})
	s, e := store.New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	r := s.Read()
	r.Plan, e = r.Playback(true)
	if e != nil {
		t.Fatal(e)
	}
	r.Steps[0].Duration = 250
	return New(r, 0, false)
}
func TestAdvanceTiming(t *testing.T) {
	l := timingLeader(t)
	l.Snapshot(10000)
	if l.Step != nil {
		t.Fatal("started early")
	}
	l.BeginTiming(false, 10000)
	l.Dispatch(Input{Type: "event", ID: "a", Event: store.O{"type": "activate"}}, 10400)
	if s := l.Snapshot(20000); s.Remaining != 600 || s.Step != nil {
		t.Fatalf("advanced in child: %+v", s)
	}
	l.Dispatch(Input{Type: "event", ID: "b", Event: store.O{"type": "return"}}, 20000)
	l.Dispatch(Input{Type: "black", ID: "c"}, 20100)
	l.Dispatch(Input{Type: "black", ID: "d"}, 30100)
	l.Dispatch(Input{Type: "auto", ID: "e"}, 30300)
	l.Dispatch(Input{Type: "auto", ID: "e"}, 30350)
	if s := l.Snapshot(35000); s.Remaining != 300 || s.Automatic {
		t.Fatal("hold or duplicate request")
	}
	l.Dispatch(Input{Type: "auto", ID: "resume"}, 35000)
	if s := l.Snapshot(35300); s.Status != "playing" || s.Position != 0 || s.Remaining != 500 {
		t.Fatalf("first step: %+v", s)
	}
	l.Snapshot(35550)
	if s := l.Snapshot(36049); s.Remaining != 1 || s.Status != "idle" {
		t.Fatal("hold begins after movement")
	}
	if s := l.Snapshot(36050); l.index != 2 || s.Remaining != 800 {
		t.Fatalf("second step: %+v", s)
	}
	if s := l.Snapshot(36850); s.Status != "ended" {
		t.Fatal("missing end prompt")
	}
	if l.Snapshot(43000).Status != "ended" {
		t.Fatal("automatic exit")
	}
}
func TestRehearsalTimings(t *testing.T) {
	l := timingLeader(t)
	l.BeginTiming(true, 12000)
	l.Dispatch(Input{Type: "next", ID: "a"}, 13500)
	l.Snapshot(13750)
	l.Dispatch(Input{Type: "event", ID: "b", Event: store.O{"type": "activate"}}, 14250)
	l.Dispatch(Input{Type: "event", ID: "c", Event: store.O{"type": "home"}}, 15250)
	l.Dispatch(Input{Type: "next", ID: "d"}, 15500)
	l.Dispatch(Input{Type: "jump", ID: "e", Value: 0}, 16000)
	l.Snapshot(16200)
	v := l.Timings()
	if l.Automatic || len(v) != 3 || v[0].Total != 1700 || v[0].Visits != 2 || v[1].Step != "one" || v[1].Total != 2000 || v[1].Motion != 250 || v[2].Total != 500 {
		t.Fatalf("wrong rehearsal report: %+v", v)
	}
}

func TestSubframeAutomaticTiming(t *testing.T) {
	l := timingLeader(t)
	l.BeginTiming(false, 0)
	if s := l.Snapshot(1014); s.Position != 14 || s.Status != "playing" {
		t.Fatalf("first tick: %+v", s)
	}
	if s := l.Snapshot(1261); s.Remaining != 489 || s.Status != "idle" {
		t.Fatalf("motion boundary: %+v", s)
	}
	if s := l.Snapshot(1749); s.Remaining != 1 {
		t.Fatalf("countdown: %+v", s)
	}
	if s := l.Snapshot(1750); l.index != 2 || s.Remaining != 800 {
		t.Fatalf("drift: %+v", s)
	}
}
