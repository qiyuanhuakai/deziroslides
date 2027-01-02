package compose

import (
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Owner resolves just the explicit member tag. Never infer ownership from
// labels, positions or an ID prefix (which survive detaching).
func Owner(obj O) string { return store.Str(obj[ownerKey]) }

// Detach removes the authoring link without replacing any playable object,
// controls or timelines. Work on a copy of each affected array so choosing
// Cancel, or a changed revision, leaves the original untouched.
func Detach(h store.Snapshot, scene, id, digest string) (*Candidate, error) {
	if digest == "" || id == "" || h.Plan == nil {
		return nil, contract.Error("source_required", id, "select an existing source")
	}
	prior, err := authorized(h, Request{Scene: scene, Binding: id, Digest: digest})
	if err != nil {
		return nil, err
	}
	sc := store.Find(h.Doc, "scenes", scene)
	links := slices.Clone(store.List(sc[Bindings]))
	links = slices.DeleteFunc(links, func(v any) bool { return store.Obj(v)["id"] == id })
	patch := O{Bindings: links}
	var untag func([]any, bool) ([]any, bool)
	untag = func(items []any, step bool) ([]any, bool) {
		var out []any
		for j, raw := range items {
			v := store.Obj(raw)
			var copy O
			if Owner(v) == id {
				copy = maps.Clone(v)
				delete(copy, ownerKey)
			}
			if step {
				for _, key := range []string{"ops", "motion"} {
					if seq, ok := untag(store.List(v[key]), false); ok {
						if copy == nil {
							copy = maps.Clone(v)
						}
						copy[key] = seq
					}
				}
			}
			if copy != nil {
				if out == nil {
					out = slices.Clone(items)
				}
				out[j] = copy
			}
		}
		return out, out != nil
	}
	for _, list := range collectionNames {
		src := sc
		if list == "elements" {
			src = store.Obj(sc["base"])
		}
		items, ok := untag(store.List(src[list]), list == "steps")
		if !ok {
			continue
		}
		if list == "elements" {
			patch["base"] = O{"elements": items}
		} else {
			patch[list] = items
		}
	}
	desc := prior.description(scene)
	desc.Status = "detached"
	return &Candidate{Head: h, Commands: []any{O{"type": "set_scene", "scene_id": scene, "patch": patch, "required": true}}, Reports: []Report{{Description: desc}}}, nil
}
