package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func pageOf[T any](items []T, a, output O) error {
	n, k := store.Num(a["limit"], 50), store.Num(a["offset"], 0)
	if n < 1 || n > 200 || k < 0 || k > float64(len(items)) || float64(int(n)) != n || float64(int(k)) != k {
		return invalid("offset")
	}
	end := min(len(items), int(k+n))
	output["items"] = items[int(k):end]
	if end == int(k) {
		output["items"] = []any{}
	}
	output["offset"], output["total"] = k, len(items)
	if end < len(items) {
		output["next_offset"] = end
	}
	return nil
}
func keys(obj O, fields string) O {
	out := O{}
	for _, k := range strings.Fields(fields) {
		if store.Has(obj, k) {
			out[k] = obj[k]
		}
	}
	return out
}

// Use a field allowlist for context lists. Files may carry optional
// extensions with arbitrary data, including presenter-only material.
func summaryList(items any, fields string) []O {
	out := []O{}
	for _, x := range store.List(items) {
		out = append(out, keys(store.Obj(x), fields))
	}
	return out
}

const outlineFields = "id slideId title question conclusion visual durationMs optional source materialId"
const beatFields = "id title question stepIds entityIds routeId durationMs source publicText materialId requiresSource citationIds"

func (s *Service) authorRead(ctx context.Context, r store.Snapshot, name string, a O) (O, error) {
	out := O{"document_id": r.DocumentID(), "revision": r.Revision}
	if route := store.Str(a["route"]); name != "inspect_visuals" && route != "" && (r.Book == nil || r.Book.Get("routes", route) == nil) {
		return nil, problem("NOT_FOUND", "route", route)
	}
	switch name {
	case "preview_lua", "get_lua_source", "search_package_exports", "get_package_export", "inspect_dataset":
		return s.extensionRead(ctx, r, name, a, out)
	case "get_authoring_context", "query_semantics":
		f := maps.Clone(a)
		if f == nil {
			f = O{}
		}
		if name == "get_authoring_context" {
			if err := s.contextChanges(r, a, out); err != nil {
				return nil, err
			}
			if s.Selection != nil {
				out["selection"] = s.Selection()
			}
			if !hasSelector(a) && !store.Has(a, "component_id") && !store.Has(a, "route") && s.Active != nil {
				if sid := s.Active(); sid != "" {
					f["scene_id"] = sid
				}
			}
			s.addPackageInfo(r, out, store.Str(f["scene_id"]))
			out["target"] = keys(f, "scene_id slide_id component_id step_id element_id route")
			out["task"] = s.author.guard
			out["default_mode"] = "direct"
			out["brief"] = keys(store.Obj(r.Doc["brief"]), "audience durationMs goal output decisions protected mode")
			out["outline"] = summaryList(r.Doc["outline"], outlineFields)
			out["style"] = keys(store.Obj(r.Doc["meta"]), "themeId title viewport x-defaultFont")
			out["protections"] = summaryList(r.Doc["protections"], "id level sceneId slideId elementId stepId collection recordId property subtree")
			out["routes"] = summaryList(r.Doc["routes"], "id title slideIds stops")
			out["dependency_entry"] = "trace_dependencies"
			out["pending_reviews"] = s.cache().List(r.DocumentID())
			if r.Book != nil {
				pages := []O{}
				var ms int
				for _, page := range r.Book.Pages {
					if f["slide_id"] != nil && page.ID() != f["slide_id"] || f["scene_id"] != nil && page.SceneID() != f["scene_id"] {
						continue
					}
					if id := store.Str(f["route"]); id != "" && !slices.Contains(store.List(r.Book.Get("routes", id)["slideIds"]), any(page.ID())) {
						continue
					}
					scene := r.Book.Get("scenes", page.SceneID())
					if cid := store.Str(f["component_id"]); cid != "" && !slices.ContainsFunc(store.List(scene["instances"]), func(x any) bool { return store.Obj(x)["componentId"] == cid }) {
						continue
					}
					local := r.Book.Scenes[page.SceneID()]
					d := 0
					for _, st := range local.Steps {
						d += st.Duration
					}
					ms += d
					pages = append(pages, O{"slide_id": page.ID(), "scene_id": page.SceneID(), "title": page.Title(), "steps": len(local.Steps), "motion_ms": d, "beats": summaryList(scene["beats"], beatFields)})
				}
				out["pages"] = pages
				out["motion_ms"] = ms
			}
		}
		if err := pageOf(r.SemanticRows(f), a, out); err != nil {
			return nil, err
		}
	case "trace_dependencies":
		items, e := r.Dependencies(a)
		if e != nil {
			return nil, e
		}
		if e = pageOf(items, a, out); e != nil {
			return nil, e
		}
	case "plan_narrative":
		return narrative(r, a, out)
	case "get_proposal":
		if !store.Has(a, "proposal_id") {
			return out, pageOf(s.cache().List(r.DocumentID()), a, out)
		}
		p, err := s.cache().Load(r.DocumentID(), store.Str(a["proposal_id"]))
		if err != nil {
			return nil, err
		}
		addSummary(p, out)
		review, e := p.Review(r, groupIDs(p, a), nil)
		if e != nil {
			out["needs_attention"] = store.FileError(e)
		} else {
			reviewSummary(review, out)
		}
	case "preflight_changes":
		return s.preflight(ctx, r, a, out)
	case "inspect_visuals":
		return s.inspect(ctx, r, a)
	default:
		return nil, invalid("name")
	}
	return out, nil
}
func groupIDs(p *store.Proposal, a O) []string {
	if !store.Has(a, "group_ids") {
		return p.All()
	}
	ids := []string{}
	for _, v := range store.List(a["group_ids"]) {
		ids = append(ids, store.Str(v))
	}
	return ids
}
func reviewSummary(v *store.Comparison, o O) {
	o["conflicts"] = publicConflicts(v.Conflicts)
	o["review_digest"] = v.Digest
	o["warnings"] = v.Warnings
	o["changed_fields"] = len(v.Changes)
}
func addSummary(p *store.Proposal, o O) {
	o["proposal_id"] = p.ID
	o["base_revision"] = p.Base
	o["digest"] = p.Digest
	o["task"] = p.Task
	o["task_id"] = p.Task.ID
	o["mode"] = p.Task.Mode
	o["duration_ms"] = p.Duration
	groups := []O{}
	var count, skipped int
	for _, g := range p.Groups {
		fields := []O{}
		for _, d := range g.Changes {
			x := O{"path": d.Path, "source": d.PreviousOrigin, "operation": "replace"}
			if d.Added {
				x["operation"] = "add"
			} else if d.Removed {
				x["operation"] = "remove"
			}
			if d.Protection != "" {
				x["level"] = d.Protection
				x["reason"] = d.Reason
			}
			// Values belong in an explicitly requested local review, not a summary.
			fields = append(fields, x)
		}
		count += len(fields)
		skipped += len(g.Summary.Skipped)
		groups = append(groups, O{"id": g.ID, "title": g.Title, "requires": g.Requires, "fields": fields, "affected": g.Summary.Affected, "applied": g.Summary.Applied, "skipped": g.Summary.Skipped, "warnings": g.Summary.Warnings})
	}
	o["groups"] = groups
	o["reviewable_group_ids"] = p.Reviewable()
	o["changed_fields"] = count
	o["skipped"] = skipped
}
func narrative(r store.Snapshot, a, out O) (O, error) {
	outline := store.List(a["outline"])
	if len(outline) == 0 || len(outline) > 2048 {
		return nil, invalid("outline")
	}
	materials := map[string]string{}
	if len(store.List(a["materials"])) > 2048 {
		return nil, invalid("materials")
	}
	for _, v := range store.List(a["materials"]) {
		m := store.Obj(v)
		id := strings.TrimSpace(store.Str(m["id"]))
		if id == "" {
			return nil, invalid("materials")
		}
		if _, ok := materials[id]; ok {
			return nil, problem("DUPLICATE_ID", "materials", id)
		}
		// Do not infer attribution from a title, path, or attachment.
		materials[id] = strings.TrimSpace(store.Str(m["citation"]))
	}
	seen := map[string]bool{}
	pages := []O{}
	gaps := []O{}
	fillSource := func(o O) {
		key := store.Str(o["materialId"])
		if key == "" {
			return
		}
		citation, ok := materials[key]
		if !ok {
			gaps = append(gaps, O{"field": "materialId", "id": o["id"], "materialId": key, "status": "unmatched"})
		} else if strings.TrimSpace(store.Str(o["source"])) == "" && citation != "" {
			o["source"] = citation
		}
	}
	var duration float64
	outline = slices.Clone(outline)
	for i, x := range outline {
		o := keys(store.Obj(x), outlineFields)
		fillSource(o)
		outline[i] = o
		id := store.Str(o["id"])
		if id == "" || seen[id] || store.Str(o["title"]) == "" {
			return nil, invalid("outline")
		}
		seen[id] = true
		duration += store.Num(o["durationMs"], 0)
		for _, k := range strings.Fields("question conclusion source visual durationMs") {
			if !store.Has(o, k) || k != "durationMs" && strings.TrimSpace(store.Str(o[k])) == "" || k == "durationMs" && store.Num(o[k], 0) <= 0 {
				gaps = append(gaps, O{"id": id, "field": k, "status": "missing"})
			}
		}
		page := keys(o, outlineFields)
		page["status"] = "planned"
		if k := store.Str(o["slideId"]); k != "" {
			if r.Book == nil || r.Book.Get("slides", k) == nil {
				gaps = append(gaps, O{"id": id, "field": "slideId", "status": "unmatched"})
			} else {
				page["status"] = "linked"
			}
		}
		pages = append(pages, page)
	}
	ops := []any{O{"type": "set_outline", "outline": outline}}
	beats := []O{}
	for _, raw := range store.List(a["beats"]) {
		beat := store.Obj(raw)
		sid := store.Str(beat["scene_id"])
		if sid == "" {
			return nil, invalid("beats")
		}
		record := keys(beat, beatFields)
		fillSource(record)
		if record["requiresSource"] == true && strings.TrimSpace(store.Str(record["source"])) == "" && len(store.List(record["citationIds"])) == 0 {
			gaps = append(gaps, O{"id": record["id"], "field": "source", "status": "missing"})
		}
		beats = append(beats, O{"scene_id": sid, "record": record})
		ops = append(ops, O{"type": "upsert_scene_item", "collection": "beats", "scene_id": sid, "record": record})
	}
	for _, route := range store.List(a["routes"]) {
		ops = append(ops, O{"type": "upsert_record", "collection": "routes", "record": route})
	}
	if _, _, err := r.Candidate(ops, store.Task{Mode: "suggest"}); err != nil {
		return nil, err
	}
	out["pages"] = pages
	out["beats"] = beats
	out["routes"] = a["routes"]
	out["duration_ms"] = duration
	out["gaps"] = gaps
	out["operations"] = ops
	out["persisted"] = false
	return out, nil
}
func (s *Service) preflightTask(a O) (store.Task, error) {
	var task store.Task
	if !decodeArgs(a, &task) {
		return store.Task{}, invalid("task_id")
	}
	guard := s.author.guard
	if guard.ID != "" {
		fields := O{}
		raw, _ := json.Marshal(guard)
		_ = json.Unmarshal(raw, &fields)
		for _, k := range strings.Fields("task_id scope mode task_constraints") {
			if store.Has(a, k) && store.Digest(a[k]) != store.Digest(fields[k]) {
				return store.Task{}, problem("TASK_MISMATCH", k, guard.ID)
			}
		}
		task = guard
	}
	if err := store.ValidateTask(task); err != nil {
		return store.Task{}, err
	}

	return task, nil
}
func (s *Service) prepare(ctx context.Context, r store.Snapshot, a O, previous ...*store.Proposal) (*store.Proposal, *store.Plan, error) {
	task, taskErr := s.preflightTask(a)
	if taskErr != nil {
		return nil, nil, taskErr
	}
	if store.Has(a, "operations") && store.Has(a, "groups") {
		return nil, nil, invalid("groups")
	}
	var groups []store.ChangeGroup
	if store.Has(a, "groups") {
		var data struct {
			Groups []store.ChangeGroup `json:"groups"`
		}
		if !decodeArgs(a, &data) {
			return nil, nil, invalid("groups")
		}
		groups = data.Groups
	} else {
		groups = []store.ChangeGroup{{ID: "changes", Title: task.Reason, Operations: store.List(a["operations"])}}
	}
	if err := s.expandPackages(ctx, r, groups, task); err != nil {
		return nil, nil, err
	}
	if len(previous) > 0 && previous[0] != nil {
		return previous[0].Amend(r, groups)
	}
	if s.author.expired {
		return nil, nil, problem("PREFLIGHT_EXPIRED", "task_id", task.ID)
	}
	if s.author.automatic && task.Mode == "direct" && !store.Has(a, "mode") {
		task.Mode = ""
	}
	// Re-preflighting the same active task against an advanced revision must
	// not turn a concurrent edit into consent to overwrite it.
	if base := s.author.baseline; base != nil && base.Revision != r.Revision {
		candidate, _, e := store.PrepareProposal(*base, task, groups)
		if e != nil {
			return nil, nil, e
		}
		checked, e := candidate.Review(r, candidate.All(), nil)
		if e != nil {
			return nil, nil, e
		}
		if len(checked.Conflicts) > 0 {
			paths := []string{}
			for _, row := range checked.Conflicts {
				paths = append(paths, store.Str(row["path"]))
			}
			return nil, nil, problem("EDIT_CONFLICT", "groups", paths...)
		}
		return candidate, checked.Plan, nil
	}
	return store.PrepareProposal(r, task, groups)
}
func (s *Service) inspect(ctx context.Context, r store.Snapshot, a O) (O, error) {
	var p *store.Proposal
	var e error
	if store.Has(a, "proposal_id") && store.Has(a, "preflight_id") {
		return nil, invalid("preflight_id")
	}
	if store.Has(a, "proposal_id") {
		p, e = s.cache().Load(r.DocumentID(), store.Str(a["proposal_id"]))
		if e != nil {
			return nil, e
		}
	}
	if store.Has(a, "preflight_id") {
		p = s.author.ticket
		if p == nil || p.Digest != a["preflight_id"] {
			return nil, problem("PREFLIGHT_REQUIRED", "preflight_id")
		}
	}
	if p != nil && s.author.ticket == p && s.author.sealed && p.Base != r.Revision {
		return nil, problem("CONFLICT", "expected_revision")
	}
	if p != nil && p == s.author.ticket && s.author.checked != nil && p.Base == r.Revision && len(store.List(a["group_ids"])) == 0 {
		r.Plan = s.author.checked
	} else if p != nil {
		v, err := p.Review(r, groupIDs(p, a), nil)
		if err != nil {
			return nil, err
		}
		if len(v.Conflicts) > 0 {
			return O{"ok": false, "conflicts": publicConflicts(v.Conflicts)}, nil
		}
		r.Plan = v.Plan
	}
	if route := store.Str(a["route"]); route != "" && (r.Book == nil || r.Book.Get("routes", route) == nil) {
		return nil, problem("NOT_FOUND", "route", route)
	}
	if len(store.List(a["interactions"])) > 512 {
		return nil, invalid("interactions")
	}
	out := O{"document_id": r.DocumentID(), "revision": r.Revision, "candidate": p != nil}
	if s.CheckLayout != nil {
		req := maps.Clone(a)
		if !store.Has(a, "visual") {
			req["visual"] = true
		}
		if r.Book != nil && store.Obj(a["stop"]) != nil {
			at := O{}
			if _, err := s.target(r, req, at); err != nil {
				return nil, err
			}
			req["slide_id"] = at["slide_id"]
		}
		if key := store.Str(req["slide_id"]); key != "" && r.Book != nil {
			page, ok := r.Book.Page(key)
			if !ok {
				return nil, problem("NOT_FOUND", "slide_id", key)
			}
			req["pages"] = strconv.Itoa(page.Number)
			if scene := store.Str(req["scene_id"]); scene != "" && scene != page.SceneID() {
				return nil, invalid("scene_id")
			}
			delete(req, "scene_id")
		}
		report, err := s.CheckLayout(ctx, r, req)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, report)
	} else if a["capture"] != true && !store.Has(a, "frames") {
		return nil, problem("LAYOUT_UNAVAILABLE", "target")
	}
	if store.Has(a, "frames") {
		return s.inspectFrames(ctx, r, a, out)
	}
	if a["capture"] == true {
		req := maps.Clone(a)
		if !store.Has(a, "step_id") && !store.Has(a, "step_index") && !store.Has(a, "stop") {
			req["step_index"] = 0.
		}
		// Keep the image on the measured backend, including an explicit
		// HTML check and a capability fallback on a desktop session.
		req["capture_backend"] = store.Obj(out["layout"])["renderer"]
		preview, err := s.call(ctx, "wait_for_render_settle", req, r)
		if err != nil {
			return nil, err
		}
		out["preview"] = preview
	}
	return out, nil
}

func (s *Service) preflight(ctx context.Context, r store.Snapshot, a, out O) (O, error) {
	packages := packageOperations(a)
	var generation string
	if packages {
		generation = s.grantFingerprint()
	}
	p, checked, err := s.prepare(ctx, r, a)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if packages && (r.Revision != p.Base || r.Revision != s.Store.Read().Revision || generation != s.grantFingerprint()) {
		return nil, problem("CONFLICT", "expected_revision")
	}
	if s.author.baseline == nil {
		s.author.baseline = &r
		s.author.automatic = !store.Has(a, "mode") && s.author.guard.Mode == ""
	}
	s.author.ticket = p
	s.author.checked = checked
	s.author.sealed = packages
	s.author.reviewOnly = false
	s.author.generation = generation
	s.author.guard = p.Task
	s.author.expires = time.Now().Add(30 * time.Minute)
	addSummary(p, out)
	delete(out, "proposal_id")
	out["preflight_id"] = p.Digest
	out["ready"] = p.Task.Mode == "direct"
	out["persisted"] = false
	if s.author.automatic && p.Task.Mode == "proposal" {
		out["mode_reason"] = "multiple_groups_or_shared_impact"
	}

	return out, nil
}
