package engine

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type Track = store.Track
type Step = store.Step

// Frame is a seekable logical sample. Maps and slices can refer to immutable
// plan data and must be treated as read-only by renderers.
type Frame struct {
	particles   map[string][]particleCue
	State       State               `json:"state"`
	FX          map[string]Object   `json:"fx"`
	Motion      map[string][]Object `json:"motion,omitempty"`
	Layout      Object              `json:"layout,omitempty"`
	Time        float64             `json:"timeMs"`
	Clock       Object              `json:"clock,omitempty"`
	Mix         *Mix                `json:"mix,omitempty"`
	Background  string              `json:"background,omitempty"`
	Spatial     Object              `json:"spatial,omitempty"`
	Layers      Object              `json:"layers,omitempty"`
	Constrained bool                `json:"constrained,omitempty"`
	Continuous  bool                `json:"continuous,omitempty"`
	Quality     float64             `json:"quality,omitempty"`
	Parallax    []float64           `json:"parallax,omitempty"`
	Scale       float64             `json:"viewportScale,omitempty"`
}

func Empty(s State) Frame { return Frame{State: s, FX: map[string]Object{}} }

type snapshot struct{ persistent, shown State }
type cue struct {
	index, start, end int
	spec              Object
	path, look        *Path
	shape             *shapeProgram
}

func makeCue(index, start, end int, a Object) cue {
	mode := str(a["curve"])
	return cue{index: index, start: start, end: end, spec: a, path: NewPath(a["path"], mode), look: NewPath(a["lookPath"], mode), shape: motionShape(a, false)}
}

type timeline struct {
	tracks []*Track
	cues   []cue
	snapshot
	elapsed float64
}
type Deck struct {
	Plan            *Plan
	Width, Height   float64
	lines           []timeline
	ends            []int
	expanded        *Deck
	draft           int
	boundaries      map[int]*boundary
	children        map[string]*Deck
	simulations     Simulations
	projection      projectionMemo
	diagrams        diagramMemo
	charts          map[string]chartMemo
	paintGeneration uint64
	spareNodes      []PaintNode
	crossing        *transitionBase
	prefix          trackPrefix
	origins         map[*Track]sourceRef
}

func NewDeck(p *Plan) *Deck {
	w, h := store.Viewport(p.Doc)
	d := &Deck{Plan: p, Width: w, Height: h, lines: make([]timeline, len(p.Steps)+1), boundaries: map[int]*boundary{}, children: map[string]*Deck{}}
	if slices.ContainsFunc(p.Steps, func(s Step) bool { return len(s.Span) > 0 }) {
		full := *p
		full.Steps = nil
		if len(p.Stops) > 0 {
			full.Stops = []store.Stop{p.Stops[0]}
		}
		d.ends = []int{0}
		for i, st := range p.Steps {
			parts := st.Span
			if len(parts) == 0 {
				parts = []Step{st}
			}
			full.Steps = append(full.Steps, parts...)
			if i+1 < len(p.Stops) {
				for j := range parts {
					stop := p.Stops[i+1]
					stop.Index += j + 1 - len(parts)
					full.Stops = append(full.Stops, stop)
				}
			}
			d.ends = append(d.ends, len(full.Steps))
		}
		d.expanded = NewDeck(&full)
		for i, n := range d.ends {
			d.lines[i] = d.expanded.lines[n]
		}
		return d
	}
	d.lines[0].snapshot = snapshot{p.Base, p.Base}
	// Earlier rows also need future entrance actions. Share one immutable
	// schedule per scene, resetting both the schedule and clock at a page cut.
	start, elapsed := 0, 0
	var cues []cue
	for j, st := range p.Steps {
		i := j + 1
		line := &d.lines[i]
		if st.Transition != nil {
			for k := start; k < i; k++ {
				d.lines[k].cues = cues
			}
			start, elapsed, cues = i, 0, nil
			line.snapshot = snapshot{st.Transition.Base, st.Transition.Base}
		} else {
			line.elapsed = float64(elapsed)
			elapsed += st.Duration
			line.tracks = slices.Clone(st.Tracks)
			slices.SortStableFunc(line.tracks, byStart)
			d.registerSources(i, line.tracks)
			line.snapshot = commitRow(d.lines[j].snapshot, line.tracks)
		}
		for _, m := range st.Motion {
			cues = append(cues, makeCue(i, m.Start, m.End, m.Spec))
		}
	}
	for k := start; k < len(d.lines); k++ {
		d.lines[k].cues = cues
	}
	return d
}
func byStart(a, b *Track) int { return cmp.Compare(a.Start, b.Start) }
func (d *Deck) Child(id string) *Deck {
	if c := d.children[id]; c != nil {
		return c
	}
	p := Subplan(d.Plan, id)
	if p == d.Plan {
		return d
	}
	local := *p
	meta := maps.Clone(Meta(p))
	if meta == nil {
		meta = Object{}
	}
	for _, key := range []string{"x-assets", "x-scenes", "x-tables", "x-variables", "x-links", "x-subplans"} {
		if v := Meta(d.Plan)[key]; v != nil {
			meta[key] = v
		}
	}
	meta["x-sceneId"] = id
	local.Doc = merge(p.Doc, Object{"meta": meta})
	c := NewDeck(&local)
	d.children[id] = c
	return c
}

func (d *Deck) State(index int) State     { return d.lines[max(0, min(len(d.lines)-1, index))].shown }
func (d *Deck) Elapsed(index int) float64 { return d.lines[max(0, min(len(d.lines)-1, index))].elapsed }
func (d *Deck) Tracks(index int) []*Track { return d.lines[max(0, min(len(d.lines)-1, index))].tracks }
func (d *Deck) localIndex(i int) int      { _, index := Address(d.Plan, i); return index }
func (d *Deck) step(i int) Step {
	if i < 1 || i > len(d.Plan.Steps) {
		return Step{}
	}
	return d.Plan.Steps[i-1]
}
func fullDuration(s Step) float64 {
	if s.Window != nil {
		return float64(s.Window.Total)
	}
	return float64(s.Duration)
}
func commitRow(prev snapshot, tracks []*Track) snapshot {
	if len(tracks) == 0 {
		return prev
	}
	// Only track history has been filtered for audience export. Never read
	// the compiler's private P/S snapshots in the offline player.
	next := prev
	changed, shown := false, false
	for _, t := range tracks {
		if !t.Temp && t.Action != "restore" {
			if !changed {
				next.persistent = fork(prev.persistent)
				changed = true
			}
			commit(&next.persistent, t, prev.persistent)
		}
		if !shown {
			next.shown = fork(prev.shown)
			shown = true
		}
		commit(&next.shown, t, next.persistent)
	}
	return next
}
func get(s State, id string) Object {
	if id == "" {
		return s.Camera
	}
	return s.Elements[id]
}
func write(s *State, id string, data Object, reset *State) {
	o := get(*s, id)
	out := store.With(o, data)
	if style := obj(data["style"]); style != nil {
		if truth(o["x-role"]) && has(o, "x-styleSources") {
			sources := merge(obj(o["x-styleSources"]), nil)
			for k := range style {
				if reset == nil {
					sources[k] = "step"
				} else {
					copyFields(sources, obj(reset.Elements[id]["x-styleSources"]), k)
				}
			}
			out["x-styleSources"] = sources
		}
		if reset != nil && reset.Elements[id]["style"] == nil && len(obj(out["style"])) == 0 {
			delete(out, "style")
		}
	}
	if reset != nil {
		for k, v := range data {
			if v == nil {
				delete(out, k)
			}
		}
	}
	if id == "" {
		s.Camera = out
	} else {
		s.Elements[id] = out
	}
}
func commit(s *State, t *Track, reset State) {
	switch t.Action {
	case "create":
		if s.Elements == nil {
			s.Elements = map[string]Object{}
		}
		s.Elements[t.ID] = t.Patch
		s.Order = append(s.Order[:len(s.Order):len(s.Order)], t.ID)
	case "delete":
		delete(s.Elements, t.ID)
		if i := slices.Index(s.Order, t.ID); i >= 0 {
			s.Order = append(s.Order[:i:i], s.Order[i+1:]...)
		}
	case "restore":
		write(s, t.ID, t.Patch, &reset)
	default:
		write(s, t.ID, t.Patch, nil)
	}
}

var fieldDefaults = Object{"z": 0., "rotateX": 0., "rotateY": 0., "rotateZ": 0., "pivotX": 0., "pivotY": 0., "opacity": 1., "scale": 1., "visible": true}

func interpolate(a, b Object, r float64, style bool) Object {
	return interpolateInto(Object{}, a, b, r, style)
}
func interpolateInto(result, a, b Object, r float64, style bool) Object {
	for k, w := range b {
		v := a[k]
		if !style {
			if k == "style" {
				result[k] = interpolate(obj(v), obj(w), r, true)
				continue
			}
			v, w = or(v, fieldDefaults[k]), or(w, fieldDefaults[k])
		}
		if number(v) && number(w) {
			result[k] = mix(num(v, 0), num(w, 0), r)
		} else if style && strings.HasPrefix(str(v), "#") && strings.HasPrefix(str(w), "#") {
			result[k] = ColorMix(str(v), str(w), r)
		}
	}
	return result
}

func offsets(dst Object, dir string, d float64) {
	x, y := 0., 0.
	switch dir {
	case "left":
		x = -d
	case "right":
		x = d
	case "up":
		y = -d
	case "down":
		y = d
	}
	dst["dx"], dst["dy"] = x, y
}

func animate(f *Frame, t *Track, ms float64) {
	raw := (ms - float64(t.Start)) / float64(t.End-t.Start)
	name := str(t.Anim["ease"])
	if name == "" {
		name = "inOutQuad"
		if t.Action == "camera" {
			name = "outCubic"
		}
	}
	r := Ease(name, raw)
	s := &f.State
	// A numeric morph needs a single new element map, and no separate
	// effects or patch maps. Style interpolation also carries provenance,
	// so use the general write path for those updates.
	if t.Action == "update" && t.Anim["type"] == "morph" && !has(t.Patch, "style") {
		if src := s.Elements[t.ID]; src != nil {
			s.Elements[t.ID] = interpolateInto(maps.Clone(src), src, t.Patch, r, false)
			return
		}
	}
	v := f.FX[t.ID]
	if v == nil {
		v = Object{}
		f.FX[t.ID] = v
	}
	switch t.Action {
	case "restore", "update", "camera":
		write(s, t.ID, interpolate(get(*s, t.ID), t.Patch, r, false), nil)
		if t.Action == "restore" && has(t.Patch, "visible") {
			write(s, t.ID, Object{"visible": true}, nil)
			v["alpha"] = r
			if t.Patch["visible"] == false {
				v["alpha"] = 1 - r
			}
		}
	}
	q := 1 - r
	if t.Action == "create" || t.Action == "show" {
		q = r
	}
	switch t.Anim["type"] {
	case "fade":
		v["alpha"] = q
	case "scale":
		v["scale"] = q
	case "draw":
		v["draw"] = q
	case "slide":
		offsets(v, str(or(t.Anim["direction"], "left")), 32*(1-q))
	case "highlight":
		v["scale"] = 1 + .08*math.Sin(math.Pi*raw)
	case "spawnFrom":
		v["spawn"], v["progress"] = t, r
	}
}

// Seek and reverse playback always choose the prefix from the requested
// time. An in-flight track ends the prefix, even if a shorter, later track
// has completed. This preserves write ordering for overlapping edits.
type trackPrefix struct {
	row, count int
	state      State
}

func (d *Deck) committed(i int, ms float64, tracks []*Track) (State, []*Track) {
	start := d.lines[i-1].shown
	n := 0
	for _, t := range tracks {
		if ms < float64(t.Start) || ms < float64(t.End) {
			break
		}
		n++
	}
	if n < 8 {
		return start, tracks
	}
	p := &d.prefix
	if p.row != i || p.count != n {
		state := fork(start)
		for _, t := range tracks[:n] {
			commit(&state, t, d.lines[i].persistent)
		}
		*p = trackPrefix{i, n, state}
	}
	return p.state, tracks[n:]
}

func (d *Deck) raw(i int, ms float64, before *Track) Frame {
	line, st := &d.lines[i], d.step(i)
	if d.prefix.row != i {
		d.prefix = trackPrefix{}
	}
	if st.Transition == nil {
		d.crossing = nil
	}
	if i == 0 || before == nil && i != d.draft && ms >= fullDuration(st) {
		return Empty(line.shown)
	}
	if st.Transition != nil {
		return d.crossPage(i, ms, nil)
	}
	prev := d.lines[i-1]
	start, tracks := prev.shown, line.tracks
	if before == nil && d.draft == 0 && len(tracks) >= 8 {
		start, tracks = d.committed(i, ms, tracks)
	}
	f := Empty(fork(start))
	for _, t := range tracks {
		if t == before || ms < float64(t.Start) {
			break
		}
		if ms >= float64(t.End) {
			commit(&f.State, t, line.persistent)
			continue
		}
		switch t.Action {
		case "create", "show", "reparent":
			commit(&f.State, t, prev.persistent)
		}
		animate(&f, t, ms)
	}
	return f
}

func (d *Deck) pose(i int, ms float64, f Frame) Frame {
	line := d.lines[i]
	if len(line.cues) > 0 {
		type sampleKey struct {
			id string
			t  float64
		}
		var memo map[sampleKey]Object
		depth := 0
		var delayed func(string, float64) Object
		delayed = func(id string, t float64) Object {
			if depth >= 64 {
				return nil
			}
			k := sampleKey{id, t}
			if saved, ok := memo[k]; ok {
				return saved
			}
			if memo == nil {
				memo = make(map[sampleKey]Object)
			}
			depth++
			pose := d.motion(d.raw(i, t, nil), line.cues, i, t, delayed, id)
			depth--
			memo[k] = pose.State.Elements[id]
			return memo[k]
		}
		f = d.motion(f, line.cues, i, ms, delayed, "")
	}
	st := d.step(i)
	f.Time = line.elapsed
	if st.Window != nil {
		f.Time -= float64(st.Window.Offset)
	}
	if st.Transition == nil {
		f.Time += min(ms, fullDuration(st))
	}
	return constrain(f, d.localIndex(i), d.Width, d.Height)
}

func (d *Deck) Sample(i int, ms float64) Frame { return d.sample(i, ms, nil) }
func (d *Deck) sample(i int, ms float64, before *Track) Frame {
	i = max(0, min(i, len(d.lines)-1))
	if math.IsNaN(ms) || ms < 0 {
		ms = 0
	}
	if d.expanded != nil {
		k := 0
		if i > 0 {
			k = d.ends[i-1] + 1
		}
		for k < d.ends[i] && ms >= Duration(d.expanded.Plan, k) {
			ms -= Duration(d.expanded.Plan, k)
			k++
		}
		return d.expanded.sample(k, ms, before)
	}
	st := d.step(i)
	if st.Hold > 0 && before == nil {
		ms = min(ms, float64(st.Duration-st.Hold))
	}
	offset := 0.
	if w := st.Window; w != nil {
		offset = float64(w.Offset)
		if before == nil {
			ms = offset + min(ms, float64(st.Duration))
			i = min(len(d.lines)-1, i+w.Ahead)
		}
	}
	f := d.raw(i, ms, before)
	if cur := d.step(i); cur.Transition != nil && ms < float64(cur.Duration) {
		return f
	}
	f = d.pose(i, ms, f)
	length := float64(st.Duration)
	if st.Transition != nil {
		length = 0
	}
	total := length
	if st.Window != nil {
		total = float64(st.Window.Total)
	}
	local := clamp(ms, 0, total)
	step := clamp(local-offset, 0, length)
	f.Clock = Object{"sceneMs": f.Time, "stepMs": step, "localMs": local, "progress": local / max(1, total), "stepProgress": step / max(1, length)}
	return f
}

// Draft evaluates an editor override without mutating the compiled plan.
func (d *Deck) Draft(i int, ms float64, changes []any) Frame {
	if i < 1 || i >= len(d.lines) || len(changes) == 0 {
		return d.Sample(i, ms)
	}
	if d.expanded != nil {
		k := d.ends[i-1] + 1
		for k < d.ends[i] && ms >= Duration(d.expanded.Plan, k) {
			ms -= Duration(d.expanded.Plan, k)
			k++
		}
		return d.expanded.Draft(k, ms, changes)
	}
	target := i
	if w := d.step(i).Window; w != nil {
		target += w.Ahead
	}
	if target >= len(d.lines) {
		return d.Sample(i, ms)
	}
	edits, ops := Object{}, Object{}
	for _, v := range changes {
		e := obj(v)
		m := edits
		if truth(e["op"]) {
			m = ops
		}
		m[str(e["id"])] = e
	}
	alt := *d
	alt.lines = slices.Clone(d.lines)
	alt.draft = target
	alt.boundaries = maps.Clone(d.boundaries)
	l := &alt.lines[target]
	l.cues = nil
	l.tracks = nil
	for _, c := range d.lines[target].cues {
		if e := obj(edits[str(c.spec["id"])]); c.index == target && e != nil {
			if truth(e["skip"]) {
				continue
			}
			c = makeCue(target, int(num(e["start"], float64(c.start))), int(num(e["end"], float64(c.end))), merge(c.spec, obj(e["spec"])))
		}
		l.cues = append(l.cues, c)
	}
	slices.SortStableFunc(l.cues, func(a, b cue) int {
		if a.index != b.index {
			return cmp.Compare(a.index, b.index)
		}
		return cmp.Compare(a.start, b.start)
	})
	for _, v := range d.lines[target].tracks {
		if e := obj(ops[v.OpID]); e != nil {
			if truth(e["skip"]) {
				continue
			}
			t := *v
			t.Start, t.End = int(num(e["start"], float64(t.Start))), int(num(e["end"], float64(t.End)))
			v = &t
		}
		l.tracks = append(l.tracks, v)
	}
	slices.SortStableFunc(l.tracks, byStart)
	return alt.Sample(i, ms)
}
