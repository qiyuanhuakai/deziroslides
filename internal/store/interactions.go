package store

import (
	"fmt"
	"maps"
	"strings"
)

func (b *Book) validateInteractions(d O, prior *Book) error {
	for i, variable := range List(d["variables"]) {
		if err := checkVariable(Obj(variable), fmt.Sprintf("/variables/%d", i)); err != nil {
			return err
		}
	}
	// Expressions can read global variables and dataset fields. Identity
	// comparisons are valid only for immutable records in a prior book.
	// Even a new row with the same ID can invalidate a column reference.
	sameInputs := prior != nil &&
		maps.EqualFunc(b.Collections["variables"], prior.Collections["variables"], sameMap) &&
		maps.EqualFunc(b.Collections["datasets"], prior.Collections["datasets"], sameMap)
	var scenes []string
	graph := map[string][]string{}
	for idx, v := range List(d["scenes"]) {
		s := Obj(v)
		id := Str(s["id"])
		scenes = append(scenes, id)
		where := fmt.Sprintf("/scenes/%d", idx)
		local := b.Scenes[id]
		if Has(s, "composites") && (prior == nil || !sameMap(prior.Get("scenes", id), s)) {
			if err := checkComposites(s, where+"/composites"); err != nil {
				return err
			}
		}
		if Has(s, "generators") && (prior == nil || !sameMap(prior.Get("scenes", id), s)) {
			if err := checkGenerators(s, where+"/generators"); err != nil {
				return err
			}
		}
		if Has(s, "algorithmComparison") {
			if _, err := pairedSources(d, s); err != nil {
				return err
			}
		}
		if Has(s, "algorithm") {
			if Obj(s["algorithm"]) == nil {
				return issue("INVALID_ARGUMENT", where+"/algorithm")
			}
			if e := checkTrace(Obj(s["algorithm"])); e != nil {
				return e
			}
		}
		bindings := List(s["bindings"])
		// Anchor and semantic zoom checks depend on just this immutable
		// raw scene and its projection. Always revalidate references to
		// other scenes, global variables and slides, even on a cache hit.
		if prior != nil && prior.Scenes[id] == local && sameMap(prior.Get("scenes", id), s) {
			if sameInputs {
				// Both the binding targets and the expression dependencies
				// are unchanged. Keep rechecking actions and view targets.
				bindings = nil
			}
			if len(List(s["events"])) == 0 && len(List(s["views"])) == 0 &&
				len(List(s["variables"])) == 0 && len(List(s["diagrams"])) == 0 && len(List(s["simulations"])) == 0 && len(bindings) == 0 {
				continue
			}
		} else if err := validateSpace(s, local, where); err != nil {
			return err
		}
		for _, field := range []string{"events", "views", "stages", "variables"} {
			if _, err := indexCollection(List(s[field]), where+"/"+field); err != nil {
				return err
			}
		}
		rules, e := b.rules(s, where)
		if e != nil {
			return e
		}
		if err := rules.checkDynamics(where + "/simulations"); err != nil {
			return err
		}
		if err := rules.checkDiagrams(where + "/diagrams"); err != nil {
			return err
		}
		if len(List(s["views"])) > 12 {
			return issue("INVALID_COMPARISON", where+"/views", id)
		}
		for _, key := range List(s["initialViewIds"]) {
			if Find(s, "views", Str(key)) == nil {
				return issue("DANGLING_VIEW", where+"/initialViewIds", Str(key))
			}
		}
		ordered := map[string]bool{}
		for i, raw := range List(s["stages"]) {
			stage := Obj(raw)
			if !Has(stage, "stepId") {
				continue
			}
			step := Str(stage["stepId"])
			if ordered[step] || local.Index(step) < 0 {
				return issue("STAGE_CONFLICT", fmt.Sprintf("%s/stages/%d/stepId", where, i), step)
			}
			ordered[step] = true
		}
		for i, item := range List(s["events"]) {
			event := Obj(item)
			path := fmt.Sprintf("%s/events/%d", where, i)
			if Has(event, "when") {
				if e := rules.expr(event["when"], path+"/when", 0); e != nil {
					return e
				}
			}
			if step := Str(Obj(event["on"])["stepId"]); step != "" && local.Index(step) < 0 {
				return issue("DANGLING_STEP", path+"/on/stepId", step)
			}
			source := Str(Obj(event["on"])["elementId"])
			if source != "" && Definition(local.Doc, source) == nil {
				return issue("DANGLING_EVENT", path+"/on/elementId", id, source)
			}
			navigation := 0
			for j, x := range List(event["actions"]) {
				a := Obj(x)
				target := Str(a["sceneId"])
				ap := fmt.Sprintf("%s/actions/%d", path, j)
				if e := rules.action(a, ap); e != nil {
					return e
				}
				switch a["type"] {
				case "openScene":
					navigation++
					if b.Scenes[target] == nil {
						return issue("DANGLING_SCENE", ap, target)
					}
					graph[id] = append(graph[id], target)
				case "jump":
					navigation++
					slide := b.Get("slides", Str(a["slideId"]))
					if slide == nil {
						return issue("DANGLING_SLIDE", ap, Str(a["slideId"]))
					}
					if step := Str(a["stepId"]); b.Scenes[Str(slide["sceneId"])].Index(step) < 0 {
						return issue("DANGLING_STEP", ap+"/stepId", Str(a["slideId"]), step)
					}
				case "return", "home":
					navigation++
				case "setVariable", "toggleLayer", "highlight", "space", "track", "compare", "reset", "select", "setStage":
				default:
					return issue("INVALID_ACTION", ap+"/type", Str(a["type"]))
				}
				if navigation > 1 {
					return issue("MULTIPLE_NAVIGATION", ap, Str(event["id"]))
				}
			}
		}
		deps := map[string][]string{}
		var nodes []string
		for i, item := range bindings {
			binding := Obj(item)
			target := Str(binding["targetId"])
			key := bindingKey(binding)
			if e := rules.binding(binding, fmt.Sprintf("%s/bindings/%d", where, i)); e != nil {
				return e
			}
			if Definition(local.Doc, target) == nil && target != "camera" {
				return issue("DANGLING_BINDING", fmt.Sprintf("%s/bindings/%d", where, i), id, key)
			}
			if _, ok := deps[key]; ok {
				return issue("BINDING_CONFLICT", where+"/bindings", key)
			}
			nodes = append(nodes, key)
			deps[key] = nil
			var walk func(any)
			walk = func(x any) {
				switch t := x.(type) {
				case O:
					if t["read"] == "final" && Has(t, "field") {
						source := Str(t["targetId"]) + "." + Str(t["field"])
						if rules.keys[source] {
							deps[key] = append(deps[key], source)
						}
					}
					if ref := Str(t["ref"]); ref != "" {
						deps[key] = append(deps[key], ref)
					}
					for _, v := range t {
						walk(v)
					}
				case []any:
					for _, v := range t {
						walk(v)
					}
				}
			}
			walk(binding["expr"])
		}
		if err := cycles(deps, nodes, "BINDING_CYCLE", where+"/bindings"); err != nil {
			return err
		}
		for i, step := range List(s["steps"]) {
			for j, item := range List(Obj(step)["motion"]) {
				a := Obj(item)
				if a["kind"] != "layout" {
					continue
				}
				path := fmt.Sprintf("%s/steps/%d/motion/%d", where, i, j)
				if len(List(s["views"])) == 0 {
					return issue("DANGLING_VIEW", path)
				}
				for _, k := range []string{"fromViewIds", "viewIds"} {
					for _, key := range List(a[k]) {
						if Find(s, "views", Str(key)) == nil {
							return issue("DANGLING_VIEW", path+"/"+k, Str(key))
						}
					}
				}
			}
		}
		for j, item := range List(s["views"]) {
			view := Obj(item)
			target := Str(view["sceneId"])
			path := fmt.Sprintf("%s/views/%d", where, j)
			q := b.Scenes[target]
			if q == nil {
				return issue("DANGLING_VIEW", path, target)
			}
			if id != target {
				graph[id] = append(graph[id], target)
			}
			for key, x := range Obj(view["stages"]) {
				if Find(s, "stages", key) == nil {
					return issue("STAGE_CONFLICT", path, key)
				}
				if x == nil {
					continue
				}
				bounds := List(x)
				if bounds == nil {
					bounds = []any{x}
				}
				if len(bounds) < 1 || len(bounds) > 2 {
					return issue("STAGE_CONFLICT", path, key)
				}
				last := -1
				for _, point := range bounds {
					n := int(Num(point, -1))
					if name, ok := point.(string); ok {
						n = q.Index(name)
					}
					if n < 0 || n > len(q.Steps) || n < last || Num(point, float64(n)) != float64(n) {
						return issue("STAGE_CONFLICT", path, key)
					}
					last = n
				}
			}
		}
	}
	for i, item := range List(d["links"]) {
		for _, side := range strings.Fields("from to members") {
			points := List(Obj(item)[side])
			if point := Obj(Obj(item)[side]); point != nil {
				points = []any{point}
			}
			for _, x := range points {
				o := Obj(x)
				scene, target := Str(o["sceneId"]), Str(o["elementId"])
				if b.Scenes[scene] == nil || Definition(b.Scenes[scene].Doc, target) == nil {
					return issue("DANGLING_LINK", fmt.Sprintf("/links/%d/%s", i, side), scene, target)
				}
			}
		}
	}
	return cycles(graph, scenes, "SCENE_CYCLE", "/scenes")
}
