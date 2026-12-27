// Package recording stores a private presentation event stream. Neither
// desktop pixels, keys, presenter notes nor application window state are
// recorded. Overlay points are normalized to the logical presentation canvas.
package recording

import (
	"encoding/json"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type O = store.O
type Take struct {
	ID         string  `json:"id"`
	Title      string  `json:"title,omitempty"`
	DocumentID string  `json:"documentId"`
	Revision   uint64  `json:"revision"`
	RouteID    string  `json:"routeId"`
	Private    bool    `json:"private"`
	Visits     []Visit `json:"visits"`
}
type Visit struct {
	ID       string  `json:"id"`
	SceneID  string  `json:"sceneId"`
	SlideID  string  `json:"slideId"`
	Duration float64 `json:"durationMs"`
	Audio    string  `json:"audioAssetId,omitempty"`
	Events   []Event `json:"events"`
}
type Address struct {
	SceneID    string            `json:"sceneId"`
	SlideID    string            `json:"slideId"`
	StepID     string            `json:"stepId"`
	Occurrence int               `json:"occurrence"`
	LocalID    string            `json:"localSceneId,omitempty"`
	LocalStep  string            `json:"localStepId,omitempty"`
	Columns    map[string]string `json:"columnSteps,omitempty"`
}
type Pose struct {
	Address
	Source      *sourceStamp   `json:"sourceRef,omitempty"`
	PlayRate    float64        `json:"playRate,omitempty"`
	Position    float64        `json:"positionMs"`
	Duration    float64        `json:"durationMs"`
	Direction   string         `json:"direction"`
	Status      string         `json:"status"`
	Blackout    string         `json:"blackout"`
	Explore     O              `json:"explore,omitempty"`
	Stack       []Address      `json:"returns,omitempty"`
	View        presenter.View `json:"view"`
	Clip        string         `json:"clipId,omitempty"`
	ClipTime    float64        `json:"clipMs,omitempty"`
	ClipPlaying bool           `json:"clipPlaying,omitempty"`
}
type Event struct {
	At       float64             `json:"atMs"`
	Kind     string              `json:"kind"`
	Action   string              `json:"action,omitempty"`
	Pose     *Pose               `json:"pose,omitempty"`
	Laser    *presenter.Laser    `json:"laser,omitempty"`
	Ink      *[]presenter.Stroke `json:"ink,omitempty"`
	Point    *presenter.Point    `json:"point,omitempty"`
	StrokeID string              `json:"strokeId,omitempty"`
	Tool     string              `json:"tool,omitempty"`
}

func Read(row O) (Take, error) {
	var v Take
	data, err := json.Marshal(row)
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	if err == nil && (v.ID == "" || len(v.Visits) == 0) {
		err = problem("INVALID_RECORDING", v.ID)
	}
	return v, err
}
func (t Take) Object() (O, error) {
	raw, e := json.Marshal(t)
	var value O
	if e == nil {
		e = json.Unmarshal(raw, &value)
	}
	return value, e
}
func (t Take) Duration() float64 {
	ms := 0.
	for _, v := range t.Visits {
		ms += v.Duration
	}
	return ms
}
func cloneInk(rows []presenter.Stroke) []presenter.Stroke {
	result := slices.Clone(rows)
	for i := range result {
		result[i].Points = slices.Clone(result[i].Points)
	}
	if result == nil {
		return []presenter.Stroke{}
	}
	return result
}

func address(p *store.Plan, index int, local O) Address {
	var key Address
	if index < 0 || index >= len(p.Stops) {
		return key
	}
	stop := p.Stops[index]
	key = Address{SlideID: stop.SlideID, SceneID: stop.SceneID, StepID: stop.StepID}
	for _, s := range p.Stops[:index] {
		if s.SlideID == stop.SlideID && s.StepID == stop.StepID {
			key.Occurrence++
		}
	}
	id := store.Str(local["sceneId"])
	if id != "" && id != key.SceneID {
		key.LocalID = id
		sub, _ := store.Obj(store.Obj(p.Doc["meta"])["x-subplans"])[id].(*store.Plan)
		if sub != nil {
			key.LocalStep = sub.ID(int(store.Num(local["step"], 0)))
		}
	}
	for view, raw := range store.Obj(local["columns"]) {
		col := store.Obj(raw)
		scene := store.Str(col["sceneId"])
		sub, _ := store.Obj(store.Obj(p.Doc["meta"])["x-subplans"])[scene].(*store.Plan)
		if sub == nil {
			continue
		}
		if key.Columns == nil {
			key.Columns = map[string]string{}
		}
		key.Columns[view] = sub.ID(int(store.Num(col["step"], 0)))
	}
	return key
}
func pose(p *store.Plan, s presenter.State, index int) *Pose {
	a := address(p, index, store.Obj(s.Explore["local"]))
	frame := &Pose{Address: a, Duration: s.Duration, Direction: s.Direction, Status: s.Status, Position: s.Position, View: s.View, Blackout: s.Blackout, Clip: s.ClipID, ClipTime: s.ClipMS, ClipPlaying: s.ClipPlaying}
	if s.Explore != nil {
		frame.Explore = store.Copy(s.Explore)
		for _, x := range store.List(frame.Explore["stack"]) {
			state := store.Obj(x)
			frame.Stack = append(frame.Stack, address(p, int(store.Num(state["index"], 0)), store.Obj(state["local"])))
			// A return is itself logged, so we need no second copy of accumulated ink.
			delete(state, "strokes")
		}
	}
	return frame
}

type Capture struct {
	OneVisit, Complete    bool
	Take                  Take
	plan                  *store.Plan
	since, last           float64
	prevIndex             int
	prevStatus, prevDir   string
	prevPos, prevDuration float64
	prevSerial            float64
	sources               sourceCache
}

func New(plan *store.Plan, docID string, revision uint64, route, title string) *Capture {
	return &Capture{Take: Take{ID: store.Unique("take"), Private: true, Title: title, RouteID: route, DocumentID: docID, Revision: revision}, plan: plan, prevIndex: -1}
}

// Sample is called at input, automatic navigation, clock settle and shutdown.
// Pointer samples are deltas. They never serialize the whole canvas or stroke.
func (c *Capture) Sample(ms float64, s presenter.State, in presenter.Input) {
	idx := int(store.Num(s.Explore["index"], -1))
	if idx < 0 && s.Step != nil {
		idx = c.plan.Index(*s.Step)
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(c.plan.Stops) {
		return
	}
	ms = math.Max(c.last, ms)
	t := &c.Take
	dest := c.plan.Stops[idx]
	open := len(t.Visits) == 0
	if !open {
		prev := c.plan.Stops[c.prevIndex]
		open = dest.SlideID != prev.SlideID || dest.Route != prev.Route
	}
	if open && c.OneVisit && len(t.Visits) > 0 {
		c.Complete = true
		return
	}
	if open {
		if j := len(t.Visits) - 1; j >= 0 {
			t.Visits[j].Duration = math.Max(.125, ms-c.since)
		}
		t.Visits = append(t.Visits, Visit{ID: store.Unique("visit"), SlideID: dest.SlideID, SceneID: dest.SceneID})
		c.since = ms
	}
	e := Event{At: ms - c.since, Kind: in.Type}
	serial := store.Num(s.Explore["serial"], 0)
	changed := open || s.Status != c.prevStatus || s.Direction != c.prevDir || s.Duration != c.prevDuration || idx != c.prevIndex || serial != c.prevSerial
	if !changed && s.Status == "playing" {
		delta := ms - c.last
		if s.Direction == "reverse" {
			delta = -delta
		}
		changed = math.Abs(c.prevPos+delta-s.Position) > 1.5
	}
	deltaInk := false
	switch in.Type {
	case "laser", "off":
		laser := s.Laser
		e.Laser = &laser
	case "stroke", "point":
		if n := len(s.Strokes); n > 0 {
			stroke := s.Strokes[n-1]
			if len(stroke.Points) > 0 && (s.Tool == "pen" || s.Tool == "highlighter") {
				point := stroke.Points[len(stroke.Points)-1]
				e.Point = &point
				e.StrokeID = stroke.ID
				e.Tool = stroke.Tool
				deltaInk = true
			}
		}
	case "clear", "erase":
		e.StrokeID = in.StrokeID
		deltaInk = true
	case "event":
		e.Action = store.Str(in.Event["type"])
		changed = true
	case "next", "prev", "jump", "reset", "black", "white", "clip", "zoom", "tool", "pause", "auto", "resume", "resumeRecording", "sync":
		changed = true
	default:
		e.Kind = ""
	}
	if changed {
		if e.Kind == "" {
			e.Kind = "settle"
		}
		if open {
			e.Kind = "enter"
		}
		e.Pose = pose(c.plan, s, idx)
		if c.sources == nil {
			c.sources = sourceCache{}
		}
		e.Pose.Source = c.sources.stamp(activeAddress(e.Pose).key(c.plan, idx))
		if open || idx != c.prevIndex || in.Type == "event" || in.Type == "jump" || in.Type == "prev" || in.Type == "next" || in.Type == "sync" {
			ink := cloneInk(s.Strokes)
			e.Ink = &ink
			e.Point = nil
		}
		laser := s.Laser
		e.Laser = &laser
	} else if !deltaInk && e.Laser == nil {
		return
	}
	v := &t.Visits[len(t.Visits)-1]
	v.Events = append(v.Events, e)
	c.prevIndex, c.prevDuration, c.prevDir, c.prevStatus = idx, s.Duration, s.Direction, s.Status
	c.prevPos, c.prevSerial, c.last = s.Position, serial, ms
}
func (c *Capture) End(ms float64) Take {
	if j := len(c.Take.Visits) - 1; j >= 0 {
		c.Take.Visits[j].Duration = math.Max(.125, math.Max(ms, c.last)-c.since)
	}
	return c.Take
}
