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
	return clip, nil
}

// PastePages allocates all new IDs before rewriting references, so links in
// either direction across an imported batch resolve to the imported objects.
func PastePages(d, clip O, after string) (string, error) {
	if len(List(clip["slides"])) == 0 || len(List(clip["scenes"])) == 0 {
		return "", issue("INVALID_COMMAND", "/clipboard")
	}
	clip = Copy(clip)
	rename := map[string]map[string]string{}
	for _, kind := range []string{"slides", "scenes", "assets", "datasets", "themes", "masters", "layouts", "references", "variables"} {
		rename[kind] = map[string]string{}
		for _, x := range List(clip[kind]) {
			o := Obj(x)
			id := Str(o["id"])
			if id == "" || rename[kind][id] != "" {
				return "", issue("INVALID_ID", "/clipboard/"+kind, id)
			}
			name := id
			if prev := Find(d, kind, id); kind == "slides" || kind == "scenes" || prev != nil && !reflect.DeepEqual(prev, o) {
				name = Unique(kind)
			}
			if kind == "assets" {
				for _, v := range List(d[kind]) {
					if Obj(v)["digest"] == o["digest"] {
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
	first := ""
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
		if err := PlacePage(d, id, "", O{"after_slide_id": after}); err != nil {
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
