package engine

import (
	"reflect"
	"testing"
)

func TestRetainParameterCurveWithoutFreezingTime(t *testing.T) {
	curve := Object{"kind": "curve", "id": "wave", "expr": Object{"op": "mul", "args": []any{Object{"input": "x"}, Object{"var": "k"}}}, "targetId": "curve"}
	dot := Object{"kind": "point", "id": "probe", "curveId": "wave", "x": Object{"time": "progress"}, "targetId": "marker"}
	now := Object{"kind": "curve", "id": "live", "expr": Object{"time": "progress"}, "targetId": "live"}
	rows := []any{Object{"id": "g", "frameId": "rect", "items": []any{curve, dot, now}}}
	state := State{Elements: map[string]Object{"rect": {"x": 0., "y": 0., "w": 320., "h": 150.}, "marker": {}, "curve": {}, "live": {}}}
	var a diagramMemo
	a.activate(Object{"id": "example"})
	sample := func(time, k, zoom float64) map[string]Object {
		ctx := Context{Clock: Object{"progress": time}, Vars: Object{"k": k}}
		var issues []string
		out := a.state(state, rows, ctx, &issues, zoom)
		if len(issues) != 0 {
			t.Fatal(issues)
		}
		cold := (*diagramMemo)(nil).state(state, rows, ctx, &issues, zoom)
		if !reflect.DeepEqual(out, cold) {
			t.Fatal("retained output diverged", time, k, zoom)
		}
		return out.Elements
	}
	x := sample(.2, .7, 1)
	y := sample(.5, .7, 1)
	if reflect.ValueOf(x["curve"]) != reflect.ValueOf(y["curve"]) ||
		reflect.DeepEqual(x["marker"], y["marker"]) || reflect.DeepEqual(x["live"], y["live"]) {
		t.Fatal("missed parameter/clock separation")
	}
	z := sample(.5, .3, 1)
	if reflect.DeepEqual(z["curve"], y["curve"]) {
		t.Fatal("missed parameter change")
	}
	if reflect.ValueOf(z["curve"]) == reflect.ValueOf(sample(.5, .3, 2)["curve"]) {
		t.Fatal("zoom must invalidate")
	}
	sample(.2, .7, 1)
	a.activate(Object{"id": "next"})
	if len(a.plots) > 0 {
		t.Fatal("retained previous scene")
	}
}

func TestReadoutMemoTracksParametersAndKeepsLiveDependencies(t *testing.T) {
	val := func(expr Object) Object {
		return Object{"name": "x", "expr": expr, "digits": 2}
	}
	specs := []any{
		Object{"id": "p", "kind": "point", "x": Object{"time": "progress"}, "y": 0., "targetId": "dot"},
		Object{"id": "scalar", "kind": "readout", "targetId": "value", "template": "{{x}}", "slots": []any{val(Object{"var": "k"})}},
		Object{"id": "label", "kind": "readout", "anchorId": "p", "targetId": "follow", "template": "P"},
		Object{"id": "time", "kind": "readout", "targetId": "clock", "template": "{{x}}", "slots": []any{val(Object{"time": "progress"})}},
		Object{"id": "position", "kind": "readout", "targetId": "read", "template": "{{x}}", "slots": []any{val(Object{"pointId": "p", "coordinate": "x"})}},
	}
	graphs := []any{Object{"id": "data", "items": specs, "frameId": "box"}}
	base := State{Elements: map[string]Object{"box": {"w": 120., "h": 60.}, "dot": {}, "value": {}, "follow": {}, "clock": {}, "read": {}}}
	var memo diagramMemo
	memo.activate(Object{"id": "demo"})
	run := func(t0 float64, local, shared Object) State {
		t.Helper()
		ctx := Context{Clock: Object{"progress": t0}, Vars: local, Shared: shared}
		var hot, cold []string
		got := memo.state(base, graphs, ctx, &hot, 1)
		want := (*diagramMemo)(nil).state(base, graphs, ctx, &cold, 1)
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(hot, cold) || (local != nil || shared != nil) && len(hot) != 0 {
			t.Fatal("readout changed", t0, hot, cold, got.Elements, want.Elements)
		}
		return got
	}
	a := run(.1, nil, Object{"k": 2.})
	b := run(.4, nil, Object{"k": 2.})
	if reflect.ValueOf(a.Elements["value"]) != reflect.ValueOf(b.Elements["value"]) {
		t.Fatal("missed scalar reuse")
	}
	for _, id := range []string{"dot", "follow", "clock", "read"} {
		if reflect.DeepEqual(a.Elements[id], b.Elements[id]) {
			t.Fatal("froze live readout", id)
		}
	}
	c := run(.6, Object{"k": 0.}, Object{"k": 2.})
	if c.Elements["value"]["content"] != "0.00" {
		t.Fatal("local zero must override shared value")
	}
	run(.6, nil, nil)
	run(.1, nil, Object{"k": 2.})
	base.Elements["value"] = Object{"type": "shape"}
	if run(.1, nil, Object{"k": 2.}).Elements["value"]["text"] != "2.00" {
		t.Fatal("replaced node must invalidate the readout")
	}
}
