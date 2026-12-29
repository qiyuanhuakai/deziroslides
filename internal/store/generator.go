package store

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// A frozen result still owns its ordinary object and step IDs.
func NextGeneratorID(sc O) string {
	used := map[string]bool{}
	for _, row := range List(Obj(sc["base"])["elements"]) {
		id := Str(Obj(row)["id"])
		for _, part := range strings.SplitN(id, "_", 4) {
			if strings.HasPrefix(part, "items") {
				used[part] = true
			}
		}
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("items%d", i)
		if !used[id] && Find(sc, "generators", id) == nil && Find(sc, "steps", "rule_"+id) == nil {
			return id
		}
	}
}

// A generator only runs at authoring time. The ordinary shapes, connectors
// and steps are the portable result; no rule or source table travels with
// the HTML player. The author can keep editing those shapes in place.
type ruleState struct {
	ruleOutput
	base, steps, events []any
}

func materialize(model O, deadline time.Time) (ruleState, error) {
	var state ruleState
	if model == nil {
		return state, nil
	}
	id := Str(model["id"])
	if _, ok := model["animate"].(bool); Has(model, "animate") && !ok || Num(model["version"], 0) != 1 || !generatorName.MatchString(id) {
		return state, issue("INVALID_ARGUMENT", "/generators/version", id)
	}
	output, err := generate(id, Obj(model["rule"]), deadline)
	if err != nil {
		return state, err
	}
	state.ruleOutput = output
	state.base = output.elements
	if Has(model, "from") && (model["animate"] != true || Obj(model["from"]) == nil) {
		return state, issue("INVALID_ARGUMENT", "/generators/from", id)
	}
	if model["animate"] != true {
		return state, nil
	}
	var prev ruleOutput
	if Has(model, "from") {
		prev, err = generate(id, Obj(model["from"]), deadline)
		if err != nil {
			return state, err
		}
	}
	before, after := recordMap(prev.elements, "id"), recordMap(output.elements, "id")
	state.base = make([]any, 0, len(prev.elements)+len(output.elements))
	sid := "rule_" + id
	ops := []any{}
	add := func(target, action, kind string, patch O) {
		at, ms := 0., 430.
		if action == "show" {
			at, ms = 165., 265.
		} else if action == "hide" {
			ms = 220.
		}
		op := O{"op_id": sid + "_" + target, "targetId": target, "at": at, "action": action, "anim": O{"type": kind, "duration": ms}}
		if action == "update" {
			op["set"] = patch
		}
		ops = append(ops, op)
		state.events = append(state.events, O{"id": op["op_id"], "kind": action, "targetId": target, "stepId": sid})
	}
	for _, v := range output.elements {
		item := Obj(v)
		key := Str(item["id"])
		if prior := before[key]; prior == nil {
			item = With(item, O{"visible": false})
			add(key, "show", "fade", nil)
		} else if item["type"] == "shape" {
			// Text and color remain hand editable. Only the changed geometry
			// gets a transition. All other fields stay on the persistent shape.
			patch := O{}
			item = maps.Clone(item)
			for _, k := range []string{"x", "y", "w", "h", "rotateZ"} {
				a, b := Num(prior[k], 0), Num(item[k], 0)
				if a != b {
					item[k] = a
					patch[k] = b
				}
			}
			if len(patch) > 0 {
				add(key, "update", "morph", patch)
			}
		}
		state.base = append(state.base, item)
	}
	for _, v := range prev.elements {
		key := Str(Obj(v)["id"])
		if after[key] == nil {
			state.base = append(state.base, v)
			add(key, "hide", "fade", nil)
		}
	}
	if len(ops) > 0 {
		state.steps = []any{O{"id": sid, "title": id, "minDurationMs": 430., "ops": ops}}
	}
	return state, nil
}

func checkGenerators(scene O, path string) error {
	rows := List(scene["generators"])
	if len(rows) == 0 {
		if Has(scene, "generators") && rows == nil {
			return issue("INVALID_ARGUMENT", path)
		}
		return nil
	}
	if len(rows) > 16 {
		return issue("GENERATOR_LIMIT", path)
	}
	if _, err := indexCollection(rows, path); err != nil {
		return err
	}
	remaining := maxSceneMembers
	for i, v := range rows {
		state, err := materialize(Obj(v), time.Time{})
		if err != nil {
			return err
		}
		remaining -= len(state.base)
		if remaining < 0 {
			return issue("GENERATOR_LIMIT", fmt.Sprintf("%s/%d", path, i))
		}
	}
	return nil
}

// Keep manual stacking and unrelated entries (including imported connectors)
// in the same order. Offsets are measured against each member's old slot,
// independently from the order in the new data.
func rebuildMembers(sc O, old, next ruleState, review *[]string) ([]any, error) {
	entries := List(Obj(sc["base"])["elements"])
	prior, fresh := recordMap(old.base, "id"), recordMap(next.base, "id")
	used := map[string]bool{}
	actual := recordMap(entries, "id")
	for _, step := range List(sc["steps"]) {
		for _, v := range List(Obj(step)["ops"]) {
			if el := Obj(Obj(v)["element"]); el != nil {
				actual[Str(el["id"])] = el
			}
		}
	}
	beforeSteps, afterSteps := recordMap(old.steps, "id"), recordMap(next.steps, "id")
	beforeOps, liveOps, afterOps := map[string]O{}, map[string]O{}, map[string]O{}
	for sid, step := range beforeSteps {
		beforeOps = recordMap(List(step["ops"]), "targetId")
		liveOps = recordMap(List(Find(sc, "steps", sid)["ops"]), "targetId")
	}
	for _, step := range afterSteps {
		afterOps = recordMap(List(step["ops"]), "targetId")
	}
	dst := make([]any, 0, len(entries)+len(fresh))
	for _, v := range entries {
		live := Obj(v)
		id := Str(live["id"])
		base := prior[id]
		if base == nil {
			dst = append(dst, v)
			continue
		}
		target := fresh[id]
		if target == nil {
			if !equalJSON(base, live) {
				*review = append(*review, id)
			}
			continue
		}
		used[id] = true
		merged := inheritAlgorithmFields(base, live, target, review)
		// Carry a manual move along with its datum instead of pinning it to
		// the screen. A target edited in the previous step is also an override.
		if live["type"] == "shape" && target["type"] == "shape" {
			for _, k := range []string{"x", "y", "w", "h", "rotateZ"} {
				from := Num(base[k], 0)
				val := Num(live[k], from)
				was, now := Obj(beforeOps[id]["set"]), Obj(liveOps[id]["set"])
				if Has(was, k) && Has(now, k) && !equalJSON(was[k], now[k]) {
					from, val = Num(was[k], 0), Num(now[k], 0)
					// Consume the endpoint edit once, as a delta. This baseline
					// is ephemeral. The generic merge must not copy the absolute
					// position over the recomputed destination a second time.
					was[k] = now[k]
				}
				if val == from {
					continue
				}
				adjust := func(goal float64) float64 {
					if k == "w" || k == "h" {
						return val
					}
					return goal + (val - from)
				}
				merged[k] = adjust(Num(target[k], 0))
				if set := Obj(afterOps[id]["set"]); Has(set, k) {
					set[k] = adjust(Num(set[k], 0))
				}
			}
		}
		dst = append(dst, merged)
	}
	for _, v := range next.base {
		id := Str(Obj(v)["id"])
		if used[id] {
			continue
		}
		if actual[id] != nil {
			return nil, issue("DUPLICATE_ID", "/base/elements", id)
		}
		if prior[id] != nil {
			*review = append(*review, id)
		}
		dst = append(dst, v)
	}
	return dst, nil
}

// RebuildGenerator returns an isolated copy. A candidate with conflicts is
// only accepted from the manual command path and only for that exact source.
func RebuildGenerator(scene, cmd O) (*AlgorithmCandidate, O, error) {
	if scene == nil {
		return nil, nil, issue("NOT_FOUND", "/scene_id")
	}
	id := Str(cmd["generator_id"])
	if !generatorName.MatchString(id) {
		return nil, nil, issue("INVALID_ID", "/generator_id")
	}
	model := Find(scene, "generators", id)
	next := Copy(scene)
	review := []string{}
	deadline := generatorBudget()
	old, err := materialize(model, deadline)
	if err != nil {
		return nil, nil, err
	}
	var summary O
	for _, key := range []string{"animate", "freeze"} {
		if _, ok := cmd[key].(bool); Has(cmd, key) && !ok {
			return nil, nil, issue("INVALID_ARGUMENT", "/"+key)
		}
	}
	if cmd["freeze"] == true {
		if model == nil || Has(cmd, "rule") {
			return nil, nil, issue("INVALID_ARGUMENT", "/freeze")
		}
		if err := removeRecord(next, "generators", id); err != nil {
			return nil, nil, err
		}
		if len(List(next["generators"])) == 0 {
			delete(next, "generators")
		}
		summary = ruleSummary(scene, model, old)
		summary["releases"] = len(old.ports)
	} else {
		rule := Obj(cmd["rule"])
		entry := O{"id": id, "version": 1., "rule": Copy(rule)}
		if rule == nil {
			return nil, nil, issue("INVALID_ARGUMENT", "/rule")
		}
		if cmd["animate"] != false {
			entry["animate"] = true
			if model != nil {
				if equalJSON(rule, model["rule"]) && model["animate"] == true {
					entry = Copy(model)
				} else {
					entry["from"] = Copy(Obj(model["rule"]))
				}
			}
		}
		target, err := materialize(entry, deadline)
		if err != nil {
			return nil, nil, err
		}
		nodes, err := rebuildMembers(scene, old, target, &review)
		if err != nil {
			return nil, nil, err
		}
		Ensure(next, "base")["elements"] = nodes
		pruneGeneratedRefs(next, old.base, nodes, &review)
		if len(old.steps) == 0 && len(target.steps) > 0 && Find(scene, "steps", "rule_"+id) != nil {
			return nil, nil, issue("DUPLICATE_ID", "/steps", "rule_"+id)
		}
		if len(old.steps) > 0 || len(target.steps) > 0 {
			next["steps"] = mergeGenerated(old.steps, List(next["steps"]), target.steps, "id", &review, true)
		}
		if err := putRecord(next, "generators", entry); err != nil {
			return nil, nil, err
		}
		summary = ruleSummary(next, entry, target)
	}
	slices.Sort(review)
	review = slices.Compact(review)
	digest := Digest([]any{scene, next})
	summary["candidate_digest"], summary["review"], summary["requires_review"] = digest, review, len(review) > 0
	if err := checkRuleBudget(deadline); err != nil {
		return nil, nil, err
	}
	return &AlgorithmCandidate{Scene: next, Review: review, Digest: digest}, summary, nil
}

func applyGenerator(sc, cmd O) error {
	next, _, err := RebuildGenerator(sc, cmd)
	if err != nil {
		return err
	}
	if Has(cmd, "accept_candidate") && next.Digest != Str(cmd["accept_candidate"]) {
		return issue("CONFLICT", "/accept_candidate")
	}
	if len(next.Review) > 0 && next.Digest != Str(cmd["accept_candidate"]) {
		return issue("GENERATOR_REVIEW_REQUIRED", "/scene_id", next.Review...)
	}
	maps.Copy(sc, next.Scene)
	if !Has(next.Scene, "generators") {
		delete(sc, "generators")
	}
	return nil
}

func ruleSummary(scene, model O, s ruleState) O {
	live := recordMap(List(Obj(scene["base"])["elements"]), "id")
	expected := recordMap(s.base, "id")
	for _, v := range s.ports {
		port := Obj(v)
		id := Str(port["targetId"])
		if live[id] == nil {
			port["missing"] = true
			continue
		}
		fields := []string{}
		for k, f := range live[id] {
			if !equalJSON(f, expected[id][k]) {
				fields = append(fields, k)
			}
		}
		if len(fields) > 0 {
			slices.Sort(fields)
			port["overrides"] = fields
		}
	}
	return O{"scene_id": scene["id"], "generator_id": model["id"], "rule": model["rule"], "ports": s.ports, "events": s.events, "count": len(s.ports)}
}
func GeneratorSummaries(doc O) []any {
	out := []any{}
	for _, sc := range List(doc["scenes"]) {
		for _, v := range List(Obj(sc)["generators"]) {
			if state, err := materialize(Obj(v), time.Time{}); err == nil {
				out = append(out, ruleSummary(Obj(sc), Obj(v), state))
			}
		}
	}
	return out
}

func PreviewGenerator(plan *Plan, request O) (*Plan, O, error) {
	scene := Str(request["scene_id"])
	if scene == "" && len(List(plan.Doc["slides"])) == 1 {
		scene = Str(Obj(List(plan.Doc["slides"])[0])["sceneId"])
	}
	if scene == "" {
		return nil, nil, issue("AMBIGUOUS_TARGET", "/scene_id")
	}
	candidate, summary, err := RebuildGenerator(Find(plan.Doc, "scenes", scene), request)
	if err != nil {
		return nil, nil, err
	}
	cmd := With(request, O{"type": "rebuild_generator", "scene_id": scene, "accept_candidate": candidate.Digest})
	p, err := PreviewBook(plan, []any{cmd})
	if err == nil {
		err = ValidateReferences(p)
	}
	if err == nil {
		_, err = p.Playback(false)
	}
	return p, summary, err
}
