package mcp

import (
	"reflect"
	"slices"
	"weak"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type seenRevision struct {
	rev  uint64
	plan weak.Pointer[store.Plan]
}

func (s *Service) contextChanges(r store.Snapshot, a, out O) error {
	// The snapshots belong to the editor history, not the session. Even a very
	// large deck can be evicted as soon as its last real reader releases it.
	state := &s.author
	if store.Has(a, "since_revision") {
		n := store.Num(a["since_revision"], -1)
		if n < 0 || float64(uint64(n)) != n || uint64(n) > r.Revision {
			return invalid("since_revision")
		}
		var old *store.Plan
		if uint64(n) == r.Revision {
			old = r.Plan
		} else if j := slices.IndexFunc(state.recent, func(v seenRevision) bool { return v.rev == uint64(n) }); j >= 0 {
			old = state.recent[j].plan.Value()
		}
		result := O{"from": n, "to": r.Revision, "history_available": old != nil}
		changed := false
		for _, kind := range []string{"scenes", "slides", "datasets", "components", "routes", "assets"} {
			before, after := map[string]O{}, map[string]O{}
			if old != nil {
				for _, row := range store.List(old.Doc[kind]) {
					it := store.Obj(row)
					before[store.Str(it["id"])] = it
				}
			}
			for _, row := range store.List(r.Doc[kind]) {
				it := store.Obj(row)
				after[store.Str(it["id"])] = it
			}
			keys := map[string]bool{}
			for id, v := range after {
				if kind != "scenes" && old == nil {
					continue
				}
				if !reflect.DeepEqual(before[id], v) {
					keys[id] = true
				}
			}
			for id := range before {
				if after[id] == nil {
					keys[id] = true
				}
			}
			if len(keys) > 0 {
				changed = true
				ids := contract.Sorted(keys)
				result[kind] = ids[:min(128, len(ids))]
				if len(ids) > 128 {
					result["truncated"] = true
				}
			}
		}
		if old == nil {
			result["scope"] = "all_current_scenes"
		} else {
			result["scope"] = "changed_record_ids"
			if !changed && uint64(n) != r.Revision {
				result["check_document_fields"] = true
			}
		}
		out["changes"] = result
	}
	if len(state.recent) == 0 || state.recent[len(state.recent)-1].rev != r.Revision {
		if len(state.recent) >= 8 {
			state.recent = slices.Delete(state.recent, 0, 1)
		}
		state.recent = append(state.recent, seenRevision{r.Revision, weak.Make(r.Plan)})
	}
	return nil
}
