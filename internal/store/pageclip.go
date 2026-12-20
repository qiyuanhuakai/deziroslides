package store

import (
	"reflect"
	"slices"
	"strings"
)

var dependencyFields = map[string]string{
	"videoAssetId": "assets",
	"assetId":      "assets", "logoId": "assets", "datasetId": "datasets", "themeId": "themes", "masterId": "masters", "layoutId": "layouts", "referenceId": "references", "citationIds": "references", "var": "variables", "variableId": "variables",
}

func walkFields(x any, fn func(O, string, string)) {
	switch v := x.(type) {
	case O:
		for key, item := range v {
			if kind := dependencyFields[strings.TrimPrefix(key, "x-")]; kind != "" {
				fn(v, key, kind)
			}
			walkFields(item, fn)
		}
	case []any:
		for _, item := range v {
			walkFields(item, fn)
		}
	}
}

// CopyPages follows the chosen pages' dependency graph. It never writes the
// other pages or unrelated assets to the system clipboard.
func CopyPages(p *Plan, ids []any) (O, error) {
	b := p.Book
	clip := O{"slides": []any{}, "scenes": []any{}}
	var copyRecord func(string, string)
	copyRecord = func(kind, id string) {
		if id == "" || Find(clip, kind, id) != nil {
			return
		}
		src := b.Get(kind, id)
		if src == nil {
			return
		}
		record := Copy(src)
		if kind == "slides" {
			for _, key := range []string{"masterId", "themeId"} {
				if Has(Obj(p.Doc["meta"]), key) && !Has(record, key) {
					record[key] = Obj(p.Doc["meta"])[key]
				}
			}
		}
		clip[kind] = append(List(clip[kind]), record)
		walkFields(record, func(o O, k, collection string) {
			copyRecord(collection, Str(o[k]))
			for _, v := range List(o[k]) {
				copyRecord(collection, Str(v))
			}
		})
		if kind == "scenes" {
			// Embedded faces are dependencies of the resolved styles and rich text,
			// even if there is no literal assetId in the scene's source.
			for asset := range Obj(Obj(b.Scenes[id].Doc["meta"])["x-assets"]) {
				copyRecord("assets", asset)
			}
			for _, v := range List(record["views"]) {
				copyRecord("scenes", Str(Obj(v)["sceneId"]))
			}
			for _, v := range List(record["events"]) {
				for _, a := range List(Obj(v)["actions"]) {
					copyRecord("scenes", Str(Obj(a)["sceneId"]))
				}
			}
		}
	}
	for _, x := range ids {
		page, ok := b.Page(Str(x))
		if !ok {
			return nil, issue("NOT_FOUND", "/slide_id", Str(x))
		}
		copyRecord("slides", page.ID())
		copyRecord("scenes", page.SceneID())
	}
	// Semantic groups may span a much larger document. Keep only links with
	// at least two copied endpoints. Never pull an unrelated page into a copy.
	included := func(x any) bool { return Find(clip, "scenes", Str(Obj(x)["sceneId"])) != nil }
	for _, raw := range List(p.Doc["links"]) {
		link := Copy(Obj(raw))
		if members := List(link["members"]); members != nil {
			link["members"] = slices.DeleteFunc(members, func(v any) bool { return !included(v) })
			if len(List(link["members"])) < 2 {
				continue
			}
		} else if !included(link["from"]) || !included(link["to"]) {
			continue
		}
		clip["links"] = append(List(clip["links"]), link)
	}
	for _, item := range List(clip["scenes"]) {
		scene := Obj(item)
		sid := Str(scene["id"])
		for _, object := range allObjects(scene) {
			target := Str(Obj(object["referenceKey"])["sceneId"])
			if object["type"] != "reference" || target == "" || Find(clip, "scenes", target) != nil {
				continue
			}
			id := Str(object["id"])
			text := Str(Definition(b.Scenes[sid].Doc, id)["content"])
			clip["externalLabels"] = append(List(clip["externalLabels"]), O{"scene": sid, "object": id, "text": text})
		}
	}
	return clip, nil
}

// CopySections carries section boundaries, including empty chapters. The
// whole selection shares one ID map for forward and backward references.
func CopySections(p *Plan, ids []any) (O, error) {
	var pages, sections []any
	for _, item := range List(p.Doc["sections"]) {
		row := Obj(item)
		if slices.Contains(ids, row["id"]) {
			sections = append(sections, Copy(row))
			pages = append(pages, List(row["slideIds"])...)
		}
	}
	if len(ids) == 0 || len(sections) != len(ids) {
		return nil, issue("NOT_FOUND", "/section_id")
	}
	clip, err := CopyPages(p, pages)
	if err != nil {
		return nil, err
	}
	clip["sections"] = sections
	return clip, nil
}

// PastePages allocates all new IDs before rewriting references, so links in
// either direction across an imported batch resolve to the imported objects.
func PastePages(d, clip O, after string) (string, error) {
	return pasteBatch(d, clip, after, "", false)
}

func PasteSections(d, clip O, after string) (string, error) {
	return pasteBatch(d, clip, after, "", true)
}

func AppendToSection(d, clip O, section string) (string, error) {
	if Find(d, "sections", section) == nil {
		return "", issue("NOT_FOUND", "/section_id", section)
	}
	return pasteBatch(d, clip, "", section, false)
}

// If a dependency gets a fresh ID, a byte-identical master/layout may still
// refer to a different destination object.
func sameRecord(prev, source O, rename map[string]map[string]string) bool {
	if !reflect.DeepEqual(prev, source) {
		return false
	}
	same := true
	walkFields(source, func(o O, k, kind string) {
		ids := List(o[k])
		if ids == nil {
			ids = []any{o[k]}
		}
		for _, id := range ids {
			if newID := rename[kind][Str(id)]; newID != "" && newID != id {
				same = false
			}
		}
	})
	return same
}

func importRecords(d, clip O, pages bool) (map[string]map[string]string, error) {
	rename := map[string]map[string]string{}
	kinds := []string{"assets", "references", "datasets"}
	if pages {
		kinds = append(kinds, "variables", "themes", "masters", "layouts", "slides", "scenes", "links")
	}
	for _, kind := range kinds {
		rename[kind] = map[string]string{}
		for _, x := range List(clip[kind]) {
			o := Obj(x)
			id := Str(o["id"])
			if id == "" || rename[kind][id] != "" {
				return nil, issue("INVALID_ID", "/clipboard/"+kind, id)
			}
			name := id
			if prev := Find(d, kind, id); kind == "slides" || kind == "scenes" || kind == "links" || prev != nil && !sameRecord(prev, o, rename) {
				name = Unique(kind)
			}
			if kind == "assets" {
				for _, v := range List(d[kind]) {
					if Str(o["digest"]) != "" && Obj(v)["digest"] == o["digest"] {
						name = Str(Obj(v)["id"])
						break
					}
				}
			}
			rename[kind][id] = name
			o["id"] = name
		}
	}
	rewriteRefs(clip, rename["slides"], rename["scenes"])
	// Preserve continuity inside a copied group without accidentally matching
	// the source or an unrelated neighbour in the destination.
	continuities := map[string]string{}
	for _, raw := range List(clip["scenes"]) {
		for _, el := range allObjects(Obj(raw)) {
			for _, prop := range []string{"continuityId", "x-continuityId"} {
				if cid := Str(el[prop]); cid != "" {
					if continuities[cid] == "" {
						continuities[cid] = Unique("link")
					}
					el[prop] = continuities[cid]
				}
			}
		}
	}
	walkFields(clip, func(o O, k, kind string) {
		if v := rename[kind][Str(o[k])]; v != "" {
			o[k] = v
		}
		for i, val := range List(o[k]) {
			if v := rename[kind][Str(val)]; v != "" {
				List(o[k])[i] = v
			}
		}
	})
	for kind := range rename {
		if kind == "slides" {
			continue
		}
		for _, v := range List(clip[kind]) {
			if Find(d, kind, Str(Obj(v)["id"])) == nil {
				d[kind] = append(List(d[kind]), v)
			}
		}
	}

	return rename, nil
}

func pasteBatch(d, clip O, after, section string, sections bool) (string, error) {
	empty := len(List(clip["slides"])) == 0
	if sections && len(List(clip["sections"])) == 0 || !sections && empty || empty != (len(List(clip["scenes"])) == 0) {
		return "", issue("INVALID_COMMAND", "/clipboard")
	}
	clip = Copy(clip)
	rename, err := importRecords(d, clip, true)
	if err != nil {
		return "", err
	}
	first := ""
	if sections {
		at := indexOf(List(d["sections"]), "id", after)
		if after != "" && at < 0 {
			return "", issue("NOT_FOUND", "/after_section_id", after)
		}
		seen := map[string]bool{}
		for _, v := range List(clip["sections"]) {
			s := Obj(v)
			if s == nil || Str(s["id"]) == "" {
				return "", issue("INVALID_ID", "/clipboard/sections")
			}
			s["id"] = Unique("sec")
			for i, old := range List(s["slideIds"]) {
				id := rename["slides"][Str(old)]
				if id == "" || seen[id] {
					return "", issue("INVALID_ID", "/clipboard/sections/slideIds", Str(old))
				}
				seen[id] = true
				List(s["slideIds"])[i] = id
			}
		}
		if len(seen) != len(rename["slides"]) {
			return "", issue("UNASSIGNED_SLIDE", "/clipboard")
		}
		d["sections"] = slices.Insert(List(d["sections"]), at+1, List(clip["sections"])...)
	}
	for _, x := range List(clip["slides"]) {
		o := Obj(x)
		id := Str(o["id"])
		if first == "" {
			first = id
		}
		if Find(clip, "scenes", Str(o["sceneId"])) == nil {
			return "", issue("DANGLING_SCENE", "/clipboard", id)
		}
		d["slides"] = append(List(d["slides"]), x)
		if sections {
			continue
		}
		target := O{}
		if after != "" || section == "" {
			target["after_slide_id"] = after
		}
		if err := PlacePage(d, id, section, target); err != nil {
			return "", err
		}
		after = id
	}
	return first, nil
}

func TransferPages(d O, plan *Plan, ids []any, after string) (string, error) {
	if len(ids) == 0 || slices.Contains(ids, any("")) {
		return "", issue("INVALID_ID", "/slide_ids")
	}
	clip, err := CopyPages(plan, ids)
	if err != nil {
		return "", err
	}
	return PastePages(d, clip, after)
}
