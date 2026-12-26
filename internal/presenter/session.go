package presenter

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/MoeForge/moejs"
	"github.com/qiyuanhuakai/deziroslides/internal/jsruntime"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

//go:embed session.js
var source string

// Compile a fixed, trusted build artifact once. A new interpreter with no
// host APIs, timers or I/O belongs to each presenter session. Only the Go
// leader may advance the clock or commit a completed transaction.
var program = jsruntime.Bundle("session.js", source)

type session struct {
	run *jsruntime.Instance
	err error
}

// Copy the schedule only. Neither media nor geometry, speaker notes, source
// operations or styling are needed to decide the next navigation target.
func schedule(p *store.Plan, main bool) store.O {
	meta := store.Obj(p.Doc["meta"])
	runtime := store.O{}
	if main {
		for _, k := range []string{"x-scenes", "x-sceneId", "x-tables", "x-variables", "x-links"} {
			if v := meta[k]; v != nil {
				runtime[k] = v
			}
		}
		sub := store.O{}
		for id, v := range store.Obj(meta["x-subplans"]) {
			if scene, ok := v.(*store.Plan); ok {
				sub[id] = schedule(scene, false)
			}
		}
		runtime["x-subplans"] = sub
	}
	definitions := make([]store.O, len(p.Steps))
	timeline := make([]store.O, len(p.Steps))
	for i, s := range p.Steps {
		definitions[i] = store.O{"id": p.ID(i + 1)}
		timeline[i] = store.O{"durationMs": s.Duration, "enter": s.Enter}
	}
	return store.O{"steps": timeline, "document": store.O{"steps": definitions, "meta": runtime}, "stops": p.Stops}
}
func newSession(p *store.Plan, keep bool) *session {
	s := &session{}
	spec, err := json.Marshal(store.O{"plan": schedule(p, true), "keep": keep})
	if err != nil {
		s.err = err
		return s
	}
	s.run, s.err = program.Bind(spec)
	return s
}
func (s *session) step(prev State, input Input) (State, bool, error) {
	if s.err != nil {
		return prev, false, s.err
	}
	a, err := json.Marshal(prev)
	if err != nil {
		return prev, false, err
	}
	b, err := json.Marshal(input)
	if err != nil {
		return prev, false, err
	}
	value, err := s.run.Call(moejs.String(string(a)), moejs.String(string(b)))
	if err != nil {
		return prev, false, err
	}
	next := prev
	// Never let unmarshalling mutate a previously broadcast snapshot.
	next.Step, next.Strokes, next.Explore = nil, nil, nil
	var result struct {
		Data json.RawMessage `json:"data"`
		Exit bool            `json:"exit"`
	}
	if err = json.Unmarshal(value, &result); err != nil {
		return prev, false, err
	}
	if err = json.Unmarshal(result.Data, &next); err != nil {
		return prev, false, err
	}
	if next.Explore == nil {
		return prev, false, fmt.Errorf("empty exploration")
	}
	switch input.Type {
	case "next", "prev", "jump", "reset":
		next.Laser.Active = false
	}
	return next, result.Exit, nil
}
func (l *Leader) apply(in Input) bool {
	next, exit, err := l.journey.step(l.State, in)
	if err != nil {
		l.Status = "paused"
		l.Explore = store.Copy(l.Explore)
		l.Explore["problem"] = "SESSION_ERROR"
		return false
	}
	l.State = next
	l.index = int(store.Num(l.Explore["index"], 0))
	return exit
}
