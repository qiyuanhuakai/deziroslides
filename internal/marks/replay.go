package marks

import (
	"context"
	"encoding/json"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Replay is the common seek index for an embedded, immutable chart. It
// stores only one type of backing data and never caches individual frames.
type Replay struct {
	Matrix   *MatrixIndex
	ID, Kind string
	Count    int
	fixed    *batch.Index
	scene    *core.Scene
}
type Change struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Field string `json:"field"`
	Value any    `json:"value"`
}

func Changes(events []core.Event) map[string][]Change {
	out := map[string][]Change{}
	for _, e := range events {
		t := e.Target
		if e.Kind == "value.set" && t.Key != "" {
			out[t.Entity] = append(out[t.Entity], Change{e.ID, t.Key, t.Field, e.Value})
		}
	}
	return out
}
func Open(config O) (*Replay, error) {
	if config["chartType"] == "matrix" {
		ix, err := OpenMatrix(config)
		if err != nil {
			return nil, err
		}
		return &Replay{Matrix: ix}, nil
	}
	if config["chartType"] != "marks" {
		return nil, contract.Error("invalid_input", "chart", "expected embedded records")
	}
	l, err := Decode(config)
	if err != nil {
		return nil, err
	}
	p := &Replay{ID: l.ID, Kind: l.Kind, Count: len(l.Keys)}
	if config["changes"] == nil {
		p.fixed, err = l.Index()
	} else {
		raw, e := json.Marshal(config["changes"])
		if e != nil {
			return nil, e
		}
		var changes []Change
		if e = contract.Decode(raw, &changes, core.MaxBytes); e != nil {
			return nil, e
		}
		if len(changes) > core.MaxEvents {
			return nil, contract.Error("budget_exceeded", "changes", "too many changes")
		}
		s := core.Snapshot{Format: core.Format, Initial: core.Initial{Layers: []batch.Layer{l}}}
		for _, c := range changes {
			s.Events = append(s.Events, core.Event{ID: c.ID, Kind: "value.set", Target: core.Target{Entity: l.ID, Key: c.Key, Field: c.Field}, Value: c.Value, Milestone: "replay"})
		}
		p.scene, err = core.Open(context.Background(), s)
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}
func (p *Replay) Accepts(raw any) bool {
	if p == nil {
		return false
	}
	if p.Matrix != nil {
		return p.Matrix.Accepts(raw)
	}
	id, ok := raw.(string)
	return ok && (id == "" || p.scene != nil && p.scene.HasEvent(id))
}

type LayerFrame struct {
	*Replay
	frame core.Frame
}

func (p *Replay) AtCursor(id string) (LayerFrame, error) {
	var f core.Frame
	var err error
	if p == nil || p.Matrix != nil || !p.Accepts(id) {
		return LayerFrame{}, contract.Error("invalid_input", id, "unknown layer event")
	}
	if p.scene != nil {
		if id == "" {
			f, err = p.scene.Step(0)
		} else {
			f, err = p.scene.Seek(context.Background(), id, nil)
		}
	}
	return LayerFrame{p, f}, err
}
func (f LayerFrame) At(i int) batch.Mark {
	if f.fixed != nil {
		return f.fixed.At(i)
	}
	m, _ := f.frame.MarkAt(f.ID, i)
	return m
}
