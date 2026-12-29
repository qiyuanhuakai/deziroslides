package store

import (
	"maps"
	"strings"
)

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
		out.filterLists(nil, "", nil, nil)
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
	if layout := book.playbackMap(allowed); len(layout) > 0 {
		meta["x-map"] = layout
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
		if len(List(scene["relations"]))+len(List(scene["instances"]))+len(List(scene["occurrences"])) > 0 {
			for _, elem := range allObjects(local.Doc) {
				if IsPrivate(elem) {
					return issue("PRIVATE_CONTENT", "/scenes", id, Str(elem["id"]))
				}
			}
		}
		if runtime[id] == nil {
			if err := book.checkPublic(id); err != nil {
				return err
			}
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
		book.parameterControls(scene, info, true)
		runtimeLayout(scene, info)
		for _, k := range []string{"events", "controls", "bindings", "diagrams"} {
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
			if n > 0 && len(p.Steps[n-1].Span) > 0 {
				src := List(book.Get("scenes", stop.SceneID)["steps"])
				var all []string
				for j, prior := range p.Steps[n-1].Span {
					i := stop.Index - len(p.Steps[n-1].Span) + j
					if i >= 0 && i < len(src) && (prior.Join != nil || i == stop.Index-1) {
						if msg := Str(Obj(src[i])["note"]); msg != "" {
							all = append(all, msg)
						}
					}
				}
				def["note"] = strings.Join(all, "\n\n")
			}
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
	refs := usedVariables(runtime)
	for _, entry := range runtime {
		info := Obj(entry)
		if Has(info, "variables") {
			localRefs := usedVariables(O{"scene": info})
			var visible []any
			for _, variable := range List(info["variables"]) {
				if localRefs[Str(Obj(variable)["id"])] {
					visible = append(visible, variable)
				}
			}
			if len(visible) == 0 {
				delete(info, "variables")
			} else {
				info["variables"] = visible
			}
		}
	}
	for _, key := range []string{"links", "variables"} {
		var public []any
		for _, v := range List(p.Doc[key]) {
			if !IsPrivate(Obj(v)) {
				if key == "links" {
					if data := runtimeLink(Obj(v), runtime); data != nil {
						public = append(public, data)
					}
				} else if refs[Str(Obj(v)["id"])] {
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

// PlaybackStart returns the public pose immediately before a step. Base and
// transition bases were already filtered by Playback. Intermediate compiler
// snapshots are not serialized, so they still need the same filtering before
// a native evaluator can use them in place of the public track history.
func (p *Plan) PlaybackStart(completed int) State {
	if completed == 0 {
		return p.Base
	}
	step := &p.Steps[completed-1]
	if step.Transition != nil {
		return step.Transition.Base
	}
	q := Plan{Base: step.S}
	q.filterLists(nil, "", nil, nil)
	return q.Base
}

// Only replace objects that have editing annotations or dynamic lists.
// A list in the source can refer to pages outside the exported route.
func (p *Plan) filterLists(book *Book, sid string, allowed, cited map[string]bool) {
	object := func(o O) O {
		v, changed := pruneAnnotations(o)
		data := Obj(o["x-data"])
		if book != nil && o["x-kind"] == "reference" && (data["variant"] == "agenda" || data["variant"] == "bibliography") {
			out := maps.Clone(Obj(v))
			out["content"] = book.listText(sid, data, allowed, cited)
			return out
		}
		if data := Obj(o["x-dataset"]); data != nil {
			trimmed := maps.Clone(Obj(v))
			trimmed["x-dataset"] = runtimeDataset(Obj(trimmed["x-dataset"]))
			return trimmed
		}
		if changed {
			return Obj(v)
		}
		return nil
	}
	filter := func(s State) State {
		replaced := false
		if v, changed := pruneAnnotations(s.Camera); changed {
			s.Camera = Obj(v)
		}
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
		if len(step.Span) > 0 {
			sub := &Plan{Steps: step.Span}
			sub.filterLists(book, sid, allowed, cited)
			step.Span = sub.Steps
		}
		if len(step.Motion) > 0 {
			step.Motion = append([]MotionTrack{}, step.Motion...)
			for j, t := range step.Motion {
				// publicInfo recursively removes annotations, copying only
				// branches it changes. This loop owns the outer map but
				// never edits nested path samples or other public data.
				clean := maps.Clone(Obj(publicInfo(t.Spec)))
				for k := range clean {
					if len(k) > 2 && k[:2] == "x-" {
						delete(clean, k)
					}
				}
				// Preserve only matching public target IDs, never arbitrary
				// extension payloads, editor metadata or stale references.
				if Has(t.Spec, EntryVisible) && EntryEffect(clean) {
					var shown []any
					for _, id := range motionIDs(clean, "targets") {
						if ShownAtEntry(t.Spec, id) {
							shown = append(shown, id)
						}
					}
					if len(shown) > 0 {
						clean[EntryVisible] = shown
					}
				}
				step.Motion[j].Spec = clean
			}
		}
		if step.Transition != nil {
			tr := *step.Transition
			tr.Base = filter(tr.Base)
			step.Transition = &tr
		}
		replaced := false
		for j, track := range step.Tracks {
			v, changed := pruneAnnotations(track.Anim)
			if c := object(track.Patch); c != nil || changed {
				if !replaced {
					step.Tracks = append([]*Track{}, step.Tracks...)
					replaced = true
				}
				tr := *track
				if c != nil {
					tr.Patch = c
				}
				if changed {
					tr.Anim = Obj(v)
				}
				step.Tracks[j] = &tr
			}
		}
	}
}

func (b *Book) checkPublic(sceneID string) error {
	if IsPrivate(b.Get("scenes", sceneID)) {
		return issue("PRIVATE_SCENE", "/scenes", sceneID)
	}
	local := b.Scenes[sceneID]
	if IsPrivate(Obj(local.Doc["meta"])) {
		return issue("PRIVATE_CONTENT", "/scenes", sceneID)
	}

	for _, e := range allObjects(b.Get("scenes", sceneID)) {
		if e["type"] == "citation" {
			for _, v := range citationIDs(e) {
				if IsPrivate(b.Get("references", Str(v))) {
					return issue("PRIVATE_CITATION", "/references", Str(v))
				}
			}
		}
		if IsPrivate(e) {
			return issue("PRIVATE_CONTENT", "/scenes", sceneID, Str(e["id"]))
		}
	}
	// A chart or table ships its entire dataset, unlike a binding that
	// projects a single cell. Reject it if even one row or column is private.
	checked := map[string]bool{}
	check := func(obj O, id string) error {
		if IsPrivate(obj) || containsPrivate(obj["x-data"]) {
			return issue("PRIVATE_CONTENT", "/scenes", sceneID, id)
		}
		if table := Obj(obj["x-dataset"]); table != nil {
			key := Str(table["id"])
			if !checked[key] {
				if containsPrivate(table) {
					return issue("PRIVATE_DATASET", "/datasets", key, sceneID, id)
				}
				checked[key] = true
			}
		}
		return nil
	}
	for _, id := range local.Base.Order {
		if err := check(local.Base.Elements[id], id); err != nil {
			return err
		}
	}
	for i, s := range local.Steps {
		if step := Obj(List(local.Doc["steps"])[i]); IsPrivate(step) {
			return issue("PRIVATE_CONTENT", "/scenes", sceneID, Str(step["id"]))
		}
		for _, tr := range s.Tracks {
			if err := check(tr.Patch, tr.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
func containsPrivate(v any) bool {
	switch x := v.(type) {
	case O:
		if IsPrivate(x) {
			return true
		}
		for k, y := range x {
			if k != "values" && containsPrivate(y) {
				return true
			}
		}
	case []any:
		for _, y := range x {
			if containsPrivate(y) {
				return true
			}
		}
	}
	return false
}
func (p *Plan) Supplement(id string) (*Plan, error) {
	b := p.Book
	s := b.Get("scenes", id)
	if s == nil || s["supplement"] != true || IsPrivate(s) || b.Roots[id] != nil {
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
		if IsPrivate(b.Get("assets", key)) {
			return nil, issue("PRIVATE_ASSET", "/assets", key, id)
		}
	}
	for _, w := range b.Warnings {
		if w.Code == "MISSING_ASSET" && len(w.IDs) > 0 && w.IDs[0] == id {
			return nil, &w
		}
	}
	Obj(out.Doc["meta"])["x-assets"] = assets
	allowed := map[string]bool{}
	for _, stop := range p.Stops {
		allowed[stop.SlideID] = true
	}
	cited := map[string]bool{}
	for _, obj := range allObjects(s) {
		if obj["type"] == "citation" {
			for _, name := range citationIDs(obj) {
				cited[Str(name)] = true
			}
		}
	}
	out.filterLists(b, id, allowed, cited)
	return out, nil
}
