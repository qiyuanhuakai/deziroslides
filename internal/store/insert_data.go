package store

// Item IDs are local to their owning table or figure. Rekeying them by a
// single global string would conflate row "1" in unrelated datasets.
type itemIDs map[string]string

func (ids itemIDs) assign(key string) string {
	if key == "" {
		return ""
	}
	if ids[key] == "" {
		ids[key] = Unique("item")
	}
	return ids[key]
}

func (ids itemIDs) field(o O, k string) {
	if next := ids[Str(o[k])]; next != "" {
		o[k] = next
	}
}

func (ids itemIDs) config(data O) {
	if len(ids) == 0 || data == nil {
		return
	}
	for _, k := range []string{"emphasis", "filter", "hidden"} {
		for i, v := range List(data[k]) {
			if next := ids[Str(v)]; next != "" {
				List(data[k])[i] = next
			}
		}
	}
	for _, k := range []string{"colors", "itemOpacity"} {
		if values := Obj(data[k]); values != nil {
			mapped := O{}
			for key, v := range values {
				if next := ids[key]; next != "" {
					key = next
				}
				mapped[key] = v
			}
			data[k] = mapped
		}
	}
	for _, v := range List(data["items"]) {
		ids.field(Obj(v), "id")
	}
}

func isolateData(clip O) {
	rows := map[string]itemIDs{}
	for _, raw := range List(clip["datasets"]) {
		table := Obj(raw)
		keys := itemIDs{}
		for _, v := range List(table["rows"]) {
			if row := Obj(v); Str(row["id"]) != "" {
				row["id"] = keys.assign(Str(row["id"]))
			}
		}
		rows[Str(table["id"])] = keys
	}
	type owner struct{ scene, element string }
	items := map[owner]itemIDs{}
	for _, raw := range List(clip["scenes"]) {
		scene := Obj(raw)
		sid := Str(scene["id"])
		for _, obj := range allObjects(scene) {
			ids := rows[Str(obj["datasetId"])]
			if obj["type"] == "figure" {
				ids = itemIDs{}
				for _, part := range List(Obj(obj["data"])["items"]) {
					ids.assign(Str(Obj(part)["id"]))
				}
			}
			items[owner{sid, Str(obj["id"])}] = ids
			ids.config(Obj(obj["data"]))
		}
		for _, v := range List(scene["steps"]) {
			for _, raw := range List(Obj(v)["motion"]) {
				cue := Obj(raw)
				if keys := motionIDs(cue, "targets"); len(keys) > 0 {
					ids := items[owner{sid, keys[0]}]
					ids.field(cue, "rowId")
					for _, key := range []string{"itemIds", "dataOrder"} {
						// Column IDs are local schema keys, not reissued row IDs.
						if key == "dataOrder" && cue["kind"] == "columns" {
							continue
						}
						for i, item := range List(cue[key]) {
							if name := ids[Str(item)]; name != "" {
								List(cue[key])[i] = name
							}
						}
					}
				}
			}
			for _, x := range List(Obj(v)["ops"]) {
				op := Obj(x)
				data := Obj(Obj(op["set"])["data"])
				ids := items[owner{sid, Str(op["targetId"])}]
				if keys := rows[Str(Obj(op["set"])["datasetId"])]; keys != nil {
					ids = keys
				}
				if List(data["items"]) != nil && ids != nil {
					for _, part := range List(data["items"]) {
						ids.assign(Str(Obj(part)["id"]))
					}
				}
				ids.config(data)
			}
		}
		refs := itemIDs{}
		for _, v := range List(scene["bindings"]) {
			b := Obj(v)
			if b["property"] != "data" {
				continue
			}
			prior := bindingKey(b)
			ids := items[owner{sid, Str(b["targetId"])}]
			ids.field(b, "rowId")
			refs[prior] = bindingKey(b)
		}
		usedBy(scene, func(o O) {
			refs.field(o, "ref")
			if table := Str(o["datasetId"]); table != "" {
				rows[table].field(o, "rowId")
			}
		})
	}
	// References and linked endpoints may live outside the owning scene.
	usedBy(clip, func(o O) {
		ids := items[owner{Str(o["sceneId"]), Str(o["elementId"])}]
		for _, key := range []string{"itemId", "rowId", "dataKey"} {
			ids.field(o, key)
		}
	})
}
