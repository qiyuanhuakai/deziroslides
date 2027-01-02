package mcp

import (
	"context"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (s *Service) authorWrite(ctx context.Context, r store.Snapshot, name string, a O) (O, error) {
	state := &s.author
	out := O{"revision": r.Revision, "document_id": r.DocumentID()}
	end := func() { state.guard = store.Task{}; state.clearPreview() }
	if name == "end_task" {
		if state.guard.ID == "" || state.guard.ID != a["task_id"] {
			return nil, problem("TASK_MISMATCH", "task_id")
		}
		end()
		out["status"] = "ended"
		return out, nil
	}
	if state.guard.Mode == "suggest" {
		return nil, problem("READ_ONLY_TASK", "mode")
	}
	if name == "resolve_proposal" {
		p, e := s.cache().Load(r.DocumentID(), store.Str(a["proposal_id"]))
		if e != nil {
			return nil, e
		}
		if a["digest"] != p.Digest {
			return nil, problem("CONFLICT", "digest")
		}
		ids := groupIDs(p, a)
		out["proposal_id"] = p.ID
		out["digest"] = p.Digest
		switch a["action"] {
		case "discard":
			if !state.saved[p.ID] {
				return nil, problem("AUTHOR_ONLY", "proposal_id")
			}
			if e = s.cache().Remove(p); e != nil {
				return nil, e
			}
			delete(state.saved, p.ID)
			if state.guard.ID == p.Task.ID {
				end()
			}
			out["status"] = "discarded"
		case "accept", "reject", "recheck":
			if a["action"] != "reject" {
				v, e := p.Review(r, ids, nil)
				if e != nil {
					return nil, e
				}
				reviewSummary(v, out)
			} else {
				for _, k := range ids {
					if !slices.Contains(p.All(), k) {
						return nil, invalid("group_ids")
					}
				}
			}
			out["pending_review"] = true
			out["status"] = "pending_review"
			out["group_ids"] = ids
			out["approval"] = "local_author_only"
		default:
			return nil, invalid("action")
		}
		if s.ReviewChanged != nil {
			s.ReviewChanged()
		}
		return out, nil
	}
	if name == "apply_changes" || store.Has(a, "preflight_id") {
		p := state.ticket
		if p == nil || p.Digest != a["preflight_id"] {
			return nil, problem("PREFLIGHT_REQUIRED", "preflight_id")
		}
		if state.sealed {
			if p.Base != r.Revision {
				return nil, problem("CONFLICT", "expected_revision")
			}
			if state.reviewOnly && name == "apply_changes" {
				return nil, problem("REQUIRES_REVIEW", "preflight_id")
			}
			if state.generation != s.grantFingerprint() {
				return nil, problem("PREFLIGHT_EXPIRED", "preflight_id")
			}
		}
		if name == "apply_changes" && p.Task.Mode != "direct" {
			return nil, problem("PROPOSAL_REQUIRED", "mode")
		}
		if name == "create_proposal" && p.Task.Mode != "proposal" {
			return nil, problem("TASK_MISMATCH", "mode")
		}
		review, e := p.Review(r, p.All(), nil)
		if e != nil {
			return nil, e
		}
		if len(review.Conflicts) > 0 {
			paths := []string{}
			for _, x := range review.Conflicts {
				paths = append(paths, store.Str(x["path"]))
			}
			return nil, problem("EDIT_CONFLICT", "groups", paths...)
		}
		out["task_id"] = p.Task.ID
		out["base_revision"] = p.Base
		if name == "apply_changes" {
			rev, e := s.Store.CommitReview(p, r.Revision, p.All(), nil, review.Digest)
			if e != nil {
				return nil, e
			}
			out["revision"] = rev
			out["status"] = "committed"
			out["changed_fields"] = len(review.Changes)
			applied := 0
			for _, g := range p.Groups {
				applied += g.Summary.Applied
			}
			if rev == r.Revision {
				applied = 0
			}
			out["applied"] = applied
			end()
			if s.Edited != nil && rev != r.Revision {
				s.Edited()
			}
			return out, nil
		}
		if e = s.cache().Save(ctx, p); e != nil {
			return nil, e
		}
		state.saved[p.ID] = true
		state.clearPreview()
		addSummary(p, out)
	} else {
		if name != "create_proposal" {
			return nil, invalid("name")
		}
		if store.Has(a, "mode") && a["mode"] != "proposal" {
			return nil, problem("TASK_MISMATCH", "mode")
		}
		a = store.Copy(a)
		a["mode"] = "proposal"
		var old *store.Proposal
		var e error
		if id := store.Str(a["proposal_id"]); id != "" {
			old, e = s.cache().Load(r.DocumentID(), id)
			if e != nil {
				return nil, e
			}
			if a["digest"] != old.Digest {
				return nil, problem("CONFLICT", "digest")
			}
			if len(store.List(a["groups"])) == 0 {
				return nil, invalid("groups")
			}
			if state.guard.ID != "" && state.guard.ID != old.Task.ID {
				return nil, problem("TASK_MISMATCH", "task_id")
			}
			if ids := old.Reviewable(); len(ids) > 0 {
				v, e := old.Review(r, ids, nil)
				if e != nil {
					return nil, e
				}
				if len(v.Conflicts) > 0 {
					return nil, problem("EDIT_CONFLICT", "groups")
				}
			}
			state.guard = old.Task
		}
		p, _, e := s.prepare(ctx, r, a, old)
		if e != nil {
			return nil, e
		}
		if old != nil {
			e = s.cache().Replace(ctx, old, p)
		} else {
			e = s.cache().Save(ctx, p)
		}
		if e != nil {
			return nil, e
		}
		state.guard = p.Task
		state.clearPreview()
		state.saved[p.ID] = true
		addSummary(p, out)
	}
	out["pending_review"] = true
	out["status"] = "pending_review"
	if s.ReviewChanged != nil {
		s.ReviewChanged()
	}
	return out, nil
}
