package store

import (
	"maps"
	"slices"
)

// The standalone player only needs the interaction declarations. Do not
// transport notes, editing extensions or unused table columns with them.
var runtimeFields = []string{"events", "views", "bindings", "variables", "layers", "stages", "title", "planes", "spatial", "description", "mode", "linked", "arrangement", "namedViews", "sync", "viewLayout"}

func runtimeLayout(scene, info O) {
	if info["viewLayout"] != nil || len(List(scene["views"])) == 0 {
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
func pruneAnnotations(v any) (any, bool) {
	switch value := v.(type) {
	case O:
		var out O
		for k, x := range value {
			// These maps have user-defined IDs for keys, not property names.
			if (k == "values" || k == "itemOpacity" || k == "colors") && Obj(x) != nil {
				continue
			}
			if IsPrivate(Obj(x)) {
				if out == nil {
					out = maps.Clone(value)
				}
				delete(out, k)
				continue
			}
			switch k {
			case "note", "notes", "x-note", "x-notes", "private", "x-private", "comment", "comments", "x-comment", "x-comments":
				if out == nil {
					out = maps.Clone(value)
				}
				delete(out, k)
				continue
			}
			if item, changed := pruneAnnotations(x); changed {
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
