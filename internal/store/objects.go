package store

import (
	"reflect"
	"slices"
	"strings"
)

// CopyObjects captures only the selected graph at one stop. Convert renderer
// primitives back to source object types so charts, code, equations and media
// remain editable. A detached child retains its world transform.
func CopyObjects(p *Plan, sid string, index int, ids []string) (O, error) {
	local, err := p.Local("", sid)
	if err != nil {
		return nil, err
	}
	if index < 0 || index > len(local.Steps) {
		return nil, issue("NOT_FOUND", "/step_index")
	}
	state := local.At(index).S
	items := state.SelectionObjects(ids)
	selected := map[string]bool{}
	for _, o := range items {
		selected[Str(o["id"])] = true
	}
	objects := []any{}
	sc := O{"id": sid, "steps": []any{}}
	clip := O{"scenes": []any{sc}}
	for _, item := range items {
		id := Str(item["id"])
		if item["x-master"] == true {
			return nil, issue("PROTECTED_OBJECT", "/selection", id)
		}
		o := Copy(item)
		if parent := Str(o["parentId"]); parent != "" && !selected[parent] {
			patch, ok := state.reparent(id, nil)
			if !ok {
				return nil, issue("INVALID_TRANSFORM", "/selection", id)
			}
			Apply(o, patch)
			delete(o, "parentId")
		}
		kind := Str(o["x-kind"])
		if kind != "" {
			o["type"] = kind
			delete(o, "content")
		}
		for _, name := range extendedFields {
			if v, ok := o["x-"+name]; ok {
				o[name] = v
				delete(o, "x-"+name)
			}
		}
		if v, ok := o["x-private"]; ok {
			o["private"] = v
			delete(o, "x-private")
		}
		for _, k := range []string{"x-plane", "x-kind", "x-master", "x-dataset", "x-styleSources", "x-chartColors", "continuityId", "slotId", "containerId", "layerId", "planeId"} {
			delete(o, k)
		}
		if key := Obj(o["referenceKey"]); key != nil && kind == "reference" {
			if Str(key["sceneId"]) == "" {
				key["sceneId"] = sid
			}
			if key["sceneId"] != sid || !selected[Str(key["elementId"])] {
				clip["externalLabels"] = append(List(clip["externalLabels"]), O{"scene": sid, "object": id, "text": Str(item["content"])})
			}
		}
		// Source values absent from local overrides retain inheritance when
		// duplicated in place. Cross-document paste keeps the displayed style.
		if p.Book != nil {
			source := Definition(p.Book.Get("scenes", sid), id)
			inherited := []any{}
			for name, origin := range Obj(item["x-styleSources"]) {
				if origin != "object" && !Has(Obj(source["style"]), name) && reflect.DeepEqual(Obj(item["style"])[name], Obj(local.Base.Elements[id]["style"])[name]) {
					inherited = append(inherited, name)
				}
			}
			if len(inherited) > 0 {
				Ensure(clip, "inherited")[id] = inherited
			}
		}
		objects = append(objects, o)
	}
	sc["base"] = O{"elements": objects}
	if p.Book == nil {
		return clip, nil
	}
	take := func(kind, id string) {
		if id == "" || Find(clip, kind, id) != nil {
			return
		}
		if record := p.Book.Get(kind, id); record != nil {
			clip[kind] = append(List(clip[kind]), Copy(record))
		}
	}
	subsetSemantics(p.Book.Get("scenes", sid), sc, selected, true)
	copyRules(p.Doc, clip)
	copyParameters(p, clip)
	if rows := copyComponentMotion(p.Doc, p.Book.Get("scenes", sid), sc, local); len(rows) > 0 {
		clip["componentMotion"] = rows
	}
	walkFields(sc, func(parent O, key, kind string) {
		if !slices.Contains([]string{"assets", "references", "datasets", "components", "entities"}, kind) {
			return
		}
		take(kind, Str(parent[key]))
		for _, id := range List(parent[key]) {
			take(kind, Str(id))
		}
	})
	for _, v := range List(p.Doc["assets"]) {
		a := Obj(v)
		if strings.HasPrefix(Str(a["mediaType"]), "font/") && !IsPrivate(a) && needsFont(sc, Str(a["family"])) {
			take("assets", Str(a["id"]))
		}
	}
	return clip, nil
}

// PasteObjects imports referenced data and inserts the graph in one transaction.
// Clipboard documents never get to supply executable commands or new scenes.
func PasteObjects(d O, plan *Plan, sid string, index int, scope string, batch O, same bool) ([]string, error) {
	return pasteObjectsAt(d, plan, sid, index, scope, batch, same, nil)
}

// DuplicateAt preserves the current editing parent and uses the absolute
// preview coordinates. The clipboard and the original objects stay untouched.
func DuplicateAt(d O, plan *Plan, sid string, index int, scope string, ids []string, positions map[string]O) ([]string, error) {
	clip, err := CopyObjects(plan, sid, index, ids)
	if err != nil {
		return nil, err
	}
	local, err := plan.Local("", sid)
	if err != nil {
		return nil, err
	}
	sc := Obj(List(clip["scenes"])[0])
	for _, row := range List(Obj(sc["base"])["elements"]) {
		o := Obj(row)
		id := Str(o["id"])
		if positions[id] == nil {
			continue
		}
		src := local.At(index).S.Elements[id]
		if src["x-locked"] == true {
			return nil, issue("PROTECTED_OBJECT", "/selection", id)
		}
		if Str(src["parentId"]) != "" {
			for _, key := range []string{"parentId", "scale", "scaleX", "scaleY", "rotateZ", "pivotX", "pivotY", "rotateX", "rotateY", "z"} {
				if Has(src, key) {
					o[key] = src[key]
				} else {
					delete(o, key)
				}
			}
		}
	}
	return pasteObjectsAt(d, plan, sid, index, scope, clip, true, positions)
}
func pasteObjectsAt(d O, plan *Plan, sid string, index int, scope string, batch O, same bool, positions map[string]O) ([]string, error) {
	if scope == "step-only" && index > 0 {
		return nil, issue("INVALID_SCOPE", "/scope")
	}
	local, err := plan.Local("", sid)
	if err != nil {
		return nil, err
	}
	if index < 0 || index > len(local.Steps) {
		return nil, issue("NOT_FOUND", "/step_index")
	}
	clip := Copy(batch)
	if len(List(clip["scenes"])) != 1 {
		return nil, issue("INVALID_COMMAND", "/clipboard")
	}
	sc := Obj(List(clip["scenes"])[0])
	source := Str(sc["id"])
	if _, err = importRecords(d, clip, false); err != nil {
		return nil, err
	}
	var objects []O
	for _, x := range List(Obj(sc["base"])["elements"]) {
		o := Obj(x)
		if o == nil {
			return nil, issue("INVALID_COMMAND", "/clipboard/elements")
		}
		if same && source == sid {
			for _, key := range List(Obj(clip["inherited"])[Str(o["id"])]) {
				delete(Obj(o["style"]), Str(key))
			}
		}
		if o["type"] == "edge" && (!same || source != sid) {
			for _, end := range []string{"from", "to"} {
				if Definition(sc, Str(o[end])) == nil {
					return nil, issue("MISSING_ENDPOINT", "/clipboard/"+end, Str(o["id"]))
				}
			}
		}
		objects = append(objects, o)
	}
	if len(objects) == 0 {
		return nil, issue("INVALID_COMMAND", "/clipboard/elements")
	}
	var selected []string
	names := map[string]string{}
	err = EditLocal(d, "", sid, func(doc O) error {
		ed := Edit{Doc: doc, Plan: local, I: index, Scope: scope}
		var e error
		selected, e = ed.pasteAt(objects, source, sid, false, positions, names)
		return e
	})
	if err == nil {
		dest := Find(d, "scenes", sid)
		pasteSemantics(d, clip, dest, sc, names)
		first := 0
		if scope != "global" {
			first = index
		}
		err = pasteComponentMotion(dest, sc, names, List(clip["componentMotion"]), first, same && source == sid)
	}
	return selected, err
}
