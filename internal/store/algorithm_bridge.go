package store

import (
	"context"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	wire "github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/marks"
)

// RecordedEvents reads the event data layer. It neither renders the page nor
// opens an extension. Old comparison counters and new cells share Seek.
func RecordedEvents(ctx context.Context, scene O) (core.Snapshot, error) {
	var snap core.Snapshot
	var err error
	if m := Obj(scene["algorithm"]); m != nil {
		snap, err = orderEvents(m)
	} else {
		snap, err = gridEvents(scene)
	}
	if err != nil {
		return core.Snapshot{}, err
	}
	s, err := core.Open(ctx, snap)
	if err != nil {
		return core.Snapshot{}, err
	}
	defer s.Close()
	return snap, nil
}

// Every old event ID denotes the final write at that event. Other deltas
// use a separate namespace (old IDs cannot contain a slash). X is a zero-
// based ordinal, so a jump cannot change the rows' stable identities.
func orderEvents(m O) (core.Snapshot, error) {
	s := core.Snapshot{Format: core.Format}
	if err := checkTrace(m); err != nil {
		return s, err
	}
	ordered := List(m["input"])
	last := map[string]int{}
	active := map[string]bool{}
	for i, v := range ordered {
		row := Obj(v)
		key := Str(row["id"])
		last[key] = i
		s.Initial.Entities = append(s.Initial.Entities, core.Entity{ID: sortID(key), Kind: "rect", X: float64(i), Width: 1, Height: 1, Role: "item", Value: row["value"]})
	}
	s.Initial.Entities = append(s.Initial.Entities, core.Entity{ID: "counter", Kind: "text", Value: 0., Role: "comparisons"})
	stops, err := narrativeEvents(m)
	if err != nil {
		return s, err
	}
	for _, event := range stops {
		f := event.fact
		s.Stops = append(s.Stops, core.Stop{ID: sortStep(Str(f["id"])), Name: Str(f["caption"]), Duration: 480})
	}
	n, at := 0, 0
	for _, v := range List(m["events"]) {
		r := Obj(v)
		id := Str(r["id"])
		sid := s.Stops[at].ID
		if r["kind"] == "compare" {
			n++
		}
		for i, k := range List(r["order"]) {
			key := Str(k)
			if last[key] != i {
				s.Events = append(s.Events, core.Event{ID: id + "/position/" + key, Kind: "value.set", Target: core.Target{Entity: sortID(key), Field: "x"}, Value: float64(i), Milestone: sid})
			}
			last[key] = i
			chosen := r["kind"] != "done" && (r["a"] == key || r["b"] == key)
			if active[key] != chosen {
				s.Events = append(s.Events, core.Event{ID: id + "/select/" + key, Kind: "select", Target: core.Target{Entity: sortID(key)}, Value: chosen, Milestone: sid})
			}
			active[key] = chosen
		}
		s.Events = append(s.Events, core.Event{ID: id, Kind: "value.set", Target: core.Target{Entity: "counter", Field: "value"}, Value: float64(n), Milestone: sid})
		if sid == sortStep(id) {
			at++
		}
	}
	return s, nil
}

// Keep the per-component namespace for event references. A single grid
// cursor can reveal a run of cells at the same milestone. Only the verified
// records are replayed, including those inside a condensed presentation.
func gridEvents(sc O) (core.Snapshot, error) {
	s := core.Snapshot{Format: core.Format}
	pending := map[string][]marks.CellEvent{}
	scope := map[string]string{}
	for _, raw := range List(Obj(sc["base"])["elements"]) {
		el := Obj(raw)
		cfg := Obj(el["data"])
		if el["type"] != "chart" || cfg["chartType"] != "matrix" || IsPrivate(el) {
			continue
		}
		id := Str(el["id"])
		x, err := marks.ReadMatrix(cfg)
		if err != nil {
			return s, err
		}
		pending[id] = x.Events
		if unit := Str(el["x-component"]); unit != "" {
			scope[id] = unit + "/"
		} else {
			scope[id] = id + "/"
		}
		s.Initial.Entities = append(s.Initial.Entities, core.Entity{ID: id, Kind: "grid", Grid: &x.Data, X: Num(el["x"], 0), Y: Num(el["y"], 0), Width: Num(el["w"], 0), Height: Num(el["h"], 0)})
	}
	if len(pending) == 0 {
		return s, wire.Error("missing_events", Str(sc["id"]), "select a recorded grid or an algorithm scene")
	}
	for _, raw := range List(sc["steps"]) {
		step := Obj(raw)
		sid := Str(step["id"])
		before := len(s.Events)
		for _, op := range List(step["ops"]) {
			o := Obj(op)
			cursor := Str(Obj(o["set"])["x-gridCursor"])
			id := Str(o["targetId"])
			seq, ok := pending[id]
			if cursor == "" || !ok {
				continue
			}
			prefix := scope[id]
			if !core.MemberKey(strings.TrimSuffix(prefix, "/")) {
				return s, issue("INVALID_ID", "/events", id)
			}
			for {
				if len(seq) == 0 {
					return s, issue("INVALID_GRID_CURSOR", "/events", id, cursor)
				}
				p := seq[0]
				seq = seq[1:]
				event := p.Event(id)
				event.ID = prefix + p.ID
				event.Milestone = sid
				for i, key := range event.Sources {
					event.Sources[i] = prefix + key
				}
				s.Events = append(s.Events, event)
				if len(s.Events) > core.MaxEvents {
					return s, wire.Error("budget_exceeded", id, "excessive matrix events")
				}
				if p.ID == cursor {
					break
				}
			}
			pending[id] = seq
		}
		if len(s.Events) > before {
			s.Stops = append(s.Stops, core.Stop{ID: sid, Name: Str(step["title"]), Duration: Num(step["minDurationMs"], 0)})
		}
	}
	return s, nil
}
