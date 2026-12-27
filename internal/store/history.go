package store

import (
	"reflect"
	"weak"

	"github.com/qiyuanhuakai/deziroslides/internal/resource"
)

// After a private transaction has finished editing, fold unmodified branches
// back onto the previous immutable snapshot. Matching by ID prevents inserting
// a slide or a shape from duplicating the rest of an ordered collection.
// The mutable copy always belongs to the new transaction, never its baseline.
func shareTree(old, next any) (any, bool) {
	switch n := next.(type) {
	case O:
		o, ok := old.(O)
		if !ok || (o == nil) != (n == nil) {
			return next, false
		}
		if reflect.ValueOf(n).Pointer() == reflect.ValueOf(o).Pointer() {
			return old, true
		}
		same := len(n) == len(o)
		for k, v := range n {
			was, found := o[k]
			if !found {
				same = false
				continue
			}
			shared, eq := shareTree(was, v)
			n[k] = shared
			same = same && eq
		}
		if same {
			return old, true
		}
	case []any:
		o, ok := old.([]any)
		if !ok || (n == nil) != (o == nil) {
			return next, false
		}
		same := len(o) == len(n)
		if same && len(n) > 0 && &n[0] == &o[0] {
			return old, true
		}
		var byID map[string]any
		for i, v := range n {
			var was any
			if i < len(o) {
				was = o[i]
			}
			if id := Str(Obj(v)["id"]); id != "" && id != Str(Obj(was)["id"]) {
				same = false
				if byID == nil {
					byID = make(map[string]any, len(o))
					for _, prev := range o {
						byID[Str(Obj(prev)["id"])] = prev
					}
				}
				was = byID[id]
			}
			shared, eq := shareTree(was, v)
			n[i] = shared
			same = same && eq
		}
		if same {
			return old, true
		}
	default:
		if reflect.DeepEqual(old, next) {
			return old, true
		}
	}
	return next, false
}

// A history entry always owns the immutable document. The expensive compiled
// bookkeeping can be discarded independently and rebuilt for a cold undo.
// The weak handle also preserves identity with a concurrently saved snapshot.
type historyEntry struct {
	stamp    uint64
	document O
	recent   *Plan
	prior    weak.Pointer[Plan]
	bytes    int64
}

func compiledCost(p *Plan) int64 {
	if p == nil {
		return 0
	}
	n := int64(512 + len(p.Base.Order)*80 + len(p.Steps)*256 + len(p.Stops)*112)
	for _, st := range p.Steps {
		n += int64(len(st.Tracks)) * 176
	}
	if p.Book != nil {
		for _, scene := range p.Book.Scenes {
			n += int64(384 + len(scene.Base.Order)*120 + len(scene.Steps)*224)
			for _, st := range scene.Steps {
				n += int64(len(st.Tracks)*208 + len(st.S.Order)*40)
			}
		}
	}
	return n
}
func rememberPlan(p *Plan) historyEntry {
	return historyEntry{document: p.Doc, recent: p, prior: weak.Make(p), bytes: compiledCost(p)}
}
func (h historyEntry) restore(current *Plan) (*Plan, error) {
	if h.recent != nil {
		return h.recent, nil
	}
	if p := h.prior.Value(); p != nil {
		return p, nil
	}
	return recompile(h.document, current)
}
func (h *historyEntry) rebind(id string, fn func(*Plan) *Plan) {
	if len(List(h.document["recordings"])) == 0 {
		return
	}
	if p := h.prior.Value(); p != nil {
		hot := h.recent != nil
		stamp := h.stamp
		*h = rememberPlan(fn(p))
		h.stamp = stamp
		if !hot {
			h.recent = nil
		}
	} else {
		h.document = recordingDomain(h.document, id)
	}
}

// Recent plans on both sides of the cursor share a byte allowance. Retain
// all 100 undoable documents, including large edits and their media.
func (s *Store) balanceHistory(budget int64) {
	for i := 1; i <= max(len(s.undo), len(s.redo)); i++ {
		for _, stack := range [][]historyEntry{s.undo, s.redo} {
			if i > len(stack) {
				continue
			}
			h := &stack[len(stack)-i]
			if h.recent == nil {
				continue
			}
			if h.bytes <= budget {
				budget -= h.bytes
			} else {
				h.recent = nil
			}
		}
	}
}
func (s *Store) trimPlans() {
	s.balanceHistory(resource.Shared.Limit() / 5)
}

type HistoryUsage struct {
	Undo      int   `json:"undo"`
	Redo      int   `json:"redo"`
	Hot       int   `json:"compiledEntries"`
	Estimated int64 `json:"compiledBytesEstimate"`
}

func (s *Store) HistoryUsage() HistoryUsage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := HistoryUsage{Undo: len(s.undo), Redo: len(s.redo)}
	for _, stack := range [][]historyEntry{s.undo, s.redo} {
		for _, h := range stack {
			if h.recent != nil {
				out.Hot++
				out.Estimated += h.bytes
			}
		}
	}
	return out
}

// HistoryStamp identifies a particular committed state for a view, including
// after a cold undo. Revisions still advance monotonically for conflict checks.
// Neither the store nor a release snapshot has to retain any editor pointer.
func (s *Store) HistoryStamp() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stamp == 0 || len(s.undo)+len(s.redo) == 0 {
		return s.revision
	}
	return s.stamp
}
func (s *Store) archiveCurrent() historyEntry {
	h := rememberPlan(s.current)
	h.stamp = s.stamp
	if h.stamp == 0 || len(s.undo)+len(s.redo) == 0 {
		h.stamp = s.revision
	}
	return h
}
func (s *Store) HistoryStamps() map[uint64]bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	actual := map[uint64]bool{s.revision: true, s.stamp: true}
	for _, stack := range [][]historyEntry{s.undo, s.redo} {
		for _, entry := range stack {
			actual[entry.stamp] = true
		}
	}
	return actual
}
