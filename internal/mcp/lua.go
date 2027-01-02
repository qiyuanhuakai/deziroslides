package mcp

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
)

func (s *Service) previewLua(ctx context.Context, r store.Snapshot, a, out O) (O, error) {
	if a["language"] != "lua" {
		return nil, luaauthor.LanguageError()
	}
	if !s.luaAllowed() || !s.boundTo(r) {
		return nil, problem("AUTHORING_NOT_GRANTED", "language")
	}
	if s.author.expired {
		return nil, problem("PREFLIGHT_EXPIRED", "task_id")
	}
	if s.author.baseline != nil && s.author.baseline.Revision != r.Revision {
		return nil, problem("CONFLICT", "expected_revision")
	}
	args := keys(a, "mode task_id reason scope task_constraints")
	sid := store.Str(a["scene_id"])
	scope := store.Obj(args["scope"])
	if id := store.Str(scope["scene_id"]); id != "" {
		if store.Has(scope, "scene_ids") || sid != "" && sid != id {
			return nil, invalid("scope")
		}
		scope = maps.Clone(scope)
		delete(scope, "scene_id")
		scope["scene_ids"] = []any{id}
		args["scope"] = scope
		sid = id
	}
	if ids := store.List(scope["scene_ids"]); len(ids) == 1 && sid == "" {
		sid = store.Str(ids[0])
	}
	fresh := a["new_document"] == true
	if !fresh && sid == "" || !sceneAllowed(s.author.guard, sid) || !sceneAllowed(store.Task{Scope: scope}, sid) {
		return nil, problem("OUT_OF_SCOPE", "scene_id")
	}
	if fresh && (r.Path != "" || r.Dirty || r.Book == nil || store.Digest(r.Doc) != store.Digest(store.NewPresentation())) {
		return nil, problem("NEW_DOCUMENT_REQUIRED", "new_document")
	}
	task, err := s.preflightTask(args)
	if err != nil {
		return nil, err
	}
	if s.ReadOnly != nil && s.ReadOnly() && task.Mode != "suggest" {
		return nil, problem("READ_ONLY_VERSION", "mode")
	}
	if a["output"] != nil && a["output"] != "summary" && a["output"] != "details" {
		return nil, invalid("output")
	}
	checks := store.List(a["checks"])
	for _, k := range checks {
		if !slices.Contains([]string{"layout", "visibility", "animation", "data_binding"}, store.Str(k)) {
			return nil, invalid("checks")
		}
	}
	if a["repair"] != nil && a["repair"] != "none" && a["repair"] != "safe" {
		return nil, invalid("repair")
	}
	req := compose.Request{Scene: sid}
	if !decodeArgs(keys(a, "binding_id source_digest parameters seed source"), &req) {
		return nil, invalid("source")
	}
	n := 0
	for _, k := range []string{"source", "source_ref", "replace_lines"} {
		if store.Has(a, k) {
			n++
		}
	}
	if n != 1 {
		return nil, invalid("source")
	}
	if key := store.Str(a["source_ref"]); key != "" {
		if !contract.Key(key) || s.Lua.Sources[key] == "" {
			return nil, problem("SOURCE_NOT_GRANTED", "source_ref")
		}
		req.Source = s.Lua.Sources[key]
	}
	if store.Has(a, "replace_lines") {
		b, err := s.readable(r, sid, req.Binding)
		if err != nil {
			return nil, err
		}
		if b.Ref() != req.Digest {
			return nil, problem("SOURCE_CHANGED", "source_digest")
		}
		req.Source, err = replaceLines(b, store.Obj(a["replace_lines"]))
		if err != nil {
			return nil, err
		}
	}
	ids := []string{}
	for _, v := range store.List(a["datasets"]) {
		if store.Str(v) == "" || store.Has(task.Scope, "dataset_ids") && !slices.Contains(store.List(task.Scope["dataset_ids"]), v) {
			return nil, problem("OUT_OF_SCOPE", "datasets")
		}
		ids = append(ids, store.Str(v))
	}
	o := s.options()
	o.Tables, err = compose.FromDocument(ctx, r.Doc, ids)
	if err != nil {
		return nil, err
	}
	head := r
	if fresh {
		head = store.Snapshot{}
	}
	grant := s.grantFingerprint()
	key := store.Digest([]any{grant, r.DocumentID(), r.Revision, sid, req.Binding, ids})
	if s.author.memoKey != key {
		s.author.memo = compose.Memo{}
		s.author.memoKey = key
	}
	o.Memo = &s.author.memo
	cand, err := compose.Run(ctx, head, req, o)
	if err != nil {
		return nil, err
	}
	if fresh {
		// Preview a replacement for the host's untouched initial slide only.
		// Existing work, even an empty saved page, is never removed.
		cand.Commands, err = freshOperations(cand)
		if err != nil {
			return nil, err
		}
	}
	args["operations"] = cand.Commands
	if cand.Review && task.Mode == "" {
		args["mode"] = "proposal"
	}
	// Preflight is intentionally shared with direct field edits. It does not
	// execute a script. The checked proposal carries only value differences.
	result, err := s.preflight(ctx, r, args, out)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			s.author.clearPreview()
		}
	}()
	if result["skipped"] != 0 {
		return nil, problem("PROTECTED_FIELD", "scope")
	}
	if s.Store.Read().Revision != r.Revision || grant != s.grantFingerprint() {
		return nil, problem("CONFLICT", "expected_revision")
	}
	s.author.sealed = true
	s.author.reviewOnly = cand.Review
	s.author.generation = grant
	result["scenes"] = cand.Reports
	result["metrics"] = cand.Metrics
	result["requires_review"] = cand.Review
	result["ready"] = result["ready"] == true && !cand.Review
	if cand.Review {
		result["code"] = "requires_review"
		result["next_actions"] = []string{"inspect_visuals", "request local author review"}
	}

	if len(cand.Reports) == 1 {
		report := cand.Reports[0]
		result["source_digest"], result["input_digest"], result["binding_id"] = report.Digest, report.Input, report.ID
	}
	if len(checks) > 0 || a["repair"] == "safe" {
		result, err = s.audit(ctx, r, args, result, cand.Reports, a["repair"] == "safe" && !cand.Review)
		if err != nil {
			return nil, err
		}
		if result["skipped"] != 0 {
			return nil, problem("PROTECTED_FIELD", "scope")
		}
		req := O{"preflight_id": result["preflight_id"], "visual": true, "motion": true}
		if sid != "" {
			req["scene_id"] = sid
		}
		inspection, err := s.inspect(ctx, r, req)
		if err != nil {
			return nil, err
		}
		result["inspection"] = inspection
		result["coverage"] = O{"checks": checks, "continuous": false, "not_checked": []string{"unsampled intervals", "scientific conclusions"}}
	}
	if s.Store.Read().Revision != r.Revision {
		return nil, problem("CONFLICT", "expected_revision")
	}
	if a["output"] != "details" {
		delete(result, "groups")
	}
	ok = true
	return result, nil
}
func freshOperations(c *compose.Candidate) ([]any, error) {
	p, err := c.Preview(store.Task{})
	if err != nil {
		return nil, err
	}
	ops := []any{}
	for _, v := range c.Commands {
		if store.Obj(v)["type"] == "upsert_record" {
			ops = append(ops, v)
		}
	}
	for i, page := range p.Book.Pages {
		id := page.SceneID()
		sc := p.Book.Get("scenes", id)
		slide := maps.Clone(page.Slide)
		if id == "s1" {
			patch := maps.Clone(sc)
			delete(patch, "id")
			delete(slide, "id")
			delete(slide, "sceneId")
			ops = append(ops, O{"type": "set_scene", "scene_id": "s1", "patch": patch, "required": true}, O{"type": "update_slide", "slide_id": "p1", "patch": slide, "required": true})
		} else {
			slide["id"] = fmt.Sprintf("script.page.%d", i+1)
			ops = append(ops, O{"type": "insert_slide", "slide": slide, "scene": sc, "required": true})
		}
	}
	if p.Book.Get("scenes", "s1") == nil {
		ops = append(ops, O{"type": "delete_slide", "slide_id": "p1", "required": true})
	}
	return ops, nil
}

// capture_target is a short-lived, host-created path. No caller path or
// unrelated frame data is passed to the renderer.
func (s *Service) inspectFrames(ctx context.Context, r store.Snapshot, a, out O) (O, error) {
	frames := store.List(a["frames"])
	if len(frames) < 1 || len(frames) > 24 {
		return nil, invalid("frames")
	}
	shots := []O{}
	completed := false
	defer func() {
		if !completed && s.Release != nil {
			for _, v := range shots {
				s.Release(store.Str(v["preview_id"]))
			}
		}
	}()
	var prior O
	for _, v := range frames {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := checkedRequest(a, v)
		if err != nil {
			return nil, err
		}
		req["capture_backend"] = store.Obj(out["layout"])["renderer"]
		info, err := s.call(ctx, "wait_for_render_settle", req, r)
		if err != nil {
			return nil, err
		}
		shot := keys(info, "preview_id capture_target capture_source scene_id step_id width height")
		maps.Copy(shot, keys(req, "scene_id slide_id step_id step_index position_ms progress"))
		shot["diff"] = compareImages(prior, info)
		shots = append(shots, shot)
		prior = keys(info, "bounds content_digest")
	}
	completed = true
	out["frames"] = shots
	out["checked_samples"] = len(shots)
	out["continuous"] = false
	return out, nil
}
