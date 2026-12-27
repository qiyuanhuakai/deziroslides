package mcp

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var motionTools = map[string]string{
	"get_motion_catalog": "Read the v1 motion action catalog, JSON schema, easing defaults and document capabilities.",
	"get_motion_targets": "List local target IDs, stable keys, bindings, object paths and current tracks without reading unrelated media.",
	"preflight_motion":   "Validate a declarative v1 plan without changing the document. Return stops, matches, channels and diagnostics.",
	"apply_motion":       "Apply a v1 plan as one undoable batch. A request_id may be retried with the same expected_revision and body.",
}

type receipt struct {
	hash     [32]byte
	revision uint64
}
type receipts struct {
	sync.Mutex
	byID  map[string]receipt
	order []string
}

func motionArgs(name string, props O) []string {
	id := O{"type": "string", "minLength": 1, "maxLength": 512}
	if name == "get_motion_catalog" {
		return []string{}
	}
	if name == "get_motion_targets" {
		props["scene_id"] = id
		props["step_index"] = O{"type": "integer", "minimum": 0}
		return []string{"scene_id"}
	}
	props["plan"] = O{"type": "object", "required": []string{"version", "sceneId", "steps"}, "properties": O{
		"version": O{"const": 1}, "sceneId": id, "style": id, "replace": O{"type": "boolean"},
		"steps": O{"type": "array", "maxItems": 1024, "items": O{"type": "object", "required": []string{"id", "actions"}}}}}
	props["expected_revision"] = O{"type": "integer", "minimum": 0}
	if name == "apply_motion" {
		props["request_id"] = id
		return []string{"expected_revision", "request_id", "plan"}
	}
	return []string{"expected_revision", "plan"}
}

func targets(r store.Snapshot, sid string, i int) (O, error) {
	if r.Book == nil || r.Book.Scenes[sid] == nil {
		return nil, invalid("scene_id")
	}
	p := r.Book.Scenes[sid]
	if i < 0 || i > len(p.Steps) {
		return nil, invalid("step_index")
	}
	s := p.At(i).S
	out := []O{}
	scene := r.Book.Get("scenes", sid)
	for _, id := range s.Order {
		o := s.Elements[id]
		if o["x-master"] == true {
			continue
		}
		kind := o["x-kind"]
		if kind == nil {
			kind = o["type"]
		}
		out = append(out, O{"id": id, "kind": kind, "name": o["x-name"], "visible": s.Shown(id), "key": o["x-continuityId"], "datasetId": o["x-datasetId"], "layerId": o["x-layerId"], "parentId": o["parentId"], "path": []string{sid, id}, "bounds": []any{o["x"], o["y"], o["w"], o["h"]}})
	}
	defs := []O{}
	for _, x := range store.List(scene["steps"]) {
		st := store.Obj(x)
		defs = append(defs, O{"id": st["id"], "motion": st["motion"], "ops": st["ops"]})
	}
	return O{"scene_id": sid, "revision": r.Revision, "targets": out, "steps": defs, "bindings": scene["bindings"], "named_views": scene["namedViews"]}, nil
}

func motionRequest(r store.Snapshot, plan O) ([]any, O, error) {
	sid := store.Str(plan["sceneId"])
	if store.Num(plan["version"], 0) != 1 || r.Book == nil || r.Book.Scenes[sid] == nil {
		return nil, nil, invalid("plan/sceneId")
	}
	steps := store.List(store.Copy(plan)["steps"])
	if steps == nil || len(steps) > 1024 {
		return nil, nil, invalid("plan/steps")
	}
	for i, raw := range steps {
		s := store.Obj(raw)
		if store.List(s["actions"]) == nil {
			return nil, nil, invalid("plan/steps/actions")
		}
		for j, v := range store.List(s["actions"]) {
			a := store.Obj(v)
			if a == nil {
				return nil, nil, invalid("plan/steps/actions")
			}
			if !store.Has(a, "version") {
				a["version"] = 1
			}
			if !store.Has(a, "id") {
				a["id"] = fmt.Sprintf("motion_%d_%s_%d", i, store.Str(s["id"]), j)
			}
			if !store.Has(a, "targets") {
				a["targets"] = []any{}
			}
			if plan["style"] != nil && a["style"] == nil && a["locked"] != true {
				a["style"] = plan["style"]
			}
		}
	}
	cmds := []any{O{"type": "set_motion", "scene_id": sid, "steps": steps, "replace": plan["replace"] == true}}
	preview, err := store.PreviewCommands(r.Plan, sid, cmds)
	if err != nil {
		return nil, nil, err
	}
	order, stops, matches := []O{}, []O{}, []O{}
	issues := []O{}
	w, h := store.Viewport(preview.Doc)
	total, fade, created, removed := 0, 0, 0, 0
	for i, st := range preview.Steps {
		for _, t := range st.Tracks {
			if t.Action == "create" {
				created++
			}
			if t.Action == "delete" {
				removed++
			}
		}
		for _, t := range st.Motion {
			a := t.Spec
			targets := store.List(a["targets"])
			order = append(order, O{"id": a["id"], "kind": a["kind"], "targets": targets, "step": i + 1, "start": t.Start, "end": t.End, "durationMs": t.End - t.Start})
			if a["kind"] == "fade" || a["kind"] == "fadeOut" {
				fade++
			}
			if a["to"] != nil {
				matches = append(matches, O{"from": targets, "to": a["to"], "pairs": a["pairs"], "match": a["match"]})
			}
			for _, key := range targets {
				id := store.Str(key)
				if el := st.S.Elements[id]; el != nil && el["type"] != "edge" {
					m := st.S.World(id)
					c := st.S.Camera
					x, y := m[3]-store.Num(c["x"], w/2), m[7]-store.Num(c["y"], h/2)
					z := store.Num(c["zoom"], 1)
					f := store.Num(c["perspective"], 1200)
					scale := z * f / math.Max(100, f-m[11])
					if math.Abs(x*scale) > w/2 || math.Abs(y*scale) > h/2 || m[11] > f-100 {
						issues = append(issues, O{"code": "PROJECTION_BOUNDS", "id": id, "action": a["id"]})
					}
					if store.Str(el["x-kind"]) == "image" && a["match"] == "path" {
						issues = append(issues, O{"code": "RASTER_FALLBACK", "id": id, "action": a["id"]})
					}
				}
			}
		}
		total += st.Duration
		stops = append(stops, O{"stepId": preview.ID(i + 1), "durationMs": st.Duration, "end": total, "enter": st.Enter})
	}
	needed, optional := dzs.Features(store.O{"scenes": []any{O{"steps": stepsForFeatures(steps)}}})
	return cmds, O{"revision": r.Revision, "scene_id": sid, "order": order, "stops": stops, "durationMs": total, "matches": matches, "diagnostics": issues, "requiredFeatures": needed, "optionalFeatures": optional, "created": created, "removed": removed, "fade_fraction": float64(fade) / float64(max(1, len(order)))}, nil
}
func stepsForFeatures(steps []any) []any {
	out := []any{}
	for _, s := range steps {
		out = append(out, O{"motion": store.Obj(s)["actions"]})
	}
	return out
}

func (s *Service) motionCall(name string, a O) (O, error) {
	if name == "get_motion_catalog" {
		return O{"version": 1, "catalog": store.MotionCatalog(), "features": strings.Fields("motion.timeline.v1 motion.keyframes.v1 motion.sequence.v1 motion.geometry.v1 space.map.v1 views.layout.v1 motion.decoration.v1")}, nil
	}
	if name == "get_motion_targets" {
		return targets(s.Store.Read(), store.Str(a["scene_id"]), int(store.Num(a["step_index"], 0)))
	}
	id := store.Str(a["request_id"])
	commit := name == "apply_motion"
	var sum [32]byte
	if commit {
		if s.ReadOnly != nil && s.ReadOnly() {
			return nil, fmt.Errorf("READ_ONLY_VERSION")
		}
		if len(id) == 0 || len(id) > 512 {
			return nil, invalid("request_id")
		}
		b, err := json.Marshal(a)
		if err != nil {
			return nil, invalid("plan")
		}
		sum = sha256.Sum256(b)
		s.receipts.Lock()
		defer s.receipts.Unlock()
		if existing, ok := s.receipts.byID[id]; ok {
			if existing.hash != sum {
				return nil, &store.Problem{Code: "REQUEST_ID_REUSED", Path: "/request_id"}
			}
			return O{"revision": existing.revision, "request_id": id, "replayed": true}, nil
		}
	}
	r := s.Store.Read()
	if store.Num(a["expected_revision"], -1) != float64(r.Revision) {
		return nil, &store.Problem{Code: "CONFLICT", Path: "/expected_revision"}
	}
	commands, report, err := motionRequest(r, store.Obj(a["plan"]))
	if err != nil {
		return nil, err
	}
	result, err := s.Store.CommandsFor(r.Revision, commands, true, !commit, s.author.guard)
	if err != nil {
		return nil, err
	}
	if commit {
		if s.receipts.byID == nil {
			s.receipts.byID = map[string]receipt{}
		}
		if len(s.receipts.order) >= 256 {
			delete(s.receipts.byID, s.receipts.order[0])
			s.receipts.order = s.receipts.order[1:]
		}
		s.receipts.byID[id] = receipt{sum, result.Revision}
		s.receipts.order = append(s.receipts.order, id)
		report["revision"] = result.Revision
		report["request_id"] = id
		if s.Edited != nil && result.Revision != r.Revision {
			s.Edited()
		}
	}
	return report, nil
}
