package store

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// AlgorithmCandidate is detached from the source. The digest ties an
// acceptance to both the exact input revision and the candidate that was
// previewed. An unattended rebuild never implies permission to lose edits.
type AlgorithmCandidate struct {
	Scene   O
	Related []O
	Review  []string
	Digest  string
}

func buildTrace(old, cmd O) (O, []string, error) {
	m := With(old, O{"version": 1.})
	if old == nil {
		m = O{"version": 1., "kind": "insertion", "route": "full", "language": "zh"}
	}
	for _, k := range []string{"kind", "route", "language", "stops"} {
		if Has(cmd, k) {
			m[k] = clone(cmd[k])
		}
	}
	if Has(cmd, "route") && !Has(cmd, "stops") {
		delete(m, "stops")
	}
	rows := List(old["input"])
	var conflicts []string
	if Has(cmd, "input") {
		var err error
		rows, conflicts, err = algorithmInput(List(cmd["input"]), rows)
		if err != nil {
			return nil, nil, err
		}
	}
	if len(rows) == 0 {
		return nil, nil, issue("INVALID_ARGUMENT", "/input")
	}
	m["input"] = rows
	switch m["kind"] {
	case "insertion", "bubble":
		if Has(cmd, "events") {
			return nil, nil, issue("INVALID_ARGUMENT", "/events")
		}
		if m["kind"] != old["kind"] || Digest(rows) != old["inputDigest"] {
			record := Obj(Obj(cmd["recorded"])[Str(m["kind"])])
			if record == nil || record["inputDigest"] != Digest(rows) {
				return nil, nil, issue("ALGORITHM_SOURCE_REQUIRED", "/input", "org.deziro.computer-science/trace")
			}
			m["events"] = clone(record["events"])
			m["x-source"] = clone(record["origin"])
		}
	case "trace":
		if Has(cmd, "events") {
			if old["kind"] == "trace" && Digest(rows) != old["inputDigest"] && Digest(cmd["events"]) == Digest(old["events"]) {
				return nil, nil, issue("ALGORITHM_STALE", "/events")
			}
			m["events"] = clone(cmd["events"])
		} else if old["kind"] != "trace" || Digest(rows) != old["inputDigest"] {
			return nil, nil, issue("ALGORITHM_STALE", "/events")
		}
	default:
		return nil, nil, issue("INVALID_ARGUMENT", "/kind")
	}
	if m["language"] != "en" && m["language"] != "zh" {
		return nil, nil, issue("INVALID_ARGUMENT", "/language")
	}
	m["inputDigest"] = Digest(rows)
	if err := checkTrace(m); err != nil {
		return nil, nil, err
	}
	return m, conflicts, nil
}

// Retain hand edits as a delta against the previous generator output. An
// unchanged field adopts the new value. Unknown fields (including notes,
// links and extensions) do not need to be enumerated here.
func inheritAlgorithmFields(base, live, next O, review *[]string) O {
	dst := Copy(next)
	for k, v := range base {
		a, ok := live[k]
		if !ok {
			delete(dst, k)
			continue
		}
		if equalJSON(v, a) {
			continue
		}
		if Obj(a) != nil && Obj(v) != nil && Obj(next[k]) != nil {
			dst[k] = inheritAlgorithmFields(Obj(v), Obj(a), Obj(next[k]), review)
		} else if (k == "ops" || k == "motion") && List(a) != nil && List(v) != nil {
			id := "id"
			if k == "ops" {
				id = "op_id"
			}
			dst[k] = mergeGenerated(List(v), List(a), List(next[k]), id, review, false)
		} else {
			if (k == "content" || k == "text") && !equalJSON(v, next[k]) {
				*review = append(*review, Str(live["id"])+"."+k)
			}
			dst[k] = clone(a)
		}
	}
	for k, v := range live {
		if !Has(base, k) {
			dst[k] = clone(v)
		}
	}
	return dst
}
func recordMap(list []any, key string) map[string]O {
	by := map[string]O{}
	for _, x := range list {
		r := Obj(x)
		by[Str(r[key])] = r
	}
	return by
}
func mergeGenerated(old, live, next []any, key string, review *[]string, steps bool) []any {
	source, actual, fresh := recordMap(old, key), recordMap(live, key), recordMap(next, key)
	before := map[string][]any{}
	var free []any
	for _, v := range live {
		row := Obj(v)
		id := Str(row[key])
		if source[id] != nil {
			if fresh[id] == nil {
				a, b := row, source[id]
				if steps && Has(a, "origins") {
					a = Copy(a)
					delete(a, "origins")
				}
				if !equalJSON(a, b) {
					*review = append(*review, id)
				}
			} else if len(free) > 0 {
				before[id] = append(free, before[id]...)
				free = nil
			}
			continue
		}
		if fresh[id] != nil {
			*review = append(*review, id)
			continue
		}
		if stop := Obj(row["stopBefore"]); steps && stop != nil {
			target := Str(stop["stepId"])
			if fresh[target] != nil {
				before[target] = append(before[target], row)
			} else if actual[target] != nil && source[target] == nil {
				free = append(free, row)
			} else {
				*review = append(*review, id)
			}
		} else {
			free = append(free, row)
		}
	}
	merged := make([]any, 0, len(next)+len(free))
	for _, v := range next {
		row := Obj(v)
		id := Str(row[key])
		merged = append(merged, before[id]...)
		if prior := source[id]; prior != nil {
			if actual[id] == nil {
				// Removing a generated fact is itself a manual edit. Ask once before
				// restoring it if the regenerated route requires it.
				*review = append(*review, id)
			} else {
				row = inheritAlgorithmFields(prior, actual[id], row, review)
			}
		}
		merged = append(merged, row)
	}
	return append(merged, free...)
}

// RebuildAlgorithm works on a scene explicitly selected by the caller.
// It is also used to preview a CLI or MCP request before committing it.
func RebuildAlgorithm(scene, cmd O) (*AlgorithmCandidate, error) {
	if scene == nil {
		return nil, issue("NOT_FOUND", "/scene_id")
	}
	prior := Obj(scene["algorithm"])
	model, ambiguous, err := buildTrace(prior, cmd)
	if err != nil {
		return nil, err
	}
	next := Copy(scene)
	next["algorithm"] = model
	oldElements, oldSteps := []any{}, []any{}
	if prior != nil {
		if err := checkTrace(prior); err != nil {
			return nil, err
		}
		oldElements, oldSteps = sortingBaseline(prior)
	}
	nodes, steps := sortingBaseline(model)
	review := []string{}
	if prior == nil && (len(List(Obj(scene["base"])["elements"])) != 0 || len(List(scene["steps"])) != 0) {
		return nil, issue("ALGORITHM_REQUIRES_EMPTY", "/scene_id", Str(scene["id"]))
	}
	base := Ensure(next, "base")
	base["elements"] = mergeGenerated(oldElements, List(base["elements"]), nodes, "id", &review, false)
	next["steps"] = mergeGenerated(oldSteps, List(next["steps"]), steps, "id", &review, true)
	pruneGeneratedRefs(next, oldElements, nodes, &review)
	if len(review) > 0 && len(ambiguous) > 0 {
		review = append(review, "? "+strings.Join(ambiguous, ", "))
	}
	slices.Sort(review)
	review = slices.Compact(review)
	return &AlgorithmCandidate{Scene: next, Review: review, Digest: Digest([]any{scene, next})}, nil
}
func applyAlgorithm(doc, sc, c O, affect func(string)) error {
	next, err := candidateFor(doc, sc, c)
	if err != nil {
		return err
	}
	if len(next.Review) > 0 && Str(c["accept_candidate"]) != next.Digest {
		return issue("ALGORITHM_REVIEW_REQUIRED", "/scene_id", append([]string{Str(sc["id"]), next.Digest}, next.Review...)...)
	}
	if Has(c, "accept_candidate") && Str(c["accept_candidate"]) != next.Digest {
		return issue("CONFLICT", "/accept_candidate")
	}
	maps.Copy(sc, next.Scene)
	for _, s := range next.Related {
		id := Str(s["id"])
		maps.Copy(Find(doc, "scenes", id), s)
		affect(id)
	}
	return nil
}

func AlgorithmSummary(scene O) O {
	m := Obj(scene["algorithm"])
	if cfg := Obj(scene["algorithmComparison"]); cfg != nil {
		return O{"scene_id": scene["id"], "alignment": cfg["alignment"], "views": scene["views"], "stops": scene["stages"]}
	}
	if m == nil {
		return nil
	}
	rows, _ := narrativeEvents(m)
	stops := []any{}
	for _, e := range rows {
		stops = append(stops, O{"step_id": sortStep(Str(e.fact["id"])), "event_id": e.fact["id"], "comparisons": e.comparisons})
	}
	return O{"scene_id": scene["id"], "model": m, "stops": stops, "stale": checkTrace(m) != nil}
}

func AlgorithmInputText(sc O) string {
	var entries []string
	for _, v := range List(Obj(sc["algorithm"])["input"]) {
		row := Obj(v)
		entries = append(entries, fmt.Sprintf("%s=%g", Str(row["id"]), Num(row["value"], 0)))
	}
	return strings.Join(entries, ", ")
}

func Algorithms(doc O) []any {
	out := []any{}
	for _, v := range List(doc["scenes"]) {
		if summary := AlgorithmSummary(Obj(v)); summary != nil {
			out = append(out, summary)
		}
	}
	return out
}

// PreviewAlgorithm validates the candidate against the entire deck. A broken
// question branch or a reference to a missing stop prevents acceptance.
func PreviewAlgorithm(plan *Plan, request O) (*Plan, O, error) {
	id := Str(request["scene_id"])
	if id == "" && len(List(plan.Doc["slides"])) == 1 {
		id = Str(Obj(List(plan.Doc["slides"])[0])["sceneId"])
	}
	if id == "" {
		return nil, nil, issue("AMBIGUOUS_TARGET", "/scene_id")
	}
	proposed, err := candidateFor(plan.Doc, Find(plan.Doc, "scenes", id), request)
	if err != nil {
		return nil, nil, err
	}
	cmd := With(request, O{"type": "rebuild_algorithm", "scene_id": id, "accept_candidate": proposed.Digest})
	candidate, err := PreviewBook(plan, []any{cmd})
	if err != nil {
		return nil, nil, err
	}
	if err = ValidateReferences(candidate); err != nil {
		return nil, nil, err
	}
	if _, err = candidate.Playback(false); err != nil {
		return nil, nil, err
	}
	summary := AlgorithmSummary(proposed.Scene)
	summary["review"] = proposed.Review
	summary["requires_review"] = len(proposed.Review) > 0
	summary["candidate_digest"] = proposed.Digest
	return candidate, summary, nil
}

func pruneGeneratedRefs(next O, oldElements, nodes []any, review *[]string) {
	// A removed item cannot silently redirect a label to a different copy
	// of the same number. Keep unrelated labels; disclose a lost link once.
	prev := recordMap(oldElements, "id")
	after := recordMap(nodes, "id")
	missing := func(v any) bool { id := Str(v); return prev[id] != nil && after[id] == nil }
	// Keep surviving targets. Never silently redirect a shutter driver,
	// remove a mask or change the simulation's physical body. Every lost
	// dependency is included in the review before the scene is committed.
	if Has(next, "simulations") {
		next["simulations"] = slices.DeleteFunc(List(next["simulations"]), func(v any) bool {
			m := Obj(v)
			for _, slot := range simulationSlots {
				if missing(m[slot]) {
					*review = append(*review, Str(m["id"]))
					if slot == "targetId" {
						return true
					}
					delete(m, slot)
				}
			}
			return false
		})
	}
	if Has(next, "composites") {
		next["composites"] = slices.DeleteFunc(List(next["composites"]), func(v any) bool {
			layer := Obj(v)
			for _, op := range List(layer["effects"]) {
				e := Obj(op)
				if missing(e["maskId"]) || missing(e["driverId"]) {
					*review = append(*review, Str(layer["id"]))
					return true
				}
			}
			targets := List(layer["targets"])
			remaining := slices.DeleteFunc(targets, missing)
			if len(remaining) != len(targets) {
				*review = append(*review, Str(layer["id"]))
				layer["targets"] = remaining
			}
			return len(remaining) == 0
		})
	}
	for _, key := range []string{"relations", "overrides", "occurrences"} {
		if !Has(next, key) {
			continue
		}
		next[key] = slices.DeleteFunc(List(next[key]), func(v any) bool {
			obj := Obj(v)
			if missing(obj["targetId"]) || missing(obj["elementId"]) || missing(obj["sourceId"]) || slices.ContainsFunc(List(obj["sourceIds"]), missing) {
				*review = append(*review, Str(obj["id"]))
				return true
			}
			return false
		})
	}
}
