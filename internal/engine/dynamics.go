package engine

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const (
	omega = iota
	damping
	spin
	radial
	drag
	ax
	ay
	jitter
)

var properties = [...]string{"omega", "damping", "spin", "radial", "drag", "ax", "ay", "jitter"}

type params [len(properties)]float64
type body struct{ x, y, vx, vy float64 }
type change struct {
	tick  int
	at    float64
	key   int
	value float64
}
type checkpoint struct {
	tick, cursor int
	p            body
	values       params
	// Beginning of the current constant-acceleration interval. Persist its
	// exact origin with a checkpoint so seeking does not introduce roundoff.
	origin body
	since  int
}
type tracePoint struct {
	p body
	t float64
}
type solution struct {
	body
	samples    []tracePoint
	seconds    float64
	values     params
	from, tick int
	analytic   bool
}

func startBody(m Object) body {
	a := obj(m["initial"])
	return body{num(a["x"], 0), num(a["y"], 0), num(a["vx"], 0), num(a["vy"], 0)}
}

// The integer counter is the fixed simulation tick, independent of frame
// rate, RK stages, skipped frames or whether we reached this time by seeking.
func noise(seed uint32, k int) float64 {
	n := seed + uint32(k+1)*0x9e3779b9
	n = (n ^ (n >> 16)) * 0x21f0aaad
	n = (n ^ (n >> 15)) * 0x735a2d97
	return float64(n^(n>>15))/2147483648 - 1
}

type solver struct {
	model                        Object
	rate, speed, start, duration float64
	stride, period               int
	seed                         uint32
	field, spring, euler, trace  bool
	changes                      []change
	stops                        map[int]bool
	points                       map[int]body
	checkpoints                  map[int]checkpoint
	last                         checkpoint
	base                         params
}

func (s *solver) advance(b body, p params, tick int, h float64) body {
	var nx, ny, stiffness float64
	if p[jitter] != 0 {
		nx = noise(s.seed, tick*2) * p[jitter]
		ny = noise(s.seed, tick*2+1) * p[jitter]
	}
	friction := p[drag]
	if s.spring {
		friction = 2 * p[damping] * p[omega]
		stiffness = p[omega] * p[omega]
	} else {
		nx += p[ax]
		ny += p[ay]
	}
	slope := func(x, y, vx, vy float64) body {
		if s.field {
			return body{p[spin]*y - p[radial]*x + nx, -p[spin]*x - p[radial]*y + ny, 0, 0}
		}
		return body{vx, vy, nx - stiffness*x - friction*vx, ny - stiffness*y - friction*vy}
	}
	k1 := slope(b.x, b.y, b.vx, b.vy)
	if s.euler {
		// Symplectic Euler for a second-order system, explicit Euler for a flow.
		vx, vy := b.vx+h*k1.vx, b.vy+h*k1.vy
		x, y := vx, vy
		if s.field {
			x, y = k1.x, k1.y
		}
		return body{b.x + h*x, b.y + h*y, vx, vy}
	}
	stage := func(k body, dt float64) body {
		return slope(b.x+dt*k.x, b.y+dt*k.y, b.vx+dt*k.vx, b.vy+dt*k.vy)
	}
	k2 := stage(k1, h/2)
	k3 := stage(k2, h/2)
	k4 := stage(k3, h)
	return body{
		b.x + h/6*(k1.x+2*k2.x+2*k3.x+k4.x),
		b.y + h/6*(k1.y+2*k2.y+2*k3.y+k4.y),
		b.vx + h/6*(k1.vx+2*k2.vx+2*k3.vx+k4.vx),
		b.vy + h/6*(k1.vy+2*k2.vy+2*k3.vy+k4.vy),
	}
}

func newSolver(m Object) (*solver, error) {
	s := &solver{model: m, rate: num(m["rate"], 120), speed: num(m["speed"], 1),
		start: num(m["startMs"], 0), duration: num(m["durationMs"], 10000), seed: uint32(num(m["seed"], 1)),
		field: m["kind"] == "field", spring: m["kind"] == "spring", euler: m["integrator"] == "euler",
		trace: truth(m["trailId"]) || truth(m["plotId"]), stops: map[int]bool{}, points: map[int]body{}, checkpoints: map[int]checkpoint{}}
	s.period = int(num(m["checkpointTicks"], math.Floor(s.rate/2)))
	count := s.ticks(s.duration)
	if !(count > 0 && count <= 28800.00001 && s.period >= 6 && s.rate > 0 && s.duration > 0) {
		return nil, errLimit
	}
	s.stride = max(1, int(math.Ceil(count/480)))
	for _, t := range list(m["stopsMs"]) {
		s.stops[int(math.Floor(s.ticks(num(t, 0)-s.start)))] = true
	}
	return s, nil
}
func (s *solver) ticks(ms float64) float64 { return ms * s.speed * s.rate / 1000 }

// Round at the actual boundary on the scene clock. An epsilon in the
// comparison would let the next representable instant affect the previous
// one, especially when changing the force law just after an exact tick.
func (s *solver) instant(tick int) float64 {
	return s.start + float64(tick)*1000/(s.rate*s.speed)
}

func (s *solver) completed(ms, pos float64) int {
	n := int(math.Floor(pos))
	if n > 0 && s.instant(n) > ms {
		return n - 1
	}
	if s.instant(n+1) <= ms {
		return n + 1
	}
	return n
}

func (s *solver) firstTick(at float64) int {
	if at <= s.start {
		return 0
	}
	n := s.completed(at, s.ticks(at-s.start))
	if s.instant(n) < at {
		n++
	}
	return n
}

func (s *solver) prepare(scene Object, inputs []any) error {
	values := params{omega: 4, damping: .12, spin: 1}
	for i, key := range properties {
		if v := obj(s.model["params"])[key]; v != nil {
			if !store.ValidSimulationParameter(key, v) {
				return errParameter
			}
			values[i] = num(v, 0)
		}
	}
	var events []change
	add := func(at float64, key string, v any) error {
		if at > s.start+s.duration {
			return nil
		}
		ix := slices.Index(properties[:], key)
		if ix < 0 || !store.ValidSimulationParameter(key, v) || !finite(at) {
			return errParameter
		}
		tick := s.firstTick(at)
		events = append(events, change{tick, at, ix, num(v, 0)})
		return nil
	}
	for _, row := range list(s.model["events"]) {
		e := obj(row)
		if err := add(num(e["atMs"], 0), str(e["property"]), e["value"]); err != nil {
			return err
		}
	}
	for _, link := range list(s.model["controls"]) {
		b := obj(link)
		key, id := str(b["property"]), str(b["variableId"])
		if v := find(scene, "variables", id); v != nil {
			ix := slices.Index(properties[:], key)
			if ix < 0 || !store.ValidSimulationParameter(key, v["initial"]) {
				return errParameter
			}
			values[ix] = num(v["initial"], 0)
		}
		for _, row := range inputs {
			e := obj(row)
			if e["variableId"] == id {
				if err := add(max(s.start, num(e["atMs"], 0)), key, e["value"]); err != nil {
					return err
				}
			}
		}
	}
	if s.base != values || len(s.checkpoints) == 0 {
		clear(s.checkpoints)
		clear(s.points)
		s.base = values
		s.changes = nil
		s.last = checkpoint{p: startBody(s.model), origin: startBody(s.model), values: values}
		s.checkpoints[0] = s.last
		s.points[0] = s.last.p
	}
	slices.SortStableFunc(events, func(a, b change) int { return cmp.Compare(a.at, b.at) })
	// Collapse simultaneous writes before comparing the effective history.
	// A repeated setting must not split an exact interval or evict a checkpoint.
	effective := events[:0]
	p := values
	for i := 0; i < len(events); {
		at := events[i].tick
		q := p
		for i < len(events) && events[i].tick == at {
			e := events[i]
			q[e.key] = e.value
			i++
		}
		for key, v := range q {
			if p[key] != v {
				effective = append(effective, change{tick: at, key: key, value: v})
			}
		}
		p = q
	}
	events = effective
	k := 0
	for k < len(events) && k < len(s.changes) {
		a, b := s.changes[k], events[k]
		if a.tick != b.tick || a.key != b.key || a.value != b.value {
			break
		}
		k++
	}
	if k < len(s.changes) || k < len(events) {
		after := math.MaxInt
		if k < len(s.changes) {
			after = s.changes[k].tick
		}
		if k < len(events) {
			after = min(after, events[k].tick)
		}
		// A snapshot at tick n is the endpoint of n-1, before inputs on n.
		for n := range s.checkpoints {
			if n > after {
				delete(s.checkpoints, n)
			}
		}
		for n := range s.points {
			if n > after {
				delete(s.points, n)
			}
		}
		if s.last.tick > after {
			s.last = s.checkpoints[0]
		}
		s.changes = events
	}
	return nil
}

func (s *solver) ballistic(p params) bool {
	return s.model["kind"] == "particle" && p[drag] == 0 && p[jitter] == 0
}
func accelerated(p body, a params, t float64) body {
	return body{p.x + p.vx*t + .5*a[ax]*t*t, p.y + p.vy*t + .5*a[ay]*t*t, p.vx + a[ax]*t, p.vy + a[ay]*t}
}
func (s *solver) sample(scene Object, ms float64, inputs []any, stop bool) (solution, error) {
	var out solution
	elapsed := clamp(ms-s.start, 0, s.duration)
	pos := s.ticks(elapsed)
	if !finite(pos) {
		return out, errors.New("INVALID_CLOCK")
	}
	if err := s.prepare(scene, inputs); err != nil {
		return out, err
	}
	out.tick = s.completed(min(ms, s.start+s.duration), pos)
	out.seconds = elapsed * s.speed / 1000
	if s.trace {
		out.samples = make([]tracePoint, 0, int(pos)/s.stride+2)
	}
	if s.ballistic(s.base) && (ms < s.start || len(s.changes) == 0 || s.changes[0].tick > out.tick) {
		// Fast path for the unchanged prefix, including a rewind after an edit.
		p := startBody(s.model)
		at := func(t float64) body { return accelerated(p, s.base, t) }
		out.analytic = true
		out.from = out.tick
		out.values = s.base
		out.body = at(out.seconds)
		if s.trace {
			for i := 0; float64(i) < pos-1e-9; i += s.stride {
				t := float64(i) / s.rate
				out.samples = append(out.samples, tracePoint{at(t), t})
			}
			out.samples = append(out.samples, tracePoint{out.body, out.seconds})
		}
		return out, nil
	}
	c := s.last
	if c.tick > out.tick {
		c = s.checkpoints[0]
	}
	if c.tick < out.tick {
		for i := out.tick - out.tick%s.period; i > c.tick; i -= s.period {
			if saved, ok := s.checkpoints[i]; ok {
				c = saved
				break
			}
		}
		for i := out.tick; i > c.tick && i > out.tick-s.period; i-- {
			if saved, ok := s.checkpoints[i]; ok {
				c = saved
				break
			}
		}
	}
	out.from = c.tick
	consume := func() {
		for c.cursor < len(s.changes) && s.changes[c.cursor].tick <= c.tick {
			e := s.changes[c.cursor]
			c.cursor++
			c.values[e.key] = e.value
			if e.key == ax || e.key == ay || e.key == drag || e.key == jitter {
				c.origin, c.since = c.p, c.tick
			}
		}
	}
	for c.tick < out.tick {
		consume()
		// The force law on this interval determines the solution. Never
		// select an integrator for all time from the existence of an event.
		if s.ballistic(c.values) {
			c.p = accelerated(c.origin, c.values, float64(c.tick+1-c.since)/s.rate)
		} else {
			c.p = s.advance(c.p, c.values, c.tick, 1/s.rate)
		}
		c.tick++
		if !(math.Abs(c.p.x) <= 1e7 && math.Abs(c.p.y) <= 1e7) {
			return solution{}, errors.New("SIMULATION_OUT_OF_BOUNDS")
		}
		if s.trace && c.tick%s.stride == 0 {
			s.points[c.tick] = c.p
		}
		if c.tick%s.period == 0 || s.stops[c.tick] {
			s.checkpoints[c.tick] = c
		}
	}
	s.last = c
	if stop && len(s.stops) < 256 {
		s.stops[c.tick] = true
		s.checkpoints[c.tick] = c
	}
	// A delay clamps position to zero, but controls on tick zero only
	// become effective once the simulation actually starts.
	if ms >= s.start {
		consume()
	}
	// Fractional frame projections are never fed back into a fixed tick.
	if s.ballistic(c.values) {
		out.analytic = true
		t := out.seconds - float64(c.since)/s.rate
		if t > 0 {
			c.p = accelerated(c.origin, c.values, t)
		}
	} else if pos > float64(c.tick)+1e-9 {
		c.p = s.advance(c.p, c.values, c.tick, (pos-float64(c.tick))/s.rate)
	}
	if s.field {
		c.p.vx = c.values[spin]*c.p.y - c.values[radial]*c.p.x
		c.p.vy = -c.values[spin]*c.p.x - c.values[radial]*c.p.y
	}
	out.body = c.p
	out.values = c.values
	if s.trace {
		for i := 0; float64(i) < pos-1e-9; i += s.stride {
			out.samples = append(out.samples, tracePoint{s.points[i], float64(i) / s.rate})
		}
		out.samples = append(out.samples, tracePoint{c.p, out.seconds})
	}
	return out, nil
}

// Simulations live only as long as an immutable plan. The cache is never
// part of an exported document, an undo record or a presenter snapshot.
type Simulations struct{ byScene map[string]map[string]*solver }

type vertex struct {
	x, y        float64
	move, close bool
}

func xy(x, y float64) vertex { return vertex{x: x, y: y} }
func localPoints(box Object, pts []vertex) []any {
	out := make([]any, len(pts))
	x, y, w, h := num(box["x"], 0), num(box["y"], 0), num(box["w"], 1), num(box["h"], 1)
	for i, p := range pts {
		v := Object{"x": (p.x - x) / w, "y": (p.y - y) / h}
		if p.move {
			v["move"] = true
		}
		if p.close {
			v["close"] = true
		}
		out[i] = v
	}
	return out
}
func merge(base, patch Object) Object {
	v := maps.Clone(base)
	if v == nil {
		v = Object{}
	}
	maps.Copy(v, patch)
	return v
}
func fork(state State) State {
	state.Elements = maps.Clone(state.Elements)
	return state
}

func (cache *Simulations) State(state State, scene Object, ms float64, inputs []any, issues *[]string, stop bool) State {
	rows := list(scene["simulations"])
	if len(rows) == 0 {
		return state
	}
	if cache.byScene == nil {
		cache.byScene = map[string]map[string]*solver{}
	}
	sid := str(scene["id"])
	solvers := cache.byScene[sid]
	if solvers == nil {
		solvers = map[string]*solver{}
		cache.byScene[sid] = solvers
	}
	next := fork(state)
	update := func(id string, patch Object) {
		if node := next.Elements[id]; node != nil {
			next.Elements[id] = merge(node, patch)
		}
	}
	path := func(id string, pts []vertex, view Object) {
		node := state.Elements[id]
		if node == nil {
			return
		}
		if len(pts) < 2 {
			update(id, Object{"visible": false})
			return
		}
		x, y, r, b := pts[0].x, pts[0].y, pts[0].x, pts[0].y
		for _, p := range pts {
			x = min(x, p.x)
			y = min(y, p.y)
			r = max(r, p.x)
			b = max(b, p.y)
		}
		x, y = num(view["x"], x), num(view["y"], y)
		box := Object{"x": x, "y": y, "w": max(.1, num(view["w"], r-x)), "h": max(.1, num(view["h"], b-y))}
		box["shape"] = "polyline"
		box["x-appearance"] = merge(obj(node["x-appearance"]), Object{"geometry": Object{"generated": true, "closed": false, "points": localPoints(box, pts)}})
		update(id, box)
	}
	for _, row := range rows {
		m := obj(row)
		id, target := str(m["id"]), str(m["targetId"])
		node := state.Elements[target]
		if node == nil {
			continue
		}
		var sample solution
		var err error
		s := solvers[id]
		if s == nil {
			s, err = newSolver(m)
			solvers[id] = s
		}
		if err == nil {
			sample, err = s.sample(scene, ms, inputs, stop)
		}
		origin, initial := obj(m["origin"]), startBody(m)
		w, h := num(node["w"], 0), num(node["h"], 0)
		ox := num(origin["x"], num(node["x"], 0)+w/2-initial.x)
		oy := num(origin["y"], num(node["y"], 0)+h/2-initial.y)
		x, y := ox+sample.x, oy+sample.y
		if err == nil && !(math.Abs(x) <= 1e7 && math.Abs(y) <= 1e7) {
			err = errors.New("SIMULATION_OUT_OF_BOUNDS")
		}
		if err != nil {
			*issues = append(*issues, err.Error()+" "+id)
			for _, key := range []string{"coilId", "trailId", "plotId", "readoutId"} {
				if id := str(m[key]); id != "" {
					update(id, Object{"visible": false})
				}
			}
			continue
		}
		update(target, Object{"x": x - w/2, "y": y - h/2})
		if id := str(m["trailId"]); id != "" {
			pts := make([]vertex, len(sample.samples))
			for i, v := range sample.samples {
				pts[i] = xy(ox+v.p.x, oy+v.p.y)
			}
			path(id, pts, nil)
		}
		if id := str(m["plotId"]); id != "" && state.Elements[id] != nil {
			plot := state.Elements[id]
			limit := s.duration * s.speed / 1000
			extent := num(m["plotRange"], max(1, math.Abs(initial.x)*1.2))
			pts := make([]vertex, len(sample.samples))
			for i, v := range sample.samples {
				pts[i] = xy(num(plot["x"], 0)+v.t/limit*num(plot["w"], 0), num(plot["y"], 0)+num(plot["h"], 0)*(1-v.p.x/extent)/2)
			}
			path(id, pts, plot)
		}
		if id := str(m["coilId"]); id != "" {
			a := obj(m["anchor"])
			ax, ay := num(a["x"], ox-260), num(a["y"], oy)
			dx, dy := x-ax, y-ay
			d := max(1, math.Hypot(dx, dy))
			width := min(15, d/9)
			coil := make([]vertex, 27)
			coil[0] = xy(ax, ay)
			coil[26] = xy(x, y)
			for i := 0; i <= 24; i++ {
				t, offset := .05+.9*float64(i)/24, width
				if i == 0 || i == 24 {
					offset = 0
				} else if i%2 == 0 {
					offset = -width
				}
				coil[i+1] = xy(ax+t*dx-dy*offset/d, ay+t*dy+dx*offset/d)
			}
			path(id, coil, nil)
		}
		if id := str(m["readoutId"]); id != "" {
			update(id, Object{"content": fmt.Sprintf("t = %.2f s     x = %.1f px     y = %.1f px", sample.seconds, sample.x, sample.y)})
		}
	}
	return next
}
