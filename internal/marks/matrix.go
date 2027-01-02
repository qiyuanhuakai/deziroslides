package marks

import (
	"context"
	"encoding/json"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Matrix stores the data once. Each page operation moves only its cursor.
// There are no package paths, notes, executable code, or full-scene copies.
type Matrix struct {
	Data   core.Grid   `json:"data"`
	Events []CellEvent `json:"events,omitempty"`
}
type CellEvent struct {
	ID      string     `json:"id"`
	Kind    string     `json:"kind"`
	Row     string     `json:"row,omitempty"`
	Column  string     `json:"column,omitempty"`
	Value   any        `json:"value,omitempty"`
	Span    *core.Span `json:"span,omitempty"`
	Sources []string   `json:"sources,omitempty"`
}

func MatrixEvent(e core.Event) bool {
	switch e.Kind {
	case "cell.focus", "cell.visit", "range.mark", "range.clear":
		return true
	case "value.set":
		return e.Target.Row != ""
	}
	return false
}

// ProjectCells retains order and local references. Cross-view events use
// the same stop but don't acquire imaginary sources in the other grid.
func ProjectCells(events []core.Event) map[string][]CellEvent {
	var out map[string][]CellEvent
	var ids map[string]string
	for _, e := range events {
		if !MatrixEvent(e) {
			continue
		}
		if out == nil {
			out = map[string][]CellEvent{}
			ids = map[string]string{}
		}
		id := e.Target.Entity
		p := CellEvent{ID: e.ID, Kind: e.Kind, Row: e.Target.Row, Column: e.Target.Column, Value: e.Value, Span: e.Span}
		for _, s := range e.Sources {
			if ids[s] == id {
				p.Sources = append(p.Sources, s)
			}
		}
		ids[e.ID] = id
		out[id] = append(out[id], p)
	}
	return out
}

// MatrixIndex owns a validated immutable, single-layer timeline.
type MatrixIndex struct{ scene *core.Scene }

func ReadMatrix(config O) (Matrix, error) {
	var x Matrix
	b, err := json.Marshal(config["matrix"])
	if err != nil {
		return x, err
	}

	if err = contract.Decode(b, &x, core.MaxBytes); err != nil {
		return x, err
	}
	if len(x.Events) > core.MaxEvents {
		return x, contract.Error("budget_exceeded", "matrix", "excessive event array")
	}
	return x, nil
}
func (p CellEvent) Event(entity string) core.Event {
	return core.Event{ID: p.ID, Kind: p.Kind, Target: core.Target{Entity: entity, Row: p.Row, Column: p.Column}, Value: p.Value, Span: p.Span, Sources: p.Sources, Milestone: "replay"}
}
func OpenMatrix(config O) (*MatrixIndex, error) {
	x, err := ReadMatrix(config)
	if err != nil {
		return nil, err
	}
	s := core.Snapshot{Format: core.Format, Initial: core.Initial{Entities: []core.Entity{{ID: "grid", Kind: "grid", Grid: &x.Data}}}}
	for _, p := range x.Events {
		e := p.Event("grid")
		if !MatrixEvent(e) {
			return nil, contract.Error("invalid_input", p.ID, "expected a cell event")
		}
		s.Events = append(s.Events, e)
	}
	sc, err := core.Open(context.Background(), s)
	if err != nil {
		return nil, err
	}
	return &MatrixIndex{sc}, nil
}
func (m *MatrixIndex) Accepts(raw any) bool {
	cursor, ok := raw.(string)
	return m != nil && ok && (cursor == "" || m.scene.HasEvent(cursor))
}

func (m *MatrixIndex) Tile(cursor string, view *core.GridView) (core.GridTile, error) {
	var f core.Frame
	var err error
	if cursor == "" {
		f, err = m.scene.Step(0)
	} else {
		f, err = m.scene.Seek(context.Background(), cursor, nil)
	}
	if err != nil {
		return core.GridTile{}, err
	}
	return f.GridWindow("grid", view)
}
