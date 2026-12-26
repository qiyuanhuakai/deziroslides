package store

import (
	"cmp"
	"slices"
	"strings"
)

// References can span independent records with no common path prefix. Track
// newly created definitions by scope. A scene-local ID is not a document ID.
type groupScope struct{ scene, kind, id string }
type proposalLinks struct {
	creators map[groupScope]string
	released map[groupScope][]string
	subpaths map[string][]string
}

func collectChanges(delta Difference, value any) (defs, refs map[groupScope]bool) {
	defs = map[groupScope]bool{}
	refs = map[groupScope]bool{}
	parts := delta.segments()
	var sid string
	if len(parts) > 1 && parts[0] == "scenes" {
		sid = stripAt(parts[1])
	}
	var walk func(string, string, any)
	walk = func(scene, k string, v any) {
		if rows := List(v); rows != nil {
			for _, row := range rows {
				walk(scene, k, row)
			}
			return
		}
		if obj := Obj(v); obj != nil {
			if id := recordID(obj); id != "" {
				switch k {
				case "element", "elements":
					defs[groupScope{scene, "elements", id}] = true
				case "views", "steps", "motion", "planes", "controls", "instances", "occurrences", "layers", "stages", "beats", "relations":
					defs[groupScope{scene, k, id}] = true
				case "scenes", "slides", "themes", "layouts", "masters", "entities", "components", "datasets", "assets", "references", "sections", "routes":
					defs[groupScope{"", k, id}] = true
					if k == "scenes" {
						scene = id
					}
				}
			}
			scene = cmp.Or(Str(obj["sceneId"]), scene)
			for field, x := range obj {
				if field == "slots" && Obj(x) != nil {
					for _, id := range Obj(x) {
						walk(scene, "elementId", id)
					}
				} else if field != "origins" {
					walk(scene, field, x)
				}
			}
			return
		}
		id := Str(v)
		if id == "" {
			return
		}
		ref := func(scene, kind string) { refs[groupScope{scene, kind, id}] = true }
		if kind := dependencyFields[strings.TrimPrefix(k, "x-")]; kind != "" {
			ref("", kind)
			return
		}
		switch k {
		case "elementId", "targetId", "sourceId", "sourceIds", "targets", "parentId", "from", "to", "followId", "targetIds", "elementIds":
			ref(scene, "elements")
		case "stepId", "stepIds", "fromStep", "toStep":
			ref(scene, "steps")
		case "viewId", "viewIds", "fromViewIds", "initialViewIds":
			ref(scene, "views")
		case "slideId", "slideIds":
			ref("", "slides")
		case "sceneId":
			ref("", "scenes")
		case "routeId":
			ref("", "routes")
		case "stageId":
			ref(scene, "stages")
		case "layerId":
			ref(scene, "layers")
		case "planeId":
			ref(scene, "planes")
		case "occurrenceId":
			ref(scene, "occurrences")
		case "instanceId":
			ref(scene, "instances")
		}
	}
	i := len(parts) - 1
	if i > 0 && strings.HasPrefix(parts[i], "@") {
		i--
	}
	walk(sid, parts[i], value)
	return
}

func (idx *proposalLinks) infer(g *ChangeGroup, earlier []ChangeGroup) {
	if idx.creators == nil {
		idx.creators = map[groupScope]string{}
		idx.released = map[groupScope][]string{}
		idx.subpaths = map[string][]string{}
	}
	need := map[string]bool{}
	for _, d := range g.Changes {
		if d.Removed || d.Added || Obj(d.After) != nil || List(d.After) != nil {
			for _, id := range idx.subpaths[d.Path] {
				need[id] = true
			}
		}
		if strings.HasSuffix(d.Path, "/#order") {
			for _, id := range idx.subpaths[strings.TrimSuffix(d.Path, "/#order")] {
				need[id] = true
			}
		}
		defs, refs := collectChanges(d, d.After)
		gone, dropped := collectChanges(d, d.Before)
		for ref := range refs {
			need[idx.creators[ref]] = true
		}
		for def := range gone {
			if defs[def] {
				continue
			}
			for _, id := range idx.released[def] {
				need[id] = true
			}
			delete(idx.creators, def)
		}
		for ref := range dropped {
			if !refs[ref] {
				idx.released[ref] = append(idx.released[ref], g.ID)
			}
		}
		for def := range defs {
			if !gone[def] {
				idx.creators[def] = g.ID
			}
		}
		for path := d.Path; path != ""; path = path[:strings.LastIndexByte(path, '/')] {
			a := idx.subpaths[path]
			if len(a) == 0 || a[len(a)-1] != g.ID {
				idx.subpaths[path] = append(a, g.ID)
			}
		}
	}
	for _, prev := range earlier {
		if need[prev.ID] && !slices.Contains(g.Requires, prev.ID) {
			g.Requires = append(g.Requires, prev.ID)
		}
	}
}

// Reviewable excludes groups that lost an upstream group to rejection, and
// their transitive dependents. They remain in the cache until explicitly
// rebound or rejected. This list is not an automatic acceptance selection.
func (p *Proposal) Reviewable() []string {
	var ids []string
	ready := map[string]bool{}
	for _, g := range p.Groups {
		if !slices.ContainsFunc(g.Requires, func(id string) bool { return !ready[id] }) {
			ready[g.ID] = true
			ids = append(ids, g.ID)
		}
	}
	return ids
}
