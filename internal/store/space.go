package store

import "fmt"

// Spatial chapter ancestry is independent of linear membership and routes.
// A chapter can be folded without making any of its slides unreachable.
func (b *Book) checkSpace(doc O) error {
	parents := map[string][]string{}
	for i, item := range List(doc["sections"]) {
		s := Obj(item)
		id, parent := Str(s["id"]), Str(s["spaceParentId"])
		if parent != "" {
			if b.Get("sections", parent) == nil {
				return issue("DANGLING_SECTION", fmt.Sprintf("/sections/%d/spaceParentId", i), id, parent)
			}
			parents[id] = []string{parent}
		}
		if key := Str(s["spaceOverviewId"]); key != "" && b.Get("slides", key) == nil {
			return issue("DANGLING_SLIDE", fmt.Sprintf("/sections/%d/spaceOverviewId", i), id, key)
		}
	}
	if loop := motionCycle(parents); loop != nil {
		return issue("SPACE_CYCLE", "/sections", loop...)
	}
	return nil
}

// Only geometry needed for navigation is public. Never copy arbitrary maps,
// notes, file paths, hidden slides or the names of excluded routes.
func (b *Book) playbackMap(allowed map[string]bool) O {
	result, sections := O{}, map[string]bool{}
	for _, p := range b.Pages {
		if allowed[p.ID()] {
			sections[Str(p.Section["id"])] = true
		}
	}
	for _, p := range b.Pages {
		if !allowed[p.ID()] {
			continue
		}
		s := p.Section
		o := O{"sectionId": s["id"]}
		if key := Str(s["spaceOverviewId"]); allowed[key] {
			o["overview"] = key
		}
		if key := Str(s["spaceParentId"]); sections[key] {
			o["parent"] = key
		}
		if a := Obj(p.Slide["frame"]); a != nil && !IsPrivate(a) {
			for _, k := range []string{"x", "y", "w", "h"} {
				if Has(a, k) {
					o[k] = a[k]
				}
			}
		}
		result[p.ID()] = o
	}
	return result
}
