package engine

import (
	"math"
	"reflect"
	"testing"
)

// Values sampled from the previous TypeScript player before the migration.
// The non-integral event time and shuffled seek order exercise tick boundaries.
func TestReplayAcrossControlsAndSeeks(t *testing.T) {
	scene := Object{"variables": []any{Object{"id": "w", "initial": 3.}}}
	for method, want := range map[string][]float64{
		"euler": {113, 83.19375650769395, -.814896085504583, -46.36311490859105, .9418720580565084},
		"rk4":   {113, 84.32787867672572, -.9403354964442524, -46.31170505669173, 1.1280895096709926},
	} {
		m := Object{"id": "motion", "kind": "spring", "seed": 197, "integrator": method, "params": Object{"jitter": 45}, "initial": Object{"x": 113, "y": 52, "vx": 47}, "controls": []any{Object{"variableId": "w", "property": "omega"}}, "trailId": "path"}
		scene["simulations"] = []any{m}
		track := Object{"vars": Object{"w": 7.}}
		if err := RecordSimulationInput(track, scene, 412.9, "w", 7.); err != nil {
			t.Fatal(err)
		}
		s, err := newSolver(m)
		if err != nil {
			t.Fatal(err)
		}
		for i, ms := range []float64{0, 298.7, 5401.1, 751.25, 4980} {
			out, err := s.sample(scene, ms, list(track["simulationInputs"]), false)
			if err != nil || math.Abs(out.x-want[i]) > 1e-10 || out.from != []int{0, 0, 35, 60, 540}[i] {
				t.Fatalf("%s %f got %.16f from %d: %v", method, ms, out.x, out.from, err)
			}
		}
		if err := RecordSimulationInput(track, scene, 300, "w", 1.2); err != nil {
			t.Fatal(err)
		}
		if len(list(track["simulationInputs"])) != 1 || SimulationVars(track, scene, 290)["w"] != 3. || SimulationVars(track, scene, 310)["w"] != 1.2 || obj(track["vars"])["w"] != 7. {
			t.Fatal(track)
		}
		warm, _ := s.sample(scene, 4980, list(track["simulationInputs"]), false)
		fresh, _ := newSolver(m)
		cold, _ := fresh.sample(scene, 4980, list(track["simulationInputs"]), false)
		if warm.body != cold.body || !reflect.DeepEqual(warm.samples, cold.samples) {
			t.Fatal("stale integration branch")
		}
	}
}
func TestExpressionsAreBoundedAndLazy(t *testing.T) {
	call := func(op string, args ...any) Object { return Object{"op": op, "args": args} }
	budget := 32
	x := call("if", true, call("norm", call("vec", Object{"var": "h"}, 4.)), call("div", 1., 0.))
	v, err := Evaluate(x, Context{Vars: Object{"h": 3.}, Budget: &budget})
	if err != nil || v != 5. {
		t.Fatal(v, err)
	}
	budget = 2
	if _, err = Evaluate(x, Context{Budget: &budget}); err == nil || err.Error() != "EXPRESSION_LIMIT" {
		t.Fatal(err)
	}
	if _, err = Evaluate(call("div", 1., 0.), Context{}); err == nil || err.Error() != "DIVIDE_BY_ZERO" {
		t.Fatal(err)
	}
}

func particleScene(method string) (Object, Object, State) {
	m := Object{
		"id": "fall", "kind": "particle", "integrator": method, "rate": 120., "durationMs": 4000., "initial": Object{},
		"controls": []any{Object{"variableId": "a", "property": "ax"}, Object{"variableId": "d", "property": "drag"}},
		"targetId": "p", "trailId": "trail", "plotId": "plot", "plotRange": 4000., "readoutId": "value",
	}
	scene := Object{"id": "sim", "simulations": []any{m}, "variables": []any{Object{"id": "a", "initial": 1000.}, Object{"id": "d", "initial": 0.}}}
	s := State{Elements: map[string]Object{"p": {"x": 0., "y": 0., "w": 10., "h": 10.}, "trail": {}, "plot": {"w": 320., "h": 240.}, "value": {}}, Order: []string{"p", "trail", "plot", "value"}}
	return scene, m, s
}

// Regression from editor playback: merely inserting an event at 1000 ms
// used to move the particle from 80 to 81.67 px when rewinding to 400 ms.
func TestFutureInputPreservesPast(t *testing.T) {
	for _, method := range []string{"euler", "rk4"} {
		scene, m, state := particleScene(method)
		var cache Simulations
		var issues []string
		at := func(tick float64, inputs []any) State { return cache.State(state, scene, tick, inputs, &issues, true) }
		early := at(400, nil)
		if early.Elements["p"]["x"] != 80. || early.Elements["value"]["content"] != "t = 0.40 s     x = 80.0 px     y = 0.0 px" {
			t.Fatal(early)
		}
		late := at(2412.34, nil)
		start := at(1000, nil)
		for _, event := range []Object{
			{"atMs": 1000., "variableId": "a", "value": 1000.},
			{"atMs": 1000., "variableId": "a", "value": 2000.},
			{"atMs": 1000., "variableId": "d", "value": 2.},
		} {
			events := []any{event}
			after := at(2412.34, events)
			if (event["value"] == 1000.) != reflect.DeepEqual(late, after) {
				t.Fatalf("no-op or changed value %s %v", method, event)
			}
			if !reflect.DeepEqual(at(400, events), early) || !reflect.DeepEqual(at(1000, events), start) {
				t.Fatalf("%s: input %v rewrote history", method, event)
			}
			if !reflect.DeepEqual(at(2412.34, events), after) {
				t.Fatal("rewind changed trajectory")
			}
			fresh := Simulations{}
			if !reflect.DeepEqual(fresh.State(state, scene, 400, events, &issues, false), early) {
				t.Fatal("cold seek changed history")
			}
		}
		changed := []any{Object{"atMs": 1000., "variableId": "a", "value": 2000.}}
		if x := at(1400, changed).Elements["p"]["x"].(float64); math.Abs(x-1060) > 1e-9 {
			t.Fatal("acceleration interval", x)
		}
		m["events"] = []any{Object{"atMs": 1000., "property": "ax", "value": 2000.}}
		if !reflect.DeepEqual(at(400, nil), early) {
			t.Fatal("authored event changed history")
		}
		if len(issues) != 0 {
			t.Fatal(issues)
		}
	}
}

func TestAnalyticNumericalBoundaries(t *testing.T) {
	scene, m, _ := particleScene("euler")
	m["startMs"], m["speed"] = 75., 1.5
	s, _ := newSolver(m)
	var history []any
	for _, step := range []Object{
		{"atMs": 1017.2, "variableId": "a", "value": -200.},
		{"atMs": 1312., "variableId": "d", "value": .5},
		{"atMs": 1518.2, "variableId": "d", "value": 0.},
		{"atMs": 2060.4, "variableId": "a", "value": -200.},
	} {
		before := step["atMs"].(float64) - .0001
		past, err := s.sample(scene, before, history, false)
		if err != nil {
			t.Fatal(err)
		}
		history = append(history, step)
		future, err := s.sample(scene, 2500, history, true)
		if err != nil {
			t.Fatal(err)
		}
		prior, err := s.sample(scene, before, history, true)
		if err != nil || past.body != prior.body || !reflect.DeepEqual(past.samples, prior.samples) {
			t.Fatalf("prefix changed at %.3f: %+v %+v %v", before, past.body, prior.body, err)
		}
		cold, _ := newSolver(m)
		want, err := cold.sample(scene, 2500, history, false)
		if err != nil || future.body != want.body || !reflect.DeepEqual(future.samples, want.samples) {
			t.Fatal("event checkpoint changed the result")
		}
	}
}

// For any seek time, the suffix of the event log must be unobservable.
// Include controls quantized to the same tick, a non-zero model start,
// branch replacement, warm checkpoints and fractional frames.
func TestSimulationEventPrefixes(t *testing.T) {
	for _, kind := range []string{"particle", "spring", "field"} {
		for _, method := range []string{"euler", "rk4"} {
			t.Run(kind+"/"+method, func(t *testing.T) {
				property := map[string]string{"particle": "ax", "spring": "omega", "field": "spin"}[kind]
				model := Object{"kind": kind, "id": "sim", "integrator": method, "rate": 120., "speed": 1.5, "startMs": 75., "durationMs": 4000., "seed": 91., "trailId": "trail",
					"params": Object{"jitter": 2.}, "initial": Object{"x": 50., "y": -23., "vy": 4.},
					"controls": []any{Object{"variableId": "x", "property": property}, Object{"variableId": "j", "property": "jitter"}}}
				scene := Object{"variables": []any{Object{"id": "x", "initial": 2.}, Object{"id": "j", "initial": 2.}}}
				var log []any
				add := func(ms float64, id string, v float64) {
					log = append(log, Object{"atMs": ms, "variableId": id, "value": v})
				}
				add(320, "j", 0)
				add(615.375, "x", 3)
				add(615.475, "x", 4)
				add(800, "x", 4)
				add(1000, "x", 5)
				add(1456.125, "j", 2)
				add(2143, "x", 1.5)
				add(2840, "j", 0)
				fresh := func() *solver {
					s, err := newSolver(model)
					if err != nil {
						t.Fatal(err)
					}
					return s
				}
				sample := func(s *solver, ms float64, events []any) solution {
					v, err := s.sample(scene, ms, events, true)
					if err != nil {
						t.Fatal(err)
					}
					return v
				}
				warm := fresh()
				sample(warm, 3500, log)
				for _, ms := range []float64{400, 0, 75, 999.999, 615.4, 2020, 1456, 1600, 2142.99, 3463.4, 81.5, 510, 1000, 1437.5, 2143, 601} {
					i := 0
					for i < len(log) && num(obj(log[i])["atMs"], 0) <= ms {
						i++
					}
					want := sample(fresh(), ms, log[:i])
					for _, got := range []solution{sample(warm, ms, log), sample(fresh(), ms, log), sample(warm, ms, log[:i]), sample(warm, ms, log)} {
						if got.body != want.body || got.values != want.values || !reflect.DeepEqual(got.samples, want.samples) {
							t.Fatalf("visible suffix at %vms: got %+v, want %+v", ms, got.body, want.body)
						}
					}
				}
			})
		}
	}
}

// A delayed model keeps its initial field until the start. Floating-point
// tolerance at a tick boundary also must never admit a future input.
func TestInputsRespectExactTimeAtStartAndTick(t *testing.T) {
	m := Object{"kind": "field", "id": "flow", "initial": Object{"x": 10., "y": 4.}, "rate": 120., "startMs": 500., "durationMs": 3000., "controls": []any{Object{"property": "spin", "variableId": "v"}}}
	scene := Object{"variables": []any{Object{"id": "v", "initial": 1.}}}
	before := math.Nextafter(1000, 0)
	after := math.Nextafter(1000, math.Inf(1))
	for _, times := range [][2]float64{{50, 300}, {499, 500}, {before, 1000}, {1000, after}} {
		ms, event := times[0], times[1]
		input := []any{Object{"variableId": "v", "atMs": event, "value": 3.}}
		s, err := newSolver(m)
		if err != nil {
			t.Fatal(err)
		}
		get := func(ms float64, events []any) solution {
			out, err := s.sample(scene, ms, events, true)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		original := get(ms, nil)
		forward := get(2200, input)
		if cur := get(ms, input); cur.values != original.values || cur.body != original.body {
			t.Errorf("future field input at %.17g affected %.17g: spin %v, want %v", event, ms, cur.values[spin], original.values[spin])
		}
		if again := get(2200, input); again.body != forward.body || again.values != forward.values {
			t.Errorf("replaying after %.17g changed the final state", ms)
		}
	}
}

func TestCurveInputScope(t *testing.T) {
	in := func(k string) Object { return Object{"input": k} }
	pair := func(x, y Object) Object { return Object{"op": "add", "args": []any{x, y}} }
	ctx := Context{Input: Object{"x": 99., "t": 101.}}
	ctx.Point = func(id, coord string) (float64, error) {
		v, err := evaluateAt(pair(in("x"), in("t")), ctx, 5.)
		if err != nil {
			return 0, err
		}
		return v.(float64), nil
	}
	v, err := evaluateAt(pair(Object{"pointId": "pt", "coordinate": "x"}, pair(in("x"), in("t"))), ctx, 2.)
	if err != nil || v != 14. {
		t.Fatalf("nested coordinate: %v %v", v, err)
	}
	if ordinary, err := Evaluate(pair(in("x"), in("t")), ctx); err != nil || ordinary != 200. {
		t.Fatal(ordinary, err)
	}
}

func TestNumericExpressionParents(t *testing.T) {
	op := func(id string, v ...any) Object { return Object{"op": id, "args": v} }
	divide := op("div", 1., 0.)
	badNumber := op("sqrt", -1.)
	cond := op("if", op("lt", 1., 2.), op("mul", "3", 2.), divide)
	for _, tc := range []struct {
		expr any
		want any
		err  string
	}{
		{op("add", cond, op("count", []any{"x", "y"})), 8., ""},
		{op("eq", op("sub", 8., 2.), cond), true, ""},
		{op("add", op("dot", op("vec", 1., 2.), op("vec", 3., 4.)), op("norm", op("vec", 3., 4.))), 16., ""},
		{op("mul", op("vx", op("vec", 4., 2.)), op("abs", -3.)), 12., ""},
		{op("add", badNumber, divide), nil, "INVALID_VALUE"},
		{op("mul", divide, badNumber), nil, "DIVIDE_BY_ZERO"},
		{op("add", op("vec", 1., 2.), 0.), nil, "INVALID_NUMBER"},
		{op("add", op("and", true, false), 1.), nil, "INVALID_NUMBER"},
		{op("add", Object{"var": "missing"}, 1.), nil, "MISSING_VALUE"},
	} {
		v, err := Evaluate(tc.expr, Context{})
		if v != tc.want || (err != nil) != (tc.err != "") || err != nil && err.Error() != tc.err {
			t.Fatalf("%v: got %v (%v), want %v (%s)", tc.expr, v, err, tc.want, tc.err)
		}
	}
	var phases []float64
	budget := 5
	expr := op("add", op("sinRad", 1.), op("cosRad", 2.))
	v, err := Evaluate(expr, Context{Budget: &budget, Phases: &phases})
	if err != nil || budget != 0 || v != math.Sin(1)+math.Cos(2) || !reflect.DeepEqual(phases, []float64{1, 2}) {
		t.Fatalf("wrong numeric budget or phase order %v %d %v %v", v, budget, phases, err)
	}
	budget = 4
	if _, err := Evaluate(expr, Context{Budget: &budget}); err == nil || err.Error() != "EXPRESSION_LIMIT" {
		t.Fatal("lost expression limit", err)
	}
}
