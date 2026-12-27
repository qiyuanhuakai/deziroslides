package recording

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func problem(code string, ids ...string) *store.Problem {
	return &store.Problem{Code: code, Path: "/recordings", IDs: ids}
}

type Stop struct {
	State presenter.State
	Index int
}
type Segment struct {
	Visit  Visit
	Poses  map[int]Stop
	Faults []Fault
}

// Fault identifies the broken pose within a visit, including its half-open
// video interval. Ink and laser samples do not interrupt source motion.
type Fault struct {
	Event int
	Code  string
	End   float64
}
type Replay struct {
	Segments []Segment
	Starts   []float64
	Duration float64
	Issues   []store.Problem
}

// Select a continuous range of visits, never a set of unique page numbers.
// IDs can also be used for an exact visit.
func Select(t Take, selection string) (Take, error) {
	if selection == "" || selection == "all" {
		return t, nil
	}
	if i := slices.IndexFunc(t.Visits, func(v Visit) bool { return v.ID == selection }); i >= 0 {
		t.Visits = t.Visits[i : i+1]
		return t, nil
	}
	a, b, many := strings.Cut(selection, "-")
	if !many {
		b = a
	}
	from, e1 := strconv.Atoi(a)
	to, e2 := strconv.Atoi(b)
	if e1 != nil || e2 != nil || from < 1 || to < from || to > len(t.Visits) {
		return t, problem("INVALID_VISITS", selection)
	}
	t.Visits = t.Visits[from-1 : to]
	return t, nil
}
func locate(plan *store.Plan, a Address, local O) (index int, duration float64, code string) {
	occurrence := a.Occurrence
	index = -1
	for i, stop := range plan.Stops {
		if stop.SceneID != a.SceneID || stop.SlideID != a.SlideID || stop.StepID != a.StepID {
			continue
		}
		if occurrence == 0 {
			index = i
			break
		}
		occurrence--
	}
	if index < 0 {
		return -1, 0, "RECORDING_STOP_MISSING"
	}
	duration = float64(plan.At(index).Duration)
	if local == nil {
		return index, duration, ""
	}
	aux := store.Obj(store.Obj(plan.Doc["meta"])["x-subplans"])
	if a.LocalID != "" {
		sub, _ := aux[a.LocalID].(*store.Plan)
		if sub == nil || sub.Index(a.LocalStep) < 0 {
			return -1, 0, "RECORDING_JUMP_MISSING"
		}
		step := sub.Index(a.LocalStep)
		local["sceneId"], local["step"] = a.LocalID, step
		duration = float64(sub.At(step).Duration)
	} else {
		local["sceneId"], local["step"] = a.SceneID, plan.Stops[index].Index
	}
	info := store.Obj(store.Obj(store.Obj(plan.Doc["meta"])["x-scenes"])[store.Str(local["sceneId"])])
	for id, raw := range store.Obj(local["columns"]) {
		col := store.Obj(raw)
		scene := store.Str(col["sceneId"])
		sub, _ := aux[scene].(*store.Plan)
		row := store.Find(info, "views", id)
		if sub == nil || row == nil || store.Str(row["sceneId"]) != scene {
			return -1, 0, "RECORDING_VIEW_MISSING"
		}
		key, ok := a.Columns[id]
		step := sub.Index(key)
		if !ok || step < 0 {
			return -1, 0, "RECORDING_STOP_MISSING"
		}
		col["step"] = step
		if store.Obj(local["soloClock"])["viewId"] == id {
			duration = float64(sub.At(step).Duration)
		}
	}
	if stage := store.Str(local["stageId"]); stage != "" && store.Find(info, "stages", stage) == nil && len(store.List(info["stages"])) > 0 {
		return -1, 0, "RECORDING_VIEW_MISSING"
	}
	return index, duration, ""
}
func resolvePose(plan *store.Plan, p *Pose, cache sourceCache) (Stop, string) {
	s := presenter.State{Position: p.Position, Duration: p.Duration, Status: p.Status, Direction: p.Direction, View: p.View, Blackout: p.Blackout, Tool: "pointer", ClipID: p.Clip, ClipMS: p.ClipTime, ClipPlaying: p.ClipPlaying}
	if p.Explore != nil {
		s.Explore = store.Copy(p.Explore)
		if store.Obj(s.Explore["local"]) == nil {
			return Stop{}, "INVALID_RECORDING"
		}
	}
	i, dur, issue := locate(plan, p.Address, store.Obj(s.Explore["local"]))
	if issue != "" {
		return Stop{}, issue
	}
	if key := plan.ID(i); key != "" {
		s.Step = &key
	}
	if s.Explore != nil {
		s.Explore["index"] = i
		stack := store.List(s.Explore["stack"])
		if len(stack) != len(p.Stack) {
			return Stop{}, "RECORDING_JUMP_MISSING"
		}
		for j, item := range stack {
			ref := store.Obj(item)
			if ref == nil || store.Obj(ref["local"]) == nil {
				return Stop{}, "RECORDING_JUMP_MISSING"
			}
			idx, _, code := locate(plan, p.Stack[j], store.Obj(ref["local"]))
			if code != "" {
				return Stop{}, "RECORDING_JUMP_MISSING"
			}
			ref["index"] = idx
		}
	}
	if p.Position < 0 || p.Duration < 0 || p.Position > p.Duration+1 || s.View.Zoom < 0 || s.View.Zoom > 32 {
		return Stop{}, "INVALID_RECORDING"
	}
	if code := p.checkSource(cache.stamp(activeAddress(p).key(plan, i))); code != "" {
		return Stop{}, code
	}
	if s.Status == "idle" && math.Abs(s.Position-s.Duration) < 1 && store.Obj(s.Explore["local"])["soloClock"] == nil {
		s.Position, s.Duration = dur, dur
	}
	return Stop{Index: i, State: s}, ""
}
func Resolve(plan *store.Plan, t Take) *Replay {
	r := &Replay{}
	cache := sourceCache{}
	for _, v := range t.Visits {
		seg := Segment{Visit: v, Poses: map[int]Stop{}}
		code := ""
		if v.Duration <= 0 || len(v.Events) == 0 || v.Events[0].At != 0 || v.Events[0].Pose == nil {
			code = "INVALID_RECORDING"
		}
		last := 0.
		for i, e := range v.Events {
			if e.At < last || e.At > v.Duration || code != "" {
				if code == "" {
					code = "INVALID_RECORDING"
				}
				break
			}
			last = e.At
			if e.Pose == nil {
				continue
			}
			if n := len(seg.Faults); n > 0 && seg.Faults[n-1].End < 0 {
				seg.Faults[n-1].End = e.At
			}
			issue := "RECORDING_STOP_MISSING"
			var state Stop
			if e.Pose.SceneID == v.SceneID && e.Pose.SlideID == v.SlideID {
				state, issue = resolvePose(plan, e.Pose, cache)
			}
			if issue != "" {
				seg.Faults = append(seg.Faults, Fault{Event: i, Code: issue, End: -1})
				continue
			}
			seg.Poses[i] = state
		}
		if n := len(seg.Faults); n > 0 {
			if seg.Faults[n-1].End < 0 {
				seg.Faults[n-1].End = v.Duration
			}
			if code == "" {
				code = seg.Faults[0].Code
			}
		}
		if code != "" {
			r.Issues = append(r.Issues, *problem(code, t.ID, v.ID, v.SlideID, v.SceneID))
		}
		r.Starts = append(r.Starts, r.Duration)
		r.Duration += v.Duration
		r.Segments = append(r.Segments, seg)
	}
	return r
}

type Cursor struct {
	segment  *Segment
	next     int
	clock    float64
	rate     float64
	snapshot Stop
	laser    presenter.Laser
	ink      []presenter.Stroke
	last     float64
}

// At seeks from the visit's own entry even for middle-of-show exports.
// Forward frame sampling is linear in the number of recorded events.
func (c *Cursor) At(seg *Segment, ms float64) Stop {
	if c.segment != seg || ms < c.last {
		*c = Cursor{segment: seg}
	}
	c.last = ms
	for c.next < len(seg.Visit.Events) && seg.Visit.Events[c.next].At <= ms+.00001 {
		e := seg.Visit.Events[c.next]
		if s, ok := seg.Poses[c.next]; ok {
			c.snapshot = s
			c.clock = e.At
			c.rate = 1
			if e.Pose != nil {
				c.rate = e.Pose.rate()
			}
		}
		if e.Laser != nil {
			c.laser = *e.Laser
		}
		if e.Ink != nil {
			c.ink = cloneInk(*e.Ink)
		} else {
			switch e.Kind {
			case "clear":
				c.ink = nil
			case "erase":
				c.ink = slices.DeleteFunc(c.ink, func(v presenter.Stroke) bool { return v.ID == e.StrokeID })
			case "stroke", "point":
				if e.Point != nil {
					n := len(c.ink)
					if n == 0 || c.ink[n-1].ID != e.StrokeID {
						c.ink = append(c.ink, presenter.Stroke{ID: e.StrokeID, Tool: e.Tool})
					}
					stroke := &c.ink[len(c.ink)-1]
					stroke.Points = append(stroke.Points, *e.Point)
				}
			}
		}
		c.next++
	}
	out := c.snapshot
	s := &out.State
	s.Laser = c.laser
	s.Strokes = slices.Clone(c.ink)
	dt := math.Max(0, ms-c.clock)
	if s.ClipPlaying {
		s.ClipMS += dt
	}
	if s.Status == "playing" {
		dt *= c.rate
		if s.Direction == "reverse" {
			s.Position = math.Max(0, s.Position-dt)
		} else {
			s.Position = math.Min(s.Duration, s.Position+dt)
		}
	}
	return out
}
func (r *Replay) Index(ms float64) int {
	i, found := slices.BinarySearch(r.Starts, ms)
	if found {
		return i
	}
	return max(0, i-1)
}
func (r *Replay) Frame(c *Cursor, ms float64) Stop {
	i := r.Index(ms)
	return c.At(&r.Segments[i], ms-r.Starts[i])
}
