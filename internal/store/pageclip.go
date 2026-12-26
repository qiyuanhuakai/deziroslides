package store

import (
	"reflect"
	"slices"
	"strings"
)

var dependencyFields = map[string]string{
	"audioAssetId": "assets", "videoAssetId": "assets", "entityId": "entities", "entityIds": "entities", "componentId": "components",
	"assetId": "assets", "logoId": "assets", "datasetId": "datasets", "themeId": "themes", "masterId": "masters", "layoutId": "layouts", "referenceId": "references", "citationIds": "references", "var": "variables", "variableId": "variables",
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
	// Keep only the linked endpoints in the batch. Store external endpoint
	// IDs separately so the caller can offer to reconnect them without
	// pulling any additional pages into the clipboard.
	included := func(x any) bool { return Find(clip, "scenes", Str(Obj(x)["sceneId"])) != nil }
	for _, raw := range List(p.Doc["links"]) {
		link := Copy(Obj(raw))
		points := linkPoints(link)
		n := 0
		for _, point := range points {
			if included(point) {
				n++
			}
		}
		if n == 0 {
			continue
		}
		if n < len(points) {
			clip["externalLinks"] = append(List(clip["externalLinks"]), Copy(link))
			trimLink(link, included)
		}
		if len(linkPoints(link)) >= 2 {
			clip["links"] = append(List(clip["links"]), link)
		}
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
	copyRules(p.Doc, clip)
	copyParameters(p, clip)
	discardClipRoutes(clip)
	return clip, nil
}

func linkPoints(link O) []any {
	var points []any
	for _, key := range []string{"from", "to", "members"} {
		if point := Obj(link[key]); point != nil {
			points = append(points, point)
		}
		points = append(points, List(link[key])...)
	}
	return points
}

func trimLink(link O, keep func(any) bool) {
	for _, key := range []string{"from", "to", "members"} {
		if points := List(link[key]); points != nil {
			link[key] = slices.DeleteFunc(points, func(x any) bool { return !keep(x) })
		} else if point := Obj(link[key]); point != nil && !keep(point) {
			delete(link, key)
		}
	}
}

// ResolveClipboardLinks offers each external endpoint for review. Links that
// become singletons are omitted. Ordinary PastePages never imports an
// external endpoint unless the host has explicitly selected it here.
func ResolveClipboardLinks(clip O, keep func(link, scene, object string) bool) {
	for _, raw := range List(clip["externalLinks"]) {
		link := Obj(raw)
		id := Str(link["id"])
		if id == "" {
			continue
		}
		hasInternal := false
		trimLink(link, func(x any) bool {
			point := Obj(x)
			sid := Str(point["sceneId"])
			if Find(clip, "scenes", sid) != nil {
				hasInternal = true
				return true
			}
			return keep(id, sid, Str(point["elementId"]))
		})
		if !hasInternal || len(linkPoints(link)) < 2 {
			continue
		}
		if i := indexOf(List(clip["links"]), "id", id); i >= 0 {
			List(clip["links"])[i] = link
		} else {
			clip["links"] = append(List(clip["links"]), link)
		}
	}
	delete(clip, "externalLinks")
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
	return pasteBatch(d, clip, placement{after: after})
}

// ContinuePages pairs corresponding definitions with their originals in the
// same document. One import map handles forward and backward page references.
func ContinuePages(d, clip O, after string) (string, error) {
	return pasteBatch(d, clip, placement{after: after, continuation: true})
}

func PasteSections(d, clip O, after string) (string, error) {
	return pasteBatch(d, clip, placement{after: after, sections: true})
}

func AppendToSection(d, clip O, section string) (string, error) {
	if Find(d, "sections", section) == nil {
		return "", issue("NOT_FOUND", "/section_id", section)
	}
	return pasteBatch(d, clip, placement{section: section})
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
	return importWithPolicy(d, clip, pages, false)
}
func importWithPolicy(d, clip O, pages, isolate bool) (map[string]map[string]string, error) {
	rename := map[string]map[string]string{}
	kinds := []string{"assets", "references", "datasets", "entities", "components"}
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
			if prev := Find(d, kind, id); isolate || kind == "slides" || kind == "scenes" || kind == "links" || prev != nil && !sameRecord(prev, o, rename) {
				name = Unique(kind)
			}
			if kind == "assets" && !isolate {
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
	remapParameters(clip, rename)
	if pages {
		remapRuleIDs(d, clip, rename)
	}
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

func isolateContinuity(clip O) {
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
}

func continueObjects(d, clip O) error {
	for _, raw := range List(clip["scenes"]) {
		scene := Obj(raw)
		sid := Str(scene["id"])
		source := Find(d, "scenes", sid)
		if source == nil {
			return issue("NOT_FOUND", "/scene_id", sid)
		}
		originals := map[string]O{}
		for _, o := range allObjects(source) {
			originals[Str(o["id"])] = o
		}
		for _, copied := range allObjects(scene) {
			id := Str(copied["id"])
			o := originals[id]
			if o == nil {
				return issue("NOT_FOUND", "/element_id", sid, id)
			}
			copied["continuityId"] = ensureContinuity(o)
		}
	}
	return nil
}

type placement struct {
	after, section                  string
	sections, continuation, isolate bool
}

func pasteBatch(d, clip O, place placement) (string, error) {
	after, section, sections := place.after, place.section, place.sections
	empty := len(List(clip["slides"])) == 0
	if sections && len(List(clip["sections"])) == 0 || !sections && empty || empty != (len(List(clip["scenes"])) == 0) {
		return "", issue("INVALID_COMMAND", "/clipboard")
	}
	clip = Copy(clip)
	if place.continuation {
		if err := continueObjects(d, clip); err != nil {
			return "", err
		}
	} else {
		isolateContinuity(clip)
	}
	rename, err := importWithPolicy(d, clip, true, place.isolate)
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
