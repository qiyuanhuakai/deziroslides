package store

import (
	"fmt"
	"slices"
	"strings"
)

// Cycle diagnostics include the complete offending path, not just one node.
func cycles(edges map[string][]string, roots []string, code, path string) error {
	done := map[string]bool{}
	var stack []string
	var visit func(string) error
	visit = func(id string) error {
		if done[id] {
			return nil
		}
		if j := slices.Index(stack, id); j >= 0 {
			return issue(code, path, append(slices.Clone(stack[j:]), id)...)
		}
		stack = append(stack, id)
		for _, dep := range edges[id] {
			if err := visit(dep); err != nil {
				return err
			}
		}
		stack = stack[:len(stack)-1]
		done[id] = true
		return nil
	}
	for _, id := range roots {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}
func (b *Book) validateInteractions(d O) error {
	for i, variable := range List(d["variables"]) {
		if err := checkVariable(Obj(variable), fmt.Sprintf("/variables/%d", i)); err != nil {
			return err
		}
	}
	var scenes []string
	graph := map[string][]string{}
	for idx, v := range List(d["scenes"]) {
		s := Obj(v)
		id := Str(s["id"])
		scenes = append(scenes, id)
		where := fmt.Sprintf("/scenes/%d", idx)
		local := b.Scenes[id]
		if err := validateSpace(s, local, where); err != nil {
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
		if len(List(s["views"])) > 4 {
			return issue("INVALID_COMPARISON", where+"/views", id)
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
		for i, item := range List(s["bindings"]) {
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
