package store

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Only references can be rebound in the local review sheet. No commands or
// field paths are accepted from that sheet. The edited group gets a fresh
// preflight and is still a proposal.
func reviewReferences(doc O, g ChangeGroup, mapping O) ([]O, error) {
	found := map[string]O{}
	var scan func(any, string, string) (any, error)
	scan = func(value any, sid, key string) (any, error) {
		switch v := value.(type) {
		case O:
			sid = cmp.Or(Str(v["scene_id"]), Str(v["sceneId"]), sid)
			for field, child := range v {
				next, e := scan(child, sid, field)
				if e != nil {
					return nil, e
				}
				if mapping != nil {
					v[field] = next
				}
			}
		case []any:
			for i, x := range v {
				next, e := scan(x, sid, key)
				if e != nil {
					return nil, e
				}
				if mapping != nil {
					v[i] = next
				}
			}
		case string:
			if v == "" || v == "camera" {
				return v, nil
			}
			kind := ""
			switch key {
			case "element_id", "elementId", "targetId", "sourceId", "sourceIds", "element_ids", "targets", "parentId", "from", "to", "followId":
				kind = "elements"
			case "step_id", "stepId", "fromStep", "toStep", "stepIds":
				kind = "steps"
			case "entityId", "entityIds":
				kind = "entities"
			case "datasetId":
				kind = "datasets"
			case "componentId", "component_id":
				kind = "components"
			case "instance_id", "instanceId":
				kind = "instances"
			case "viewIds", "viewId", "initialViewIds":
				kind = "views"
			default:
				return v, nil
			}
			sc := Find(doc, "scenes", sid)
			local := kind == "elements" || kind == "steps" || kind == "instances" || kind == "views"
			if local && sc == nil {
				return v, nil
			}
			if !local {
				sid = ""
			}
			ref := pointer(sid) + "/" + kind + "/@" + pointer(v)
			if found[ref] == nil {
				choices := []any{}
				exists := false
				add := func(o O) {
					id := Str(o["id"])
					if id == v {
						exists = true
						return
					}
					if id == "" {
						return
					}
					title := cmp.Or(Str(o["name"]), Str(o["title"]), Str(o["text"]), Str(o["content"]), Str(o["type"]), id)
					title = strings.Join(strings.Fields(title), " ")
					if text := []rune(title); len(text) > 60 {
						title = string(text[:60]) + "…"
					}
					choices = append(choices, O{"id": id, "name": title})
				}
				if kind == "elements" {
					for _, o := range Definitions(sc) {
						add(o)
					}
				} else {
					host := doc
					if local {
						host = sc
					}
					for _, raw := range List(host[kind]) {
						add(Obj(raw))
					}
				}
				found[ref] = O{"id": ref, "key": v, "kind": kind, "scene": sid, "missing": !exists, "choices": choices}
			}
			if newID := Str(mapping[ref]); newID != "" {
				choices := List(found[ref]["choices"])
				if indexOf(choices, "id", newID) < 0 {
					return nil, issue("NOT_FOUND", "/mapping", ref, newID)
				}
				return newID, nil
			}
		}
		return value, nil
	}
	if _, e := scan(g.Operations, "", ""); e != nil {
		return nil, e
	}
	items := []O{}
	for _, key := range slices.Sorted(maps.Keys(found)) {
		items = append(items, found[key])
	}
	for ref := range mapping {
		if found[ref] == nil {
			return nil, issue("NOT_FOUND", "/mapping", ref)
		}
	}
	return items, nil
}
func (p *Proposal) RepairTargets(s Snapshot, id string) ([]O, error) {
	for _, g := range p.Groups {
		if g.ID == id {
			return reviewReferences(s.Doc, g, nil)
		}
	}
	return nil, issue("INVALID_GROUP", "/groups", id)
}

func (p *Proposal) EditGroup(s Snapshot, id string, mapping O, split bool) (*Proposal, error) {
	if s.DocumentID() != p.DocumentID {
		return nil, issue("DOCUMENT_MISMATCH", "/document_id")
	}
	i := slices.IndexFunc(p.Groups, func(g ChangeGroup) bool { return g.ID == id })
	if i < 0 {
		return nil, issue("INVALID_GROUP", "/groups", id)
	}
	g := p.Groups[i]
	g.Operations = List(clone(g.Operations))
	if _, err := reviewReferences(s.Doc, g, mapping); err != nil {
		return nil, err
	}
	// The author explicitly requested revalidation after losing a prerequisite.
	g.Requires = slices.DeleteFunc(slices.Clone(g.Requires), func(k string) bool { return !slices.Contains(p.All(), k) })
	edits := []ChangeGroup{g}
	if split {
		if len(g.Operations) < 2 {
			return nil, issue("INVALID_GROUP", "/operations", g.ID)
		}
		edits = nil
		for j, op := range g.Operations {
			edits = append(edits, ChangeGroup{ID: Unique("part"), Title: fmt.Sprintf("%s · %d", cmp.Or(g.Title, g.ID), j+1), Requires: slices.Clone(g.Requires), Operations: []any{op}})
		}
	}
	groups := slices.Clone(p.Groups[:i])
	groups = append(groups, edits...)
	kept := map[string]ChangeGroup{}
	for _, row := range p.Groups[:i] {
		kept[row.ID] = row
	}
	for _, row := range p.Groups[i+1:] {
		if split && slices.Contains(row.Requires, id) {
			row.Requires = slices.DeleteFunc(slices.Clone(row.Requires), func(k string) bool { return k == id })
			for _, edit := range edits {
				row.Requires = append(row.Requires, edit.ID)
			}
		}
		groups = append(groups, row)
		kept[row.ID] = row
	}
	next, _, e := prepareProposal(s, p.Task, groups, kept)
	return next, e
}
