package store

// The standalone player only needs the interaction declarations. Do not
// transport notes, editing extensions or unused table columns with them.
var runtimeFields = []string{"events", "views", "bindings", "variables", "layers", "stages", "title", "planes", "spatial", "description", "mode", "linked", "arrangement"}

func publicInfo(v any) any {
	switch value := v.(type) {
	case O:
		out := O{}
		for k, x := range value {
			if k != "note" && k != "notes" && k != "private" && k != "x-private" {
				out[k] = publicInfo(x)
			}
		}
		return out
	case []any:
		out := []any{}
		for _, x := range value {
			if Obj(x)["private"] != true && Obj(x)["x-private"] != true {
				out = append(out, publicInfo(x))
			}
		}
		return out
	}
	return v
}
func (b *Book) fieldAccess(v any, scene, tables O, private bool) error {
	switch value := v.(type) {
	case O:
		for _, k := range []string{"var", "variableId"} {
			if id := Str(value[k]); id != "" && !private {
				if Find(scene, "variables", id)["private"] == true || b.Get("variables", id)["private"] == true {
					return issue("PRIVATE_VARIABLE", "/variables", id)
				}
			}
		}
		if id := Str(value["datasetId"]); id != "" && Has(value, "rowId") && Has(value, "columnId") {
			table := b.Get("datasets", id)
			rowID, col := Str(value["rowId"]), Str(value["columnId"])
			row := Find(table, "rows", rowID)
			if !private && (table["private"] == true || row["private"] == true || Find(table, "columns", col)["private"] == true) {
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
			if runtime[Str(point["sceneId"])] != nil && point["private"] != true {
				members = append(members, O{"sceneId": point["sceneId"], "elementId": point["elementId"]})
			}
		}
	}
	if len(members) < 2 {
		return nil
	}
	return O{"id": link["id"], "members": members}
}
