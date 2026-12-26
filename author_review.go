package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var localDecision sync.Mutex

// Worker operations run on the owning context even for an offscreen
// editor where the platform application loop has not been started.
func (b *editorServices) onEditor(fn func()) {
	if mygo.App.IsReady() {
		mygo.RunOnMain(fn)
		return
	}
	if e := b.h.editor; e != nil && e.ctx != nil {
		done := make(chan struct{})
		e.ctx.Post(func() { defer close(done); fn() })
		<-done
		return
	}
	fn()
}

func (b *editorServices) Structure(revision uint64, raw string) ([]O, error) {
	r := b.h.doc.Read()
	if r.Revision != revision {
		return nil, errors.New("CONFLICT")
	}
	var filter O
	if e := json.Unmarshal([]byte(raw), &filter); e != nil {
		return nil, e
	}
	rows := r.SemanticRows(filter)
	for _, row := range rows {
		sid, id := store.Str(row["scene_id"]), store.Str(row["element_id"])
		local := r.Book.Scenes[sid]
		if row["name"] == id {
			if title := shortLabel(store.Definition(r.Book.Get("scenes", sid), id)); title != "" {
				row["name"] = title
			}
		}
		for i := 0; i <= len(local.Steps); i++ {
			if local.At(i).S.Elements[id] != nil {
				row["first"] = i
				break
			}
		}
	}
	return rows, nil
}

func (b *editorServices) AgentPolicy(raw string) error {
	var args struct {
		Action   string
		Revision uint64
		Task     store.Task
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return err
	}
	if err := store.ValidateTask(args.Task); err != nil {
		return err
	}
	var err error
	b.onEditor(func() {
		h := b.h
		if args.Action == "disconnect" {
			if h.mcpCancel != nil {
				h.mcpCancel()
				h.mcpCancel = nil
			}
			h.authorPolicy = store.Task{}
			return
		}
		if h.doc.Visible().Revision != args.Revision {
			err = errors.New("CONFLICT")
			return
		}
		if args.Action == "end" {
			h.authorPolicy = store.Task{}
			return
		}
		if args.Action != "bind" || h.mcpCancel == nil {
			err = errors.New("MCP_DISCONNECTED")
			return
		}
		h.authorPolicy = args.Task
		h.authorPolicy.ID = store.Unique("task")
		h.authorPolicy.Owner = h.doc.Visible().DocumentID()
	})
	return err
}

type decision struct {
	Revision                        uint64
	ID, Digest, ReviewDigest, Scene string
	Groups                          []string
	Decisions, Mapping              O
	Split                           bool
}

func (b *editorServices) Reviews(action, raw string) (O, error) {
	var a decision
	if e := json.Unmarshal([]byte(raw), &a); e != nil {
		return nil, e
	}
	h := b.h
	r := h.doc.Read()
	if r.Revision != a.Revision {
		return nil, errors.New("CONFLICT")
	}
	cache := store.LocalReviews()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if action == "list" {
		return O{"proposals": cache.List(r.DocumentID())}, nil
	}
	if action == "accept" || action == "reject" || action == "discard" || action == "editGroup" {
		localDecision.Lock()
		defer localDecision.Unlock()
		var readonly bool
		b.onEditor(func() { readonly = h.readonly })
		if readonly {
			return nil, errors.New("READ_ONLY")
		}
	}
	p, e := cache.Load(r.DocumentID(), a.ID)
	if e != nil {
		return nil, e
	}
	if p.Digest != a.Digest {
		return nil, errors.New("REVIEW_REQUIRED")
	}
	out := O{"revision": r.Revision, "digest": p.Digest}
	if action == "load" {
		out["proposal"] = p
		return out, nil
	}
	if len(a.Groups) == 0 {
		return nil, errors.New("EMPTY_SELECTION")
	}
	for _, key := range a.Groups {
		if !slices.Contains(p.All(), key) {
			return nil, errors.New("INVALID_GROUP")
		}
	}
	if action == "repairTargets" || action == "editGroup" {
		if len(a.Groups) != 1 {
			return nil, errors.New("INVALID_GROUP")
		}
		if action == "repairTargets" {
			options, err := p.RepairTargets(r, a.Groups[0])
			if err != nil {
				return nil, err
			}
			out["references"] = options
			return out, nil
		}
		updated, err := p.EditGroup(r, a.Groups[0], a.Mapping, a.Split)
		if err != nil {
			return nil, err
		}
		if h.doc.Visible().Revision != r.Revision {
			return nil, errors.New("CONFLICT")
		}
		if err = cache.Replace(ctx, p, updated); err != nil {
			return nil, err
		}
		out["digest"] = updated.Digest
		b.onEditor(func() { h.reviewsChanged() })
		return out, nil
	}
	if action == "reject" || action == "discard" {
		if action == "discard" {
			e = cache.Remove(p)
		} else {
			e = cache.Finish(ctx, p, a.Groups, false)
		}
		if e == nil {
			b.onEditor(func() { h.reviewsChanged() })
		}
		return out, e
	}
	diff, e := p.Review(r, a.Groups, a.Decisions)
	if e != nil {
		return nil, e
	}
	out["review"] = diff
	if len(a.Decisions) > 0 {
		unresolved, err := p.Review(r, a.Groups, nil)
		if err == nil && len(unresolved.Conflicts) > 0 {
			all := slices.Clone(unresolved.Conflicts)
			for _, c := range diff.Conflicts {
				if !slices.ContainsFunc(all, func(o O) bool { return o["path"] == c["path"] }) {
					all = append(all, c)
				}
			}
			out["allConflicts"] = all
		}
	}
	if diff.Plan == nil {
		return out, nil
	}
	switch action {
	case "accept":
		if _, e = h.doc.CommitReview(p, a.Revision, a.Groups, a.Decisions, a.ReviewDigest); e != nil {
			return nil, e
		}
		if err := cache.Finish(ctx, p, a.Groups, true); err != nil {
			out["cacheWarning"] = true
		}
		b.onEditor(func() { h.refresh(); h.reviewsChanged() })
	case "diagnose":
		r.Plan = diff.Plan
		result, err := checkSnapshot(ctx, r, O{"visual": true})
		if err != nil {
			return nil, err
		}
		out["diagnostics"] = result
	case "compare":
		if a.Scene != "" {
			if before, err := r.Plan.InspectScene(a.Scene); err == nil {
				out["before"] = before
			}
			if after, err := diff.Plan.InspectScene(a.Scene); err == nil {
				out["after"] = after
			}
		}
	default:
		return nil, errors.New("INVALID_COMMAND")
	}
	return out, nil
}

func (b *editorServices) Example(kind, lang string) (O, error) {
	return store.NewExample(kind, lang, store.Unique("example")+"_")
}
