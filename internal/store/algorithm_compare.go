package store

import (
	"fmt"
	"slices"
)

// Every range names actual event identities in the respective trace. In
// particular, advancing a milestone never means jumping to equal step numbers.
func comparisonTimeline(a, b O, mode string, tx func(string, string) string) (steps, stages []any, ranges [2]O) {
	var at [2][]int
	var traces [2][]narrativeEvent
	for i, sc := range []O{a, b} {
		traces[i], _ = narrativeEvents(Obj(sc["algorithm"]))
		ranges[i] = O{"input": 0.}
		for j, ev := range traces[i] {
			if ev.fact["kind"] == mode {
				at[i] = append(at[i], j)
			}
		}
	}
	stages = []any{O{"id": "input", "stepId": "", "title": tx("输入", "Input")}}
	last := [2]int{-1, -1}
	limit := min(len(at[0]), len(at[1]))
	for n := 0; n <= limit; n++ {
		id := fmt.Sprintf("%s_%d", mode, n+1)
		if n == limit {
			id = "sorted"
		}
		var counts [2]int
		ms := 0.
		for col, facts := range traces {
			end := len(facts) - 1
			if n < limit {
				end = at[col][n]
			}
			counts[col] = facts[end].comparisons
			span := []any{sortStep(Str(facts[last[col]+1].fact["id"])), sortStep(Str(facts[end].fact["id"]))}
			ranges[col][id] = span
			ms = max(ms, 480.*float64(end-last[col]))
			last[col] = end
		}
		title := fmt.Sprintf(tx("已消去 %d 个逆序对", "Inversions removed  ·  %d"), n+1)
		if mode == "compare" {
			title = fmt.Sprintf(tx("各比较了 %d 次", "Comparisons per method  ·  %d"), n+1)
		}
		if n == limit {
			title = tx("排序完成", "Sorted")
		}
		line := fmt.Sprintf(tx("%s      插入排序比较 %d 次，冒泡排序比较 %d 次。", "%s      Comparisons    Insertion %d    /    Bubble %d"), title, counts[0], counts[1])
		sid := "milestone_" + id
		stages = append(stages, O{"id": id, "stepId": sid, "title": title, "durationMs": ms})
		// Only report the counts after both algorithms reach the milestone.
		op := O{"op_id": sid + "_text", "action": "update", "targetId": "progress", "set": O{"content": line}, "at": ms, "anim": O{"type": "morph", "duration": 0.}}
		steps = append(steps, O{"id": sid, "title": title, "minDurationMs": ms, "ops": []any{op}})
	}
	return
}

func (l *lesson) sortingPair() {
	t := l.tx
	l.head(t("算法    /    同一组数据", "ALGORITHMS    /    THE SAME INPUT"), t("稳定排序可以有不同的比较顺序", "Stable sorts can compare different pairs"))
	l.member(l.text("progress", t("两边使用相同的输入。字母标记原始位置。", "Same input. Letters mark the original positions."), 64, 527, 1165, 47, 27, "#F3F7FF", 630))
	l.member(l.text("principle", t("每次交换相邻的逆序元素，逆序对总数减一。相等元素不交换。", "Each adjacent swap removes one inversion. Equal values never swap."), 66, 574, 1145, 36, 22, "#A4BEDB", 490))
	l.params = append(l.params, O{"id": "focusInk", "type": "color", "label": t("结论颜色", "Summary color"), "default": "#F3F7FF", "bindings": []any{O{"slot": "progress", "property": "style.color"}}})
	l.finish(t("对照讲解", "Comparison"))
	sc := l.scene
	sc["mode"] = "pair"
	sc["arrangement"] = "row"
	sc["linked"] = true
	sc["viewLayout"] = O{"region": O{"x": 48., "y": 196., "w": 1184., "h": 323.}, "gap": 18., "head": 46.}
	sc["algorithmComparison"] = O{"version": 1., "alignment": "move"}
	var views []any
	var scenes [2]O
	for i, kind := range []string{"insertion", "bubble"} {
		id := l.prefix + kind
		// Keep both sets of cards live and editable. Only their timelines
		// are linked, so a hand edit to one card stays local to that view.
		model, _, _ := buildTrace(nil, O{"kind": kind, "language": t("zh", "en"), "input": []any{3., 1., 3., 2.}})
		elements, steps := sortingBaseline(model)
		title := []string{t("插入排序", "Insertion sort"), t("冒泡排序", "Bubble sort")}[i]
		scenes[i] = O{"id": id, "title": title, "background": "#132841", "base": O{"elements": elements}, "steps": steps, "algorithm": model}
		l.doc["scenes"] = append(List(l.doc["scenes"]), scenes[i])
		views = append(views, O{"id": kind, "sceneId": id, "title": title, "region": O{"x": 32., "y": 179., "w": 1216., "h": 440.}, "accent": []string{"#70DDCB", "#FFCB79"}[i]})
	}
	steps, stages, ranges := comparisonTimeline(scenes[0], scenes[1], "move", t)
	for i, r := range ranges {
		Obj(views[i])["stages"] = r
	}
	sc["steps"], sc["stages"], sc["views"] = steps, stages, views
}

func pairedSources(doc, sc O) ([]O, error) {
	cfg := Obj(sc["algorithmComparison"])
	views := List(sc["views"])
	if Num(cfg["version"], 0) != 1 || len(views) != 2 || cfg["alignment"] != "move" && cfg["alignment"] != "compare" {
		return nil, issue("INVALID_ARGUMENT", "/algorithmComparison")
	}
	pair := make([]O, 2)
	for i, k := range []string{"insertion", "bubble"} {
		pair[i] = Find(doc, "scenes", Str(Obj(views[i])["sceneId"]))
		model := Obj(pair[i]["algorithm"])
		if model["kind"] != k || model["route"] != "full" || len(List(model["stops"])) > 0 {
			return nil, issue("STAGE_CONFLICT", "/algorithmComparison/views", k)
		}
		if err := checkTrace(model); err != nil {
			return nil, err
		}
	}
	if Obj(pair[0]["algorithm"])["inputDigest"] != Obj(pair[1]["algorithm"])["inputDigest"] {
		return nil, issue("ALGORITHM_STALE", "/algorithmComparison/input")
	}
	return pair, nil
}

func comparisonCandidate(doc, sc, cmd O) (*AlgorithmCandidate, error) {
	pair, err := pairedSources(doc, sc)
	if err != nil {
		return nil, err
	}
	prev := Str(Obj(sc["algorithmComparison"])["alignment"])
	mode := prev
	if Has(cmd, "alignment") {
		mode = Str(cmd["alignment"])
	}
	if mode != "move" && mode != "compare" || Has(cmd, "events") || Has(cmd, "kind") || Has(cmd, "stops") || Has(cmd, "route") || Has(cmd, "language") {
		return nil, issue("INVALID_ARGUMENT", "/algorithmComparison")
	}
	next := Copy(sc)
	changed := &AlgorithmCandidate{Scene: next}
	for _, source := range pair {
		draft, err := RebuildAlgorithm(source, cmd)
		if err != nil {
			return nil, err
		}
		changed.Related = append(changed.Related, draft.Scene)
		for _, id := range draft.Review {
			changed.Review = append(changed.Review, Str(source["id"])+"/"+id)
		}
	}
	tx := func(zh, en string) string {
		if Obj(pair[0]["algorithm"])["language"] == "en" {
			return en
		}
		return zh
	}
	before, stages, oldRanges := comparisonTimeline(pair[0], pair[1], prev, tx)
	after, newStages, newRanges := comparisonTimeline(changed.Related[0], changed.Related[1], mode, tx)
	next["steps"] = mergeGenerated(before, List(sc["steps"]), after, "id", &changed.Review, true)
	next["stages"] = mergeGenerated(stages, List(sc["stages"]), newStages, "id", &changed.Review, false)
	for i, v := range List(next["views"]) {
		view := Obj(v)
		mapping := Ensure(view, "stages")
		for k, old := range oldRanges[i] {
			if !equalJSON(mapping[k], old) {
				changed.Review = append(changed.Review, Str(view["id"])+"/"+k)
			}
			delete(mapping, k)
		}
		for k, val := range newRanges[i] {
			mapping[k] = val
		}
	}
	Obj(next["algorithmComparison"])["alignment"] = mode
	slices.Sort(changed.Review)
	changed.Review = slices.Compact(changed.Review)
	changed.Digest = Digest([]any{sc, pair, next, changed.Related})
	return changed, nil
}

func candidateFor(doc, scene, cmd O) (*AlgorithmCandidate, error) {
	if Has(scene, "algorithmComparison") {
		return comparisonCandidate(doc, scene, cmd)
	}
	if Has(cmd, "alignment") {
		return nil, issue("INVALID_ARGUMENT", "/alignment")
	}
	return RebuildAlgorithm(scene, cmd)
}
