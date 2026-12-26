package main

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) enum(label, value, keys, prefix string) *inputValue {
	opts := []desktop.Choice{}
	for _, key := range strings.Fields(keys) {
		opts = append(opts, desktop.Choice{ID: key, Label: d.T(prefix + key)})
	}
	if value == "" && len(opts) > 0 {
		value = opts[0].ID
	}
	return d.pick(label, value, opts)
}
func optString(o O, key, s string) {
	if s == "" {
		delete(o, key)
	} else {
		o[key] = s
	}
}
func itemList(rows []any, row O, remove bool) []any {
	out := slices.Clone(rows)
	id := recID(row)
	for i, raw := range out {
		if recID(store.Obj(raw)) == id {
			if remove {
				return slices.Delete(out, i, i+1)
			}
			out[i] = row
			return out
		}
	}
	if !remove {
		out = append(out, row)
	}
	return out
}
func textProperty(o O) string {
	return cmp.Or(map[string]string{"edge": "label", "text": "content", "image": "alt", "svg": "alt"}[store.Str(o["type"])], "text")
}
func (d *editDialog) noForm(hint string) { d.build = func() { d.hint(d.T(hint)) } }
func (d *editDialog) chooseObject(defaultID string, options []any, label string) *inputValue {
	if lookup(options, defaultID) == nil {
		defaultID = recID(recAt(options, 0))
	}
	opts := []desktop.Choice{}
	for _, v := range options {
		o := store.Obj(v)
		name := cmp.Or(store.Str(o["name"]), store.Str(o["title"]), shortLabel(o))
		name = strings.TrimSpace(stage.ParseText(name, 16).String())
		if name != "" && name != recID(o) {
			name += "   ·   "
		} else {
			name = ""
		}
		opts = append(opts, desktop.Choice{ID: recID(o), Label: name + recID(o)})
	}
	return d.pick(label, defaultID, opts)
}
func (d *editDialog) entityForm() {
	objs := d.objectChoices()
	if len(objs) == 0 {
		d.noForm("semNoObject")
		return
	}
	var change editDraft
	d.build = func() {
		var id, tab *inputValue
		d.pair(func() { id = d.chooseObject(d.targetID(), objs, "targetObject") }, func() {
			tab = d.pick("semScope", "semanticObject", d.choices("semanticObject", "semReplace", "semRestore"))
		})
		ui.Dynamic(func() {
			obj := lookup(objs, id.Get())
			var use O
			for _, raw := range store.List(d.local()["occurrences"]) {
				if item := store.Obj(raw); item["elementId"] == recID(obj) {
					use = item
					break
				}
			}
			change = nil
			switch tab.Get() {
			case "semReplace":
				change = d.replaceObject(obj)
			case "semRestore":
				change = d.restoreOverride(obj, use)
			default:
				change = d.entityFields(obj, use)
			}
		})
	}
	d.transaction(func() ([]any, O, error) {
		if change == nil {
			return nil, nil, errors.New(d.T("semNoSource"))
		}
		return change()
	})
}
func (d *editDialog) entityFields(obj, use O) editDraft {
	rows := store.List(d.deck()["entities"])
	id := recID(obj)
	field := textProperty(obj)
	bind := d.listSelect("semEntity", store.Str(use["entityId"]), rows, "semNew")
	entityID, useID := store.Unique("entity"), cmp.Or(recID(use), store.Unique("use"))
	var draft editDraft
	ui.Dynamic(func() {
		original := lookup(rows, bind.Get())
		key := cmp.Or(recID(original), entityID)
		var name, role *inputValue
		label := []rune(stage.ParseText(cmp.Or(store.Str(obj["name"]), shortLabel(obj), id), 16).String())
		d.pair(func() {
			name = d.field("semName", cmp.Or(store.Str(original["name"]), string(label[:min(65, len(label))])))
		}, func() {
			role = d.enum("semRole", cmp.Or(store.Str(original["role"]), "subject"), "title conclusion evidence source annotation subject connector datum decoration", "semRole.")
		})
		source := d.field("semSource", store.Str(original["source"]))
		desc := d.area("semDescription", store.Str(original["description"]), 68, false)
		options := []string{"semKeep"}
		if slices.Contains([]string{"text", "edge", "shape"}, store.Str(obj["type"])) {
			options = append(options, "semLocal", "semShared", "semInherited")
		}
		if recID(use) != "" {
			options = append(options, "semDetach", "semUnbind")
		}
		action := d.pick("semScope", "semKeep", d.choices(options...))
		raw := cmp.Or(store.Str(store.Obj(use["overrides"])[field]), store.Str(store.Obj(original["defaults"])[field]), store.Str(obj[field]))
		if field == "content" {
			raw = stage.ParseText(raw, 18).String()
		}
		content := ui.NewSignal(raw)
		ui.Dynamic(func() {
			if k := action.Get(); k == "semLocal" || k == "semShared" {
				d.header("semContent")
				d.Area(d.T("semContent"), content, false, false)
			}
		})
		count := 0
		for _, sc := range store.List(d.deck()["scenes"]) {
			for _, r := range store.List(store.Obj(sc)["occurrences"]) {
				if store.Obj(r)["entityId"] == key {
					count++
				}
			}
		}
		d.hint(fmt.Sprintf("%s   %d", d.T("affectedUses"), count))
		draft = func() ([]any, O, error) {
			args := O{"select": []string{id}}
			if action.Peek() == "semUnbind" {
				return []any{removeRecord(d.scene, "occurrences", recID(use))}, args, nil
			}
			if strings.TrimSpace(name.Peek()) == "" {
				return nil, nil, errors.New(d.T("invalid"))
			}
			if action.Peek() == "semDetach" {
				return []any{O{"type": "split_entity", "scene_id": d.scene, "occurrence_id": recID(use), "new_entity_id": entityID, "name": name.Peek()}}, args, nil
			}
			entity := store.With(original, O{"id": key, "role": role.Peek(), "name": strings.TrimSpace(name.Peek()), "inferred": false})
			optString(entity, "source", source.Peek())
			optString(entity, "description", desc.Peek())
			overrides := O{}
			maps.Copy(overrides, store.Obj(use["overrides"]))
			text := content.Peek()
			if field == "content" {
				text = html.EscapeString(text)
			}
			switch action.Peek() {
			case "semLocal":
				overrides[field] = text
			case "semShared":
				entity["defaults"] = store.With(store.Obj(entity["defaults"]), O{field: text})
				delete(overrides, field)
			case "semInherited":
				delete(overrides, field)
			}
			occurrence := store.With(use, O{"id": useID, "entityId": key, "elementId": id, "overrides": overrides})
			return []any{upsert("entities", entity), sceneRecord(d.scene, "occurrences", occurrence)}, args, nil
		}
	})
	return func() ([]any, O, error) { return draft() }
}
func (d *editDialog) replaceObject(o O) editDraft {
	if o["type"] == "edge" || o["type"] == "group" {
		d.hint(d.T("semNoSource"))
		return nil
	}
	initial := store.Str(o["type"])
	if initial != "text" && initial != "image" {
		initial = "shape"
	}
	kind := d.enum("semType", initial, "text shape image", "")
	var shape, asset *inputValue
	ui.Dynamic(func() {
		switch kind.Get() {
		case "shape":
			shape = d.enum("shape", store.Str(o["shape"]), "rect ellipse diamond triangle", "")
		case "image":
			var images []desktop.Choice
			for _, it := range store.List(d.deck()["assets"]) {
				a := store.Obj(it)
				if strings.HasPrefix(store.Str(a["mediaType"]), "image/") {
					images = append(images, desktop.Choice{ID: recID(a), Label: cmp.Or(store.Str(a["filename"]), recID(a))})
				}
			}
			asset = d.pick("image", store.Str(o["assetId"]), images)
		}
	})
	text := d.area("semContent", stage.ParseText(store.Str(o[textProperty(o)]), 16).String(), 95, false)
	d.hint(d.T("semReplaceHint"))
	return func() ([]any, O, error) {
		elem := O{"type": kind.Peek()}
		switch kind.Peek() {
		case "shape":
			elem["text"] = text.Peek()
			elem["shape"] = shape.Peek()
		case "text":
			elem["content"] = html.EscapeString(text.Peek())
		case "image":
			if asset.Peek() == "" {
				return nil, nil, errors.New(d.T("noPictures"))
			}
			elem["assetId"] = asset.Peek()
			elem["alt"] = text.Peek()
		}
		return []any{O{"type": "replace_object", "element_id": recID(o), "scene_id": d.scene, "element": elem}}, O{"select": []string{recID(o)}}, nil
	}
}
func (d *editDialog) restoreOverride(o, use O) editDraft {
	entries := []desktop.Choice{}
	for _, k := range slices.Sorted(maps.Keys(store.Obj(use["overrides"]))) {
		entries = append(entries, desktop.Choice{ID: "occ." + k, Label: d.T(k)})
	}
	for _, raw := range store.List(d.local()["overrides"]) {
		item := store.Obj(raw)
		if item["targetId"] == recID(o) {
			entries = append(entries, desktop.Choice{ID: recID(item), Label: d.T(store.Str(item["property"])) + " · " + cmp.Or(store.Str(item["stepId"]), d.T("global"))})
		}
	}
	if len(entries) == 0 {
		d.hint(d.T("semNone"))
		return nil
	}
	which := d.pick("semOverride", entries[0].ID, entries)
	return func() ([]any, O, error) {
		cmd := removeRecord(d.scene, "overrides", which.Peek())
		if key, yes := strings.CutPrefix(which.Peek(), "occ."); yes {
			x := store.Copy(use)
			delete(store.Obj(x["overrides"]), key)
			cmd = sceneRecord(d.scene, "occurrences", x)
		}
		return []any{cmd}, O{"select": []string{recID(o)}}, nil
	}
}

func (d *editDialog) guardForm() {
	rules := store.List(d.deck()["protections"])
	datasets := store.List(d.deck()["datasets"])
	options := "scene slide book"
	if len(d.selection) > 0 {
		options = "selection " + options
	}
	if d.currentStep() != nil {
		options += " step"
	}
	if len(datasets) > 0 {
		options += " data"
	}
	ids := slices.Clone(d.selection)
	var scope, prop, level, dataset *inputValue
	var tree *ui.Signal[bool]
	fresh := map[string]string{}
	for _, id := range append(slices.Clone(ids), "") {
		fresh[id] = store.Unique("guard")
	}
	d.build = func() {
		scope = d.enum("semScope", "", options, "semScope.")
		ui.Dynamic(func() {
			if scope.Get() == "data" {
				dataset = d.listSelect("semDataset", "", datasets, "")
				prop = ui.NewSignal("data")
			} else {
				prop = d.enum("semProperty", "object", "object text layout style data animation camera notes position offset", "semProp.")
			}
		})
		level = d.enum("semLevel", "locked", "normal prefer locked", "semLevel.")
		tree = d.flag("semSubtree", false)
		d.hint(d.T("semGuardHelp"))
		d.header("semFilterRules")
		if len(rules) == 0 {
			d.hint(d.T("semEmptyRules"))
		}
		for _, raw := range rules {
			r := store.Obj(raw)
			label := cmp.Or(store.Str(r["elementId"]), store.Str(r["stepId"]), store.Str(r["slideId"]), store.Str(r["recordId"]), store.Str(r["sceneId"]), d.T("semScope.book"))
			d.hint(label + " · " + d.T("semProp."+cmp.Or(store.Str(r["property"]), "object")) + " · " + d.T("semLevel."+store.Str(r["level"])))
		}
		d.header("semOrigin")
		rows, _ := d.api.Structure(d.rev, jsonText(O{"scene_id": d.scene}))
		for _, row := range rows {
			if !slices.Contains(ids, store.Str(row["element_id"])) {
				continue
			}
			for _, key := range slices.Sorted(maps.Keys(store.Obj(row["origins"]))) {
				d.hint(store.Str(row["name"]) + " · " + key + " · " + d.T("semOrigin."+store.Str(store.Obj(row["origins"])[key])))
			}
		}
	}
	d.single(func() (O, error) {
		where := O{"property": prop.Peek()}
		targets := []string{""}
		switch scope.Peek() {
		case "selection":
			targets = ids
			where["sceneId"] = d.scene
		case "scene":
			where["sceneId"] = d.scene
		case "step":
			where["sceneId"] = d.scene
			where["stepId"] = recID(d.currentStep())
		case "slide":
			where["slideId"] = d.page
		case "data":
			where["collection"] = "datasets"
			where["recordId"] = dataset.Peek()
		}
		newRules := []any{}
		for _, v := range rules {
			r := store.Obj(v)
			id := store.Str(r["elementId"])
			if slices.Contains(targets, id) && !slices.ContainsFunc([]string{"property", "sceneId", "slideId", "stepId", "collection", "recordId"}, func(k string) bool { return r[k] != where[k] }) {
				fresh[id] = recID(r)
				continue
			}
			newRules = append(newRules, r)
		}
		if level.Peek() != "normal" {
			for _, id := range targets {
				r := store.With(where, O{"id": fresh[id], "level": level.Peek()})
				if id != "" {
					r["elementId"] = id
					r["subtree"] = tree.Peek()
				}
				newRules = append(newRules, r)
			}
		}
		return O{"type": "edit_protections", "protections": newRules}, nil
	})
}
