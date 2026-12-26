package store

import (
	"maps"
	"slices"
	"strings"
)

// Individual fields may be skipped only inside ordinary patch operations.
// Structural commands, shared changes and dependent batches are atomic.
func limitPatch(p *Plan, c O, index int, task Task, r *Result) (bool, error) {
	if p.Book == nil {
		return false, nil
	}
	if len(List(p.Doc["protections"])) == 0 && len(task.Scope) == 0 && len(task.Constraints) == 0 {
		return false, nil
	}
	sid, slide, id := Str(c["scene_id"]), Str(c["slide_id"]), Str(c["element_id"])
	if sid == "" {
		sid = SlideScene(p.Doc, slide)
	}
	if sid == "" && len(p.Book.Pages) == 1 {
		sid = p.Book.Pages[0].SceneID()
	}
	var path string
	switch c["type"] {
	case "update_content", "update_base_element":
		if Definition(p.Book.Get("scenes", sid), id) == nil {
			return false, nil
		}
		path = recordKey("scenes", sid) + "/base/elements/@" + pointer(id)
	case "update_slide":
		path = recordKey("slides", slide)
	default:
		return false, nil
	}
	patch := Obj(c["patch"])
	if len(patch) == 0 {
		return false, nil
	}
	var skipped []string
	reject := func(key string) bool {
		delta := Difference{Path: path + "/" + strings.ReplaceAll(pointer(key), ".", "/")}
		t := targetOf(p, delta)
		if level, rid := ruleLevel(p, t); level == "locked" {
			skipped = append(skipped, key)
			r.Skipped = append(r.Skipped, Skip{Command: index, ID: id, Fields: []string{key}, Reason: "PROTECTED_FIELD", Path: delta.Path, Rule: rid, Affected: []string{recordKey("protections", rid), delta.Path}})
			return true
		}
		if err := checkTask(task, t, delta); err != nil {
			skipped = append(skipped, key)
			r.Skipped = append(r.Skipped, Skip{Command: index, ID: id, Fields: []string{key}, Reason: "OUT_OF_SCOPE", Path: delta.Path, Affected: append(slices.Clone(err.(*Problem).IDs), delta.Path)})
			return true
		}
		return false
	}
	for _, key := range slices.Sorted(maps.Keys(patch)) {
		if key == "style" && len(Obj(patch[key])) > 0 {
			nested := Obj(patch[key])
			for _, k := range slices.Sorted(maps.Keys(nested)) {
				if reject(key + "." + k) {
					delete(nested, k)
				}
			}
			if len(nested) == 0 {
				delete(patch, key)
			}
		} else if reject(key) {
			delete(patch, key)
		}
	}
	if len(skipped) > 0 && c["required"] == true {
		return false, issue("DEPENDENCY_SKIPPED", path, skipped...)
	}
	return len(patch) == 0 && len(List(c["unset"])) == 0, nil
}

// An explicit layout lock inherited from old documents is still meaningful.
// It can only be removed by a local editor command.
func unchangedLocks(p, next *Plan) error {
	if !equalJSON(p.Doc["protections"], next.Doc["protections"]) {
		return issue("AUTHOR_ONLY", "/protections")
	}
	if !equalJSON(p.Doc["x-visualIntent"], next.Doc["x-visualIntent"]) {
		return issue("AUTHOR_ONLY", "/x-visualIntent")
	}
	if !equalJSON(p.Doc["recordings"], next.Doc["recordings"]) {
		return issue("AUTHOR_ONLY", "/recordings")
	}
	if p.Book == nil {
		for id := range locked(p) {
			if !equalJSON(Obj(Definition(p.Doc, id)["meta"])["lockedLayout"], Obj(Definition(next.Doc, id)["meta"])["lockedLayout"]) {
				return issue("USER_LAYOUT_LOCKED", "/elements", id)
			}
		}
		return nil
	}
	for sid, plan := range p.Book.Scenes {
		updated := next.Book.Scenes[sid]
		if updated == plan {
			continue
		}
		if updated == nil && len(locked(plan)) > 0 {
			return issue("USER_LAYOUT_LOCKED", "/scenes", sid)
		}
	}
	return nil
}
func equalJSON(a, b any) bool { return valueEqual(a, b) || Digest(a) == Digest(b) }
