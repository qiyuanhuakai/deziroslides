package reactive

import (
	"encoding/json"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

// Projection holds *only* the output signature. A separate speaker window
// does not need inputs, functions, intermediate algorithm state or a VM.
const Projection = "x-playback-columns"

type Columns struct {
	Scene    string                   `json:"scene"`
	Instance string                   `json:"instance"`
	ID       string                   `json:"id"`
	Revision string                   `json:"revision"`
	Digest   string                   `json:"digest"`
	Outputs  map[string]reaction.Slot `json:"outputs"`
}

type Published struct {
	Sequence uint64         `json:"sequence"`
	Rows     []PublishedRow `json:"rows"`
}
type PublishedRow struct {
	Scene    string `json:"scene"`
	Instance string `json:"instance"`
	Digest   string `json:"digest"`
	Patch    Object `json:"patch"`
}

func (s *Session) Columns() []Columns {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Columns
	for _, id := range contract.Sorted(s.byScene) {
		for _, a := range s.byScene[id] {
			h := a.program.Handler
			cols, _ := contract.Copy(h.Outputs)
			out = append(out, Columns{id, h.Instance, h.ID, h.Revision, h.SHA256, cols})
		}
	}
	return out
}

func (s *Session) Published() Published {
	if s == nil {
		return Published{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Published{Sequence: s.revision, Rows: []PublishedRow{}}
	for _, key := range s.order {
		a := s.visible[key]
		if a.patch == nil {
			continue
		}
		h := a.program.Handler
		values, _ := contract.Copy(a.snapshot.Current.Result.Patch)
		out.Rows = append(out.Rows, PublishedRow{a.scene, h.Instance, h.SHA256, values})
	}
	return out
}

type Mirror struct {
	defs map[[2]string]reaction.Definition
	last uint64
}

func Watch(columns any) (*Mirror, error) {
	raw, err := json.Marshal(columns)
	if err != nil {
		return nil, err
	}
	var list []Columns
	if err = contract.Decode(raw, &list, MaxCatalog); err != nil {
		return nil, err
	}
	if len(list) == 0 || len(list) > reaction.MaxHandlers {
		return nil, contract.Error("invalid_input", Projection, "invalid columns")
	}
	m := &Mirror{defs: map[[2]string]reaction.Definition{}}
	for _, x := range list {
		name := [2]string{x.Scene, x.Instance}
		if x.Scene == "" || !contract.Label(x.Scene, 256) || m.defs[name].Instance != "" {
			return nil, contract.Error("invalid_input", Projection, "invalid scene")
		}
		d := reaction.Definition{ID: x.ID, Instance: x.Instance, Revision: x.Revision, SHA256: x.Digest, Outputs: x.Outputs, StateSchema: contract.Schema{Type: "object"}}
		if err := d.CheckSlots(); err != nil {
			return nil, err
		}
		m.defs[name] = d
	}
	return m, nil
}

// Every publication is a complete snapshot of the active overrides. There
// is no replay of intermediate jobs when a peer connects late or loses a
// packet. Reject partial columns, unknown destinations and stale packets.
func (m *Mirror) Receive(v Published) (*Layer, error) {
	if m == nil || v.Sequence <= m.last || len(v.Rows) > len(m.defs) {
		return nil, contract.Error("stale_result", Projection, "request a new frame")
	}
	seen := map[[2]string]bool{}
	var next *Layer
	for _, row := range v.Rows {
		key := [2]string{row.Scene, row.Instance}
		h, ok := m.defs[key]
		if !ok || h.SHA256 != row.Digest || seen[key] {
			return nil, contract.Error("invalid_binding", Projection, "unknown or duplicate member")
		}
		seen[key] = true
		x := compile(h, reaction.Result{State: Object{}, Patch: row.Patch})
		if x == nil {
			return nil, contract.Error("invalid_output", Projection, "invalid column")
		}
		if next == nil {
			next = &Layer{scenes: map[string][]patch{}}
		}
		next.scenes[row.Scene] = append(next.scenes[row.Scene], x)
	}
	m.last = v.Sequence
	return next, nil
}
