package store

import "maps"

// Playback keeps source operations and unused assets out of the transport.
// It builds the same seekable timeline for native windows and offline files.
// The source plan and all documents it references are immutable.
func (p *Plan) Playback(notes bool) (*Plan, error) {
	out := *p
	meta := O{}
	for _, k := range []string{"title", "viewport", "fps", "x-background"} {
		if value, ok := Obj(p.Doc["meta"])[k]; ok {
			meta[k] = value
		}
	}
	defs := make([]any, 0, len(p.Steps))
	if p.Book == nil {
		for _, v := range List(p.Doc["steps"]) {
			step := Obj(v)
			o := O{"id": step["id"], "title": Str(step["title"])}
			if notes {
				o["note"] = Str(step["note"])
			}
			defs = append(defs, o)
		}
		out.Doc = O{"meta": meta, "steps": defs}
		return &out, nil
	}
	if len(p.Stops) == 0 {
		return nil, issue("EMPTY_ROUTE", "/sections")
	}
	book := p.Book
	allowed := map[string]bool{}
	for _, stop := range p.Stops {
		if page, ok := book.Page(stop.SlideID); !ok || IsPrivate(page.Slide) || IsPrivate(page.Section) {
			return nil, issue("PRIVATE_SLIDE", "/slides", stop.SlideID)
		}
		allowed[stop.SlideID] = true
	}
	assets, runtime, aux, tables := O{}, O{}, O{}, O{}
	var add func(string, bool) error
	add = func(id string, child bool) error {
		scene := book.Get("scenes", id)
		if scene == nil || IsPrivate(scene) {
			return issue("PRIVATE_SCENE", "/scenes", id)
		}
		if root := book.Roots[id]; root != nil && !allowed[Str(root["id"])] {
			return issue("EXCLUDED_TARGET", "/scenes", id)
		}
		local := book.Scenes[id]
		if err := book.checkPublic(id); err != nil {
			return err
		}
		if child && aux[id] == nil {
			sub, err := local.Playback(notes)
			if err != nil {
				return err
			}
			delete(Obj(sub.Doc["meta"]), "x-assets")
			if notes {
				note := Str(scene["note"])
				if root := book.Roots[id]; root != nil {
					note = Str(root["note"])
				}
				Obj(sub.Doc["meta"])["x-baseNote"] = note
			}
			aux[id] = sub
		}
		if runtime[id] != nil {
			return nil
		}
		info := O{"id": id}
		runtime[id] = info
		for _, k := range runtimeFields {
			if Has(scene, k) {
				info[k] = publicInfo(scene[k])
			}
		}
		for _, k := range []string{"events", "bindings"} {
			if err := book.fieldAccess(info[k], scene, tables, false); err != nil {
				return err
			}
		}
		for key, data := range Obj(Obj(local.Doc["meta"])["x-assets"]) {
			if IsPrivate(book.Get("assets", key)) {
				return issue("PRIVATE_ASSET", "/assets", key, id)
			}
			if Obj(data)["mediaType"] == "video/mp4" {
				assets[key] = PublicAsset(book.Get("assets", key))
			} else {
				assets[key] = data
			}
		}
		for _, v := range List(info["events"]) {
			for _, item := range List(Obj(v)["actions"]) {
				a := Obj(item)
				if a["type"] == "openScene" {
					if err := add(Str(a["sceneId"]), true); err != nil {
						return err
					}
				}
				if a["type"] == "jump" && !allowed[Str(a["slideId"])] {
					return issue("EXCLUDED_TARGET", "/slides", Str(a["slideId"]))
				}
			}
		}
		for _, v := range List(info["views"]) {
			if err := add(Str(Obj(v)["sceneId"]), true); err != nil {
				return err
			}
		}
		return nil
	}
	for n, stop := range p.Stops {
		if err := add(stop.SceneID, false); err != nil {
			return nil, err
		}
		page := book.Roots[stop.SceneID]
		source := page
		if stop.Index > 0 {
			source = Obj(List(book.Get("scenes", stop.SceneID)["steps"])[stop.Index-1])
		}
		def := O{"id": stop.Key, "title": Str(source["title"])}
		if notes {
			def["note"] = Str(source["note"])
		}
		if Has(source, "advanceMs") {
			def["advanceMs"] = source["advanceMs"]
		}
		if n == 0 {
			if notes {
				meta["x-baseNote"] = def["note"]
			}
			if Has(def, "advanceMs") {
				meta["x-advanceMs"] = def["advanceMs"]
			}
		} else {
			defs = append(defs, def)
		}
	}
	cited := map[string]bool{}
	for sid := range runtime {
		for _, e := range allObjects(book.Get("scenes", sid)) {
			if e["type"] == "citation" {
				for _, key := range citationIDs(e) {
					cited[Str(key)] = true
				}
			}
			if k := Obj(e["referenceKey"]); k != nil {
				if other := Str(k["sceneId"]); other != "" && runtime[other] == nil {
					return nil, issue("EXCLUDED_TARGET", "/scenes/referenceKey", sid, Str(e["id"]), other, Str(k["elementId"]))
				}
			}
		}
	}
	out.filterLists(book, p.Stops[0].SceneID, allowed, cited)
	for sid, sub := range aux {
		sub.(*Plan).filterLists(book, sid, allowed, cited)
	}
	for _, w := range book.Warnings {
		if len(w.IDs) > 0 && runtime[w.IDs[0]] != nil && (w.Code == "MISSING_ASSET" || w.Code == "UNPLACED_CONTENT") {
			return nil, &w
		}
	}
	for _, key := range []string{"links", "variables"} {
		var public []any
		for _, v := range List(p.Doc[key]) {
			if Obj(v)["private"] != true && Obj(v)["x-private"] != true {
				if key == "links" {
					if data := runtimeLink(Obj(v), runtime); data != nil {
						public = append(public, data)
					}
				} else {
					public = append(public, publicInfo(v))
				}
			}
		}
		if len(public) > 0 {
			meta["x-"+key] = public
		}
	}
	meta["x-scenes"] = runtime
	if len(tables) > 0 {
		meta["x-tables"] = tables
	}
	if len(assets) > 0 {
		meta["x-assets"] = assets
	}
	if len(aux) > 0 {
		meta["x-subplans"] = aux
	}
	out.Doc = O{"meta": meta, "steps": defs}
	out.Book = nil
	return &out, nil
}

// A dynamic list can mention data outside the route even when that data
// wasn't selected for export. Replace only such objects on the wire copy.
func (p *Plan) filterLists(book *Book, sid string, allowed, cited map[string]bool) {
	object := func(o O) O {
		if o["x-kind"] != "reference" {
			return nil
		}
		data := Obj(o["x-data"])
		if data["variant"] != "agenda" && data["variant"] != "bibliography" {
			return nil
		}
		out := maps.Clone(o)
		out["content"] = book.listText(sid, data, allowed, cited)
		return out
	}
	filter := func(s State) State {
		replaced := false
		for id, o := range s.Elements {
			if c := object(o); c != nil {
				if !replaced {
					s.Elements = maps.Clone(s.Elements)
					replaced = true
				}
				s.Elements[id] = c
			}
		}
		return s
	}
	p.Base = filter(p.Base)
	p.Steps = append([]Step{}, p.Steps...)
	for i := range p.Steps {
		step := &p.Steps[i]
		if len(p.Stops) > i+1 {
			sid = p.Stops[i+1].SceneID
		}
		if step.Transition != nil {
			tr := *step.Transition
			tr.Base = filter(tr.Base)
			step.Transition = &tr
		}
		replaced := false
		for j, track := range step.Tracks {
			if c := object(track.Patch); c != nil {
				if !replaced {
					step.Tracks = append([]*Track{}, step.Tracks...)
					replaced = true
				}
				tr := *track
				tr.Patch = c
				step.Tracks[j] = &tr
			}
		}
	}
}

func (b *Book) checkPublic(sceneID string) error {
	if IsPrivate(b.Get("scenes", sceneID)) {
		return issue("PRIVATE_SCENE", "/scenes", sceneID)
	}
	for _, element := range b.Scenes[sceneID].Base.Elements {
		if IsPrivate(element) {
			return issue("PRIVATE_CONTENT", "/scenes", sceneID, Str(element["id"]))
		}
	}

	for _, e := range allObjects(b.Get("scenes", sceneID)) {
		if e["type"] == "citation" {
			for _, v := range citationIDs(e) {
				if b.Get("references", Str(v))["private"] == true {
					return issue("PRIVATE_CITATION", "/references", Str(v))
				}
			}
		}
		if e["private"] == true || e["x-private"] == true {
			return issue("PRIVATE_CONTENT", "/scenes", sceneID, Str(e["id"]))
		}
	}
	for _, obj := range b.Scenes[sceneID].Base.Elements {
		if Obj(obj["x-dataset"])["private"] == true {
			return issue("PRIVATE_DATASET", "/datasets", sceneID, Str(obj["id"]))
		}
	}
	for _, s := range b.Scenes[sceneID].Steps {
		for _, tr := range s.Tracks {
			if Obj(tr.Patch["x-dataset"])["private"] == true {
				return issue("PRIVATE_DATASET", "/datasets", sceneID, tr.ID)
			}
		}
	}
	return nil
}
func (p *Plan) Supplement(id string) (*Plan, error) {
	b := p.Book
	s := b.Get("scenes", id)
	if s == nil || s["supplement"] != true || s["private"] == true || b.Roots[id] != nil {
		return nil, issue("EXCLUDED_TARGET", "/scenes", id)
	}
	if err := b.checkPublic(id); err != nil {
		return nil, err
	}
	out, err := b.Scenes[id].Playback(false)
	if err != nil {
		return nil, err
	}
	assets := maps.Clone(Obj(Obj(b.Scenes[id].Doc["meta"])["x-assets"]))
	for key := range assets {
		if b.Get("assets", key)["private"] == true {
			return nil, issue("PRIVATE_ASSET", "/assets", key, id)
		}
	}
	for _, w := range b.Warnings {
		if w.Code == "MISSING_ASSET" && len(w.IDs) > 0 && w.IDs[0] == id {
			return nil, &w
		}
	}
	Obj(out.Doc["meta"])["x-assets"] = assets
	return out, nil
}
