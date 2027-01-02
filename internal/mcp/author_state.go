package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type taskState struct {
	sync.Mutex
	memo       compose.Memo
	memoKey    string
	doc        string
	recent     []seenRevision
	bound      string
	owner      string
	ticket     *store.Proposal
	checked    *store.Plan
	sealed     bool
	reviewOnly bool
	generation string
	baseline   *store.Snapshot
	expired    bool
	automatic  bool
	guard      store.Task
	expires    time.Time
	saved      map[string]bool
	done       map[string]O
}

func (s *Service) cache() store.ReviewCache {
	if s.Reviews != nil {
		return *s.Reviews
	}
	return store.LocalReviews()
}
func (a *taskState) clearPreview() {
	a.ticket = nil
	a.memo = compose.Memo{}
	a.memoKey = ""
	a.checked = nil
	a.sealed = false
	a.reviewOnly = false
	a.generation = ""
	a.baseline = nil
	a.automatic = false
	a.expired = false
}
func (s *Service) active(r store.Snapshot) *taskState {
	a := &s.author
	if doc := r.DocumentID(); doc != a.doc {
		a.doc = doc
		a.recent = nil
		a.clearPreview()
		a.guard = store.Task{}
		a.saved = map[string]bool{}
		a.done = map[string]O{}
	}
	if s.AuthorPolicy != nil {
		t := s.AuthorPolicy()
		if t.ID != a.bound {
			a.owner = t.Owner
			if a.owner == "" {
				a.owner = r.DocumentID()
			}
		}
		if t.ID != "" && a.owner != a.doc {
			// A task granted by the local editor applies only to the
			// document on which the author made the selection.
			a.guard = store.Task{ID: t.ID, Mode: "suggest", Owner: a.owner}
			a.bound = t.ID
			a.clearPreview()
			return a
		}
		if t.ID != a.bound || t.ID != "" && a.guard.ID != t.ID {
			a.bound = t.ID
			a.guard = t
			a.clearPreview()
		}
	}
	if a.ticket != nil && time.Now().After(a.expires) {
		a.clearPreview()
		a.expired = true
	}
	return a
}
func problem(code, path string, ids ...string) error {
	return &store.Problem{Code: code, Path: "/" + path, IDs: ids}
}
func (s *Service) Call(ctx context.Context, name string, a O) (O, error) {
	switch name {
	case "mutate_scene", "validate_commands", "preflight_changes", "create_proposal", "apply_motion", "preflight_motion":
		if reservedBinding(a) {
			return nil, problem("PROTECTED_FIELD", "x-authoring")
		}
		if name == "create_proposal" && packageOperations(a) {
			return nil, problem("PREFLIGHT_REQUIRED", "preflight_id")
		}
	}
	writes := slices.Contains([]string{"history", "mutate_scene", "apply_motion", "save_as", "save_document", "insert_scene", "create_template", "extract_scene", "instantiate_template", "export_document"}, name)
	if authorTools[name] == "" && !writes && name != "validate_commands" && name != "preflight_motion" {
		return s.call(ctx, name, a, s.Store.Read())
	}
	s.author.Lock()
	defer s.author.Unlock()
	r := s.Store.Read()
	state := s.active(r)
	if authorTools[name] == "" {
		if writes && state.guard.ID != "" {
			if state.guard.Mode == "suggest" {
				return nil, problem("READ_ONLY_TASK", "mode", state.guard.ID)
			}
			if state.guard.Mode == "proposal" {
				return nil, problem("PROPOSAL_REQUIRED", "mode", state.guard.ID)
			}
			return nil, problem("PREFLIGHT_REQUIRED", "task_id", state.guard.ID)
		}
		return s.call(ctx, name, a, r)
	}
	if store.Has(a, "document_id") && a["document_id"] != state.doc {
		return nil, problem("DOCUMENT_MISMATCH", "document_id")
	}
	mutating := slices.Contains([]string{"create_proposal", "apply_changes", "resolve_proposal", "end_task"}, name)
	if mutating || name == "get_change_status" || name == "preflight_changes" || name == "preview_lua" || name == "get_lua_source" {
		if a["document_id"] != state.doc {
			return nil, problem("DOCUMENT_MISMATCH", "document_id")
		}
	}
	if name == "get_change_status" {
		return s.checkStatus(r, store.Str(a["request_id"]))
	}
	if mutating {
		if s.ReadOnly != nil && s.ReadOnly() && name != "end_task" {
			return nil, problem("READ_ONLY_VERSION", "mode")
		}
		return s.once(ctx, r, name, a)
	}
	if store.Has(a, "expected_revision") || name == "preflight_changes" || name == "preview_lua" || name == "get_lua_source" {
		if store.Num(a["expected_revision"], -1) != float64(r.Revision) {
			return nil, problem("CONFLICT", "expected_revision")
		}
	}
	return s.authorRead(ctx, r, name, a)
}

type receiptRecord struct {
	Hash    string `json:"hash"`
	State   string `json:"state"`
	Before  string `json:"before"`
	After   string `json:"after,omitempty"`
	Receipt O      `json:"receipt,omitempty"`
}

func (s *Service) receiptPath(doc, id string) (string, error) {
	if id == "" || len(id) > 512 {
		return "", invalid("request_id")
	}
	dir := s.cache().Dir
	if dir == "" {
		return "", problem("REVIEW_UNAVAILABLE", "request_id")
	}
	return filepath.Join(dir, "requests", store.Digest(doc), store.Digest(id)+".json"), nil
}
func (s *Service) checkStatus(r store.Snapshot, id string) (O, error) {
	path, err := s.receiptPath(r.DocumentID(), id)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return O{"status": "unknown", "revision": r.Revision}, nil
	}
	var old receiptRecord
	if err != nil || json.Unmarshal(b, &old) != nil {
		return nil, problem("REQUEST_STATUS_REQUIRED", "request_id", id)
	}
	return O{"status": old.State, "request_id": id, "revision": r.Revision, "receipt": old.Receipt, "matches_current": old.After == store.Digest(r.Doc), "matches_baseline": old.Before == store.Digest(r.Doc)}, nil
}

// Reserve a request before a write, persist a compact, content-free receipt
// afterwards. A crash in between requires reconciliation, never re-execution.
func (s *Service) once(ctx context.Context, r store.Snapshot, name string, a O) (O, error) {
	id := store.Str(a["request_id"])
	path, err := s.receiptPath(r.DocumentID(), id)
	if err != nil {
		return nil, err
	}
	sum := store.Digest([]any{name, a})
	if sum == "" {
		return nil, invalid("request_id")
	}
	if b, e := os.ReadFile(path); e == nil {
		var old receiptRecord
		if json.Unmarshal(b, &old) != nil {
			return nil, problem("REQUEST_STATUS_REQUIRED", "request_id", id)
		}
		if old.Hash != sum {
			return nil, problem("REQUEST_ID_REUSED", "request_id", id)
		}
		if x := s.author.done[id]; x != nil {
			out := maps.Clone(x)
			out["replayed"] = true
			return out, nil
		}
		if old.State != "committed" || old.After != store.Digest(r.Doc) || old.Receipt == nil {
			return nil, problem("REQUEST_STATUS_REQUIRED", "request_id", id)
		}
		old.Receipt["replayed"] = true
		return old.Receipt, nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return nil, problem("REVIEW_UNAVAILABLE", "request_id")
	}
	if store.Num(a["expected_revision"], -1) != float64(r.Revision) {
		return nil, problem("CONFLICT", "expected_revision")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	rec := receiptRecord{Hash: sum, Before: store.Digest(r.Doc), State: "pending"}
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return nil, problem("REVIEW_UNAVAILABLE", "request_id")
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, problem("REQUEST_STATUS_REQUIRED", "request_id", id)
	}
	e = json.NewEncoder(f).Encode(rec)
	if e == nil {
		e = f.Sync()
	}
	f.Close()
	if e != nil {
		os.Remove(path)
		return nil, problem("REVIEW_UNAVAILABLE", "request_id")
	}
	out, err := s.authorWrite(ctx, r, name, a)
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	out["request_id"] = id
	rec.State = "committed"
	rec.After = store.Digest(s.Store.Read().Doc)
	rec.Receipt = O{}
	for _, k := range []string{"status", "task_id", "document_id", "request_id", "revision", "base_revision", "proposal_id", "review_digest", "digest", "applied", "changed_fields", "pending_review"} {
		if store.Has(out, k) {
			rec.Receipt[k] = out[k]
		}
	}
	if len(s.author.done) > 256 {
		clear(s.author.done)
	}
	s.author.done[id] = maps.Clone(out)
	raw, e := json.Marshal(rec)
	if e != nil || os.WriteFile(path+".new", raw, 0600) != nil || os.Rename(path+".new", path) != nil {
		out["receipt_status"] = "check_required"
	}
	return out, nil
}
