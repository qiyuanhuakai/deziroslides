package store

import "maps"

// OrdinarySlide reports whether the local timeline only schedules effects
// on persistent objects. Explicit steps and multi-view demonstrations retain
// their own step-by-step authoring states.
func (p *Plan) OrdinarySlide() bool {
	if p == nil || len(p.Stops) != 0 {
		return false
	}
	steps := List(p.Doc["steps"])
	if len(steps) != len(p.Steps) {
		return false
	}
	for _, raw := range steps {
		step := Obj(raw)
		if step["x-autoMotion"] != true || len(List(step["ops"])) != 0 {
			return false
		}
	}
	return true
}

// InspectScene is the editor's private preview. Unlike public delivery it is
// permitted to inspect hidden pages, incomplete layouts and missing media.
func (p *Plan) InspectScene(id string) (*Plan, error) {
	local, err := p.Local("", id)
	if err != nil || p.Book == nil {
		return local, err
	}
	b := p.Book
	out := *local
	out.Doc = maps.Clone(local.Doc)
	meta := maps.Clone(Obj(local.Doc["meta"]))
	out.Doc["meta"] = meta
	meta["x-sceneId"] = id
	scenes, aux, tables, assets, targets := O{}, O{}, O{}, O{}, O{}
	var add func(string)
	add = func(sid string) {
		if scenes[sid] != nil {
			return
		}
		sc := b.Get("scenes", sid)
		info := O{"id": sid}
		scenes[sid] = info
		for _, k := range runtimeFields {
			if Has(sc, k) {
				info[k] = sc[k]
			}
		}
		b.parameterControls(sc, info, false)
		runtimeLayout(sc, info)
		if root := b.Roots[sid]; root != nil && Str(info["title"]) == "" {
			info["title"] = root["title"]
		}
		for _, k := range []string{"events", "bindings", "diagrams"} {
			_ = b.fieldAccess(info[k], sc, tables, true)
		}
		maps.Copy(assets, Obj(Obj(b.Scenes[sid].Doc["meta"])["x-assets"]))
		if sid != id {
			aux[sid] = b.Scenes[sid]
		}
		for _, key := range []string{"events", "views"} {
			for _, v := range List(sc[key]) {
				if key == "views" {
					add(Str(Obj(v)["sceneId"]))
				} else {
					for _, a := range List(Obj(v)["actions"]) {
						switch Obj(a)["type"] {
						case "openScene":
							add(Str(Obj(a)["sceneId"]))
						case "jump":
							slide := Str(Obj(a)["slideId"])
							target := Str(b.Get("slides", slide)["sceneId"])
							targets[slide] = target
							add(target)
						}
					}
				}
			}
		}
	}
	add(id)
	meta["x-scenes"] = scenes
	// Only the declared destinations are compiled for an isolated preview.
	// Published routes have their own ordered stops and exclusion checks.
	if len(targets) > 0 {
		meta["x-previewTargets"] = targets
	}
	if len(tables) > 0 {
		meta["x-tables"] = tables
	}
	if len(assets) > 0 {
		meta["x-assets"] = assets
	}
	meta["x-subplans"] = aux
	meta["x-variables"] = p.Doc["variables"]
	meta["x-links"] = p.Doc["links"]
	return &out, nil
}

// NeedsRuntime covers both explicit live bindings and controls derived from
// a component. Thumbnail, authoring and playback must use the same projection.
func (b *Book) NeedsRuntime(sc O) bool {
	for _, field := range []string{"views", "bindings", "events", "controls", "diagrams", "simulations", "composites"} {
		if len(List(sc[field])) != 0 {
			return true
		}
	}
	for _, raw := range List(sc["instances"]) {
		def := b.Get("components", Str(Obj(raw)["componentId"]))
		for _, p := range List(def["parameters"]) {
			if Obj(p)["presenter"] == true || Has(Obj(p), "variableId") {
				return true
			}
		}
	}
	return false
}
