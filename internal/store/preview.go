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
	scenes, aux, tables, assets := O{}, O{}, O{}, O{}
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
		for _, k := range []string{"events", "bindings"} {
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
