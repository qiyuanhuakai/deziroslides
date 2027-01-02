package store

import (
	"maps"
	"slices"
	"strings"
)

// The standalone player only needs the interaction declarations. Do not
// transport notes, editing extensions or unused table columns with them.
var runtimeFields = []string{"events", "diagrams", "simulations", "composites", "controls", "views", "bindings", "variables", "layers", "stages", "title", "planes", "spatial", "description", "mode", "initialViewIds", "linked", "arrangement", "namedViews", "sync", "viewLayout"}

func runtimeLayout(scene, info O) {
	if info["viewLayout"] != nil || len(List(scene["views"])) == 0 {
		return
	}
	if scene["mode"] == "focus" {
		info["viewLayout"] = O{"layout": "focus"}
		return
	}
	for _, s := range List(scene["steps"]) {
		for _, v := range List(Obj(s)["motion"]) {
			if Obj(v)["kind"] == "layout" {
				info["viewLayout"] = O{}
				return
			}
		}
	}
}

func publicInfo(v any) any {
	out, _ := pruneAnnotations(v)
	return out
}

// Copy only the branches with editing annotations. The plan can share large
// immutable tables with the editor and with many other objects on the route.
func pruneAnnotations(v any) (any, bool) { return pruneRecord(v, false) }

// Extend the viewer's public projection explicitly when introducing new
// features. Optional editor extensions may contain private session state.
func playbackField(k string) bool {
	if strings.HasPrefix(k, "x-") {
		switch k {
		case "x-timeFields", "x-alt", "x-anchor", "x-appearance", "x-assetId", "x-autoFit", "x-billboard", "x-caption", "x-cells", "x-chartColors", "x-codeLines", "x-constraints", "x-continuityId", "x-crop", "x-data", "x-dataset", "x-datasetId", "x-fit", "x-gridCursor", "x-kind", "x-language", "x-layerId", "x-layout", "x-mask", "x-master", "x-name", "x-number", "x-plane", "x-planeId", "x-role", "x-screenFixed", "x-semanticZoom", "x-slice", "x-source":
			return true
		}
		return false
	}
	switch k {
	case "origins", "prompt", "prompts", "credentials", "credential", "localPath", "localURL", "authorPath", "history", "commentary", "apiKey", "password", "accessToken", "authToken", "rehearsal", "sourcePath", "filePath", "note", "notes", "private", "comment", "comments", "access_token", "api_key", "refreshToken", "connectionString", "token", "secret", "authorization", "authorId", "sessionId":
		return false
	}
	return true
}
func pruneRecord(v any, idMap bool) (any, bool) {
	switch value := v.(type) {
	case O:
		var out O
		for k, x := range value {
			if IsPrivate(Obj(x)) || !idMap && !playbackField(k) {
				if out == nil {
					out = maps.Clone(value)
				}
				delete(out, k)
				continue
			}
			// User-defined IDs can be e.g. "note" or "x-score".
			names := !idMap && Obj(x) != nil && (k == "values" || k == "itemOpacity" || k == "colors" || k == "stages" || k == "cellStyles" || k == "columnStyles" || k == "rowStyles" || k == "seriesStyles" || k == "pointStyles" || k == "partStyles" || k == "labelOverrides")
			if item, changed := pruneRecord(x, names); changed {
				if out == nil {
					out = maps.Clone(value)
				}
				out[k] = item
			}
		}
		if out != nil {
			return out, true
		}
	case []any:
		var out []any
		for i, x := range value {
			remove := IsPrivate(Obj(x))
			next, changed := pruneAnnotations(x)
			if (remove || changed) && out == nil {
				out = slices.Clone(value[:i:i])
			}
			if !remove && out != nil {
				out = append(out, next)
			}
		}
		if out != nil {
			return out, true
		}
	}
	return v, false
}
func (b *Book) fieldAccess(v any, scene, tables O, private bool) error {
	switch value := v.(type) {
	case O:
		for _, k := range []string{"var", "variableId"} {
			if id := Str(value[k]); id != "" && !private {
				if IsPrivate(Find(scene, "variables", id)) || IsPrivate(b.Get("variables", id)) {
					return issue("PRIVATE_VARIABLE", "/variables", id)
				}
			}
		}
		if id := Str(value["datasetId"]); id != "" && Has(value, "rowId") && Has(value, "columnId") {
			table := b.Get("datasets", id)
			rowID, col := Str(value["rowId"]), Str(value["columnId"])
			row := Find(table, "rows", rowID)
			if !private && (IsPrivate(table) || IsPrivate(row) || IsPrivate(Find(table, "columns", col))) {
				return issue("PRIVATE_DATASET", "/datasets", id)
			}
			data := Ensure(tables, id)
			used := Find(data, "rows", rowID)
			if used == nil {
				used = O{"id": rowID}
				data["rows"] = append(List(data["rows"]), used)
			}
			if values := Obj(row["values"]); Has(values, col) {
				Ensure(used, "values")[col] = values[col]
			}
		}
		for _, v := range value {
			if e := b.fieldAccess(v, scene, tables, private); e != nil {
				return e
			}
		}
	case []any:
		for _, v := range value {
			if e := b.fieldAccess(v, scene, tables, private); e != nil {
				return e
			}
		}
	}
	return nil
}
func runtimeLink(link, runtime O) O {
	var members []any
	for _, field := range []string{"from", "to", "members"} {
		list := List(link[field])
		if o := Obj(link[field]); o != nil {
			list = []any{o}
		}
		for _, v := range list {
			point := Obj(v)
			if runtime[Str(point["sceneId"])] != nil && !IsPrivate(point) {
				members = append(members, O{"sceneId": point["sceneId"], "elementId": point["elementId"]})
			}
		}
	}
	if len(members) < 2 {
		return nil
	}
	return O{"id": link["id"], "members": members}
}

// Raw connection strings, refresh history and row metadata are author-only.
func runtimeDataset(data O) O {
	out := O{"id": data["id"]}
	if Has(data, "title") {
		out["title"] = data["title"]
	}
	columns := map[string]bool{}
	for _, raw := range List(data["columns"]) {
		col := Obj(raw)
		visible := O{"id": col["id"], "title": col["title"]}
		if Has(col, "unit") {
			visible["unit"] = col["unit"]
		}
		columns[Str(col["id"])] = true
		out["columns"] = append(List(out["columns"]), visible)
	}
	rows := []any{}
	for _, raw := range List(data["rows"]) {
		row := Obj(raw)
		values := O{}
		for k, v := range Obj(row["values"]) {
			if columns[k] {
				values[k] = v
			}
		}
		rows = append(rows, O{"id": row["id"], "values": values})
	}
	out["rows"] = rows
	return out
}
func usedVariables(runtime O) map[string]bool {
	used := map[string]bool{}
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case O:
			for key, raw := range x {
				if key == "variables" {
					continue
				}
				if key == "var" || key == "variableId" {
					if id := Str(raw); id != "" {
						used[id] = true
					}
				}
				visit(raw)
			}
		case []any:
			for _, raw := range x {
				visit(raw)
			}
		}
	}
	for _, v := range runtime {
		visit(v)
	}
	return used
}
