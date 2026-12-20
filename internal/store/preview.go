package store

import "maps"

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
	scenes, aux := O{}, O{}
	var add func(string)
	add = func(sid string) {
		if scenes[sid] != nil {
			return
		}
		sc := b.Get("scenes", sid)
		info := O{"id": sid}
		scenes[sid] = info
		for _, k := range []string{"events", "views", "bindings", "variables", "layers", "stages", "title", "planes", "spatial", "description"} {
			if Has(sc, k) {
				info[k] = sc[k]
			}
		}
		if sid != id {
			aux[sid] = b.Scenes[sid]
		}
		for _, key := range []string{"events", "views"} {
			for _, v := range List(sc[key]) {
				if key == "views" {
					add(Str(Obj(v)["sceneId"]))
				} else {
					for _, a := range List(Obj(v)["actions"]) {
						if Obj(a)["type"] == "openScene" {
							add(Str(Obj(a)["sceneId"]))
						}
					}
				}
			}
		}
	}
	add(id)
	meta["x-scenes"] = scenes
	meta["x-subplans"] = aux
	meta["x-variables"] = p.Doc["variables"]
	meta["x-links"] = p.Doc["links"]
	return &out, nil
}
