package presenter

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"reflect"
	"strconv"
	"testing"
)

func explorationLeader(t *testing.T) *Leader {
	t.Helper()
	raw, e := os.ReadFile("../../examples/explore.deziro.json")
	if e != nil {
		t.Fatal(e)
	}
	doc, e := store.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	p, e := store.Compile(doc)
	if e != nil {
		t.Fatal(e)
	}
	public, e := p.Playback(false)
	if e != nil {
		t.Fatal(e)
	}
	l := New(store.Snapshot{Plan: public}, 0, false)
	if l.journey == nil || l.journey.err != nil || store.Obj(l.Explore["local"])["sceneId"] != "root" {
		t.Fatal(l.Explore, l.journey)
	}
	return l
}
func TestNestedReturnAndResume(t *testing.T) {
	l := explorationLeader(t)
	control := func(id string, n float64, a store.O) store.O {
		l.Dispatch(Input{ID: id, Type: "event", Event: a}, n)
		if l.Explore["problem"] != nil {
			t.Fatal(id, l.Explore["problem"])
		}
		return store.Obj(l.Explore["local"])
	}
	activate := func(id string) store.O { return store.O{"type": "activate", "elementId": id} }
	control("a", 10, activate("count"))
	control("a", 15, activate("count"))
	control("b", 30, activate("info"))
	l.Dispatch(Input{ID: "start", Type: "next"}, 50)
	l.Dispatch(Input{ID: "pen", Type: "tool", Tool: "pen"}, 75)
	l.Dispatch(Input{ID: "mark", Type: "stroke", Point: Point{0.2, 0.8}}, 85)
	before := l.Snapshot(510)
	top := control("inspect", 510, activate("tick1"))
	if top["sceneId"] != "origin" || len(l.Strokes) > 0 {
		t.Fatal(l.State)
	}
	second := control("zoom", 620, activate("middle"))
	if second["sceneId"] != "zoom" || len(store.List(l.Explore["stack"])) != 2 {
		t.Fatal(l.State)
	}
	back := store.O{"type": "return"}
	if control("back", 1000, back)["sceneId"] != "origin" {
		t.Fatal(l.State)
	}
	root := control("again", 1200, back)
	if l.Status != "paused" || l.Direction != "forward" || l.Position != 460 || !reflect.DeepEqual(l.Strokes, before.Strokes) || !reflect.DeepEqual(root, before.Explore["local"]) || store.Obj(root["vars"])["visits"] != 1. || store.Obj(root["layers"])["detail"] != true {
		t.Fatal(l.State)
	}
	l.Snapshot(2000)
	if l.Position != 460 || l.Timer.Value != 2000 {
		t.Fatal(l.State)
	}
	l.Dispatch(Input{ID: "reverse", Type: "prev"}, 2100)
	if s := l.Snapshot(2200); s.Position != 360 || s.Status != "playing" || s.Direction != "reverse" {
		t.Fatal(s)
	}
	control("open", 2210, activate("go"))
	control("second", 2300, activate("middle"))
	control("home", 2500, store.O{"type": "home"})
	if l.Position != 350 || l.Direction != "reverse" || l.Status != "paused" || len(store.List(l.Explore["stack"])) != 0 {
		t.Fatal(l.State)
	}
	control("continue", 2600, store.O{"type": "hold"})
	if s := l.Snapshot(3000); s.Step != nil || s.Status != "idle" {
		t.Fatal(s)
	}
	if before.Position != 460 || before.Status != "playing" || len(store.List(before.Explore["stack"])) != 0 {
		t.Fatal("overwrote previous broadcast")
	}
}
func TestComparisonSession(t *testing.T) {
	l := explorationLeader(t)
	l.Dispatch(Input{ID: "j", Type: "jump", Value: 3}, 10)
	n := 0
	send := func(e store.O) store.O {
		n++
		l.Dispatch(Input{ID: strconv.Itoa(n), Type: "event", Event: e}, float64(10+n))
		if l.Explore["problem"] != nil {
			t.Fatal(e, l.Explore["problem"])
		}
		return store.Obj(l.Explore["local"])
	}
	local := send(store.O{"type": "setStage", "stageId": "motion", "progress": 0.75})
	col := func(id string) store.O { return store.Obj(store.Obj(local["columns"])[id]) }
	if col("view0")["ms"] != 487.5 || col("view1")["step"] != 2. || col("view1")["ms"] != 325. || col("view2")["missing"] != true {
		t.Fatal(local)
	}
	saved := col("view3")
	local = send(store.O{"type": "activate", "viewId": "view0", "elementId": "dot"})
	if len(store.List(local["highlights"])) != 4 {
		t.Fatal(local)
	}
	send(store.O{"type": "track", "locked": true})
	send(store.O{"type": "compare", "mode": "pair", "ids": []any{"view1", "view2"}})
	send(store.O{"type": "compare", "mode": "single", "viewId": "view0"})
	send(store.O{"type": "columnStep", "viewId": "view0", "step": 2})
	local = send(store.O{"type": "compare", "mode": "four"})
	if !reflect.DeepEqual(saved, col("view3")) || col("view0")["step"] != 2. || len(store.List(local["active"])) != 4 {
		t.Fatal(local)
	}
	local = send(store.O{"type": "setStage", "stageId": "arrive", "progress": 1})
	if col("view2")["missing"] == true || col("view2")["step"] != 1. || local["tracking"] != true || len(store.List(local["highlights"])) != 4 {
		t.Fatal(local)
	}
	send(store.O{"type": "camera", "viewId": "view0", "gesture": "stroke", "camera": store.O{"zoom": 1.1}})
	send(store.O{"type": "camera", "viewId": "view0", "gesture": "stroke", "camera": store.O{"zoom": 1.5}})
	local = send(store.O{"type": "undo"})
	if col("view0")["camera"] != nil {
		t.Fatal("gesture undo should be atomic")
	}
}

func TestPlaybackOfStageIntervalAndSoloReturn(t *testing.T) {
	l := explorationLeader(t)
	l.Dispatch(Input{ID: "matrix", Type: "jump", Value: 3}, 0)
	l.Dispatch(Input{ID: "go", Type: "next"}, 10)
	if l.index != 4 || l.Duration != 1300 || l.Status != "playing" {
		t.Fatal(l.index, l.Duration, l.Status)
	}
	event := func(id string, at float64, args store.O) store.O {
		l.Dispatch(Input{ID: id, Type: "event", Event: args}, at)
		if l.Explore["problem"] != nil {
			t.Fatal(id, l.Explore["problem"])
		}
		return store.Obj(l.Explore["local"])
	}
	group := event("freeze", 335, store.O{"type": "hold"})
	before := store.Obj(group["columns"])
	if l.Status != "paused" || l.Position != 325 || store.Obj(before["view0"])["ms"] != 162.5 || store.Obj(before["view2"])["missing"] != true {
		t.Fatal(l.State)
	}
	event("solo", 350, store.O{"type": "compare", "mode": "single", "ids": []any{"view1"}})
	event("dig", 380, store.O{"type": "columnStep", "viewId": "view1", "step": 3})
	event("turn", 410, store.O{"type": "camera", "viewId": "view1", "camera": store.O{"tiltY": 15.}})
	after := event("back", 440, store.O{"type": "compare", "returnToGroup": true})
	if after["mode"] != "four" || !reflect.DeepEqual(before, after["columns"]) || l.Position != 325 {
		t.Fatal(before, after, l.Position)
	}
	l.Dispatch(Input{ID: "reverse", Type: "prev"}, 445)
	event("hold", 570, store.O{"type": "hold"})
	if l.Position != 200 || l.Direction != "reverse" {
		t.Fatal(l.State)
	}
	event("arrive", 620, store.O{"type": "setStage", "stageId": "arrive", "progress": 1})
	if l.index != 5 || l.Status != "idle" {
		t.Fatal(l.State)
	}
	event("rewind", 650, store.O{"type": "setStage", "stageId": "motion", "progress": 0.5})
	if l.index != 4 || l.Position != 650 || l.Status != "paused" {
		t.Fatal(l.State)
	}
	l.Dispatch(Input{ID: "resume", Type: "next"}, 700)
	l.Snapshot(1500)
	if l.Status != "idle" || l.Position != 1300 || l.index != 4 {
		t.Fatal(l.State)
	}
}
