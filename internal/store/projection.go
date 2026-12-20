package store

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Keep the authoring model intact. Compile resolved styles, layouts, rich
// content and plane groups to the same motion primitives used by 1.0 files.
var extendedFields = strings.Fields("role slotId continuityId planeId layerId name data assetId datasetId referenceId citationIds source language crop mask alt fit caption codeLines semanticZoom billboard anchor layout containerId autoFit locked bindings styleId referenceKey dataKey")

func LowerObject(o O) {
	if o == nil {
		return
	}
	if Has(o, "private") {
		o["x-private"] = o["private"]
		delete(o, "private")
	}
	for _, key := range extendedFields {
		if Has(o, key) {
			o["x-"+key] = o[key]
			delete(o, key)
		}
	}
	switch k := Str(o["type"]); k {
	case "image", "svg", "equation", "code", "chart", "table", "figure", "markdown", "citation", "reference":
		o["x-kind"] = k
		o["type"] = "text"
		if !Has(o, "content") {
			o["content"] = Str(o["x-source"])
		}
	}
	if plane := Str(o["x-planeId"]); plane != "" && Str(o["parentId"]) == "" {
		o["parentId"] = plane
	}
}

func (b *Book) project(doc, scene O, path string) (O, error) {
	sid := Str(scene["id"])
	slide := b.Roots[sid]
	global := Obj(doc["meta"])
	meta := O{}
	for _, k := range []string{"title", "viewport", "fps"} {
		if Has(global, k) {
			meta[k] = global[k]
		}
	}
	themeID := cmp.Or(Str(slide["themeId"]), Str(global["themeId"]))
	masterID := cmp.Or(Str(slide["masterId"]), Str(global["masterId"]))
	theme, master, layout := b.Get("themes", themeID), b.Get("masters", masterID), b.Get("layouts", Str(slide["layoutId"]))
	if key := Str(slide["layoutId"]); key != "" && layout == nil && !slices.Contains(Layouts, key) {
		return nil, issue("DANGLING_LAYOUT", path, key)
	}
	if themeID != "" && theme == nil {
		return nil, issue("DANGLING_THEME", path, themeID)
	}
	// Legacy projects can acquire layout slots without declaring a theme.
	// Only new role-bound elements use the fallback. Existing geometry and
	// explicit styles on the original slide are left untouched.
	roleTheme := theme
	if roleTheme == nil {
		roleTheme = Theme("academic")
	}
	if masterID != "" && master == nil {
		return nil, issue("DANGLING_MASTER", path, masterID)
	}
	bg := ""
	for _, source := range []O{theme, master, layout, slide, scene} {
		if val := Str(source["background"]); val != "" {
			bg = val
		}
	}
	if bg != "" {
		meta["x-background"] = bg
	}
	base := Copy(Obj(scene["base"]))
	if master != nil && slide != nil && slide["hideMaster"] != true {
		decor := b.masterElements(doc, slide, master)
		base["elements"] = append(decor, List(base["elements"])...)
	}
	steps := clone(List(scene["steps"])).([]any)
	flat := O{"schemaVersion": "1.0.0", "meta": meta, "base": base, "steps": steps}
	assets := O{}
	continuity := map[string]string{}
	layers, err := indexCollection(List(scene["layers"]), path+"/layers")
	if err != nil {
		return nil, err
	}
	planes, err := indexCollection(List(scene["planes"]), path+"/planes")
	if err != nil {
		return nil, err
	}
	if len(planes) > 0 {
		var elements []any
		for _, v := range List(scene["planes"]) {
			plane := Obj(v)
			group := O{"type": "group", "id": plane["id"], "x": 0, "y": 0, "x-plane": true, "x-name": Str(plane["title"])}
			for _, k := range []string{"x", "y", "z", "scale", "rotateX", "rotateY", "rotateZ", "pivotX", "pivotY", "parentId", "visible", "opacity"} {
				if Has(plane, k) {
					group[k] = plane[k]
				}
			}
			elements = append(elements, group)
		}
		base["elements"] = append(elements, List(base["elements"])...)
	}
	process := func(o O, where string) error {
		id := Str(o["id"])
		if err := b.resolveReference(sid, o); err != nil {
			return err
		}
		LowerObject(o)
		if o["x-kind"] == "figure" && Has(roleTheme, "spacing") {
			d := Ensure(o, "x-data")
			if !Has(d, "gap") {
				d["gap"] = roleTheme["spacing"]
			}
		}
		if o["x-kind"] == "chart" && Has(roleTheme, "chartColors") {
			o["x-chartColors"] = roleTheme["chartColors"]
		}
		if cid := Str(o["x-continuityId"]); cid != "" {
			if prev := continuity[cid]; prev != "" {
				return issue("DUPLICATE_CONTINUITY", where+"/continuityId", cid, prev, id)
			}
			continuity[cid] = id
		}
		if pid := Str(o["x-planeId"]); pid != "" && planes[pid] == nil {
			return issue("DANGLING_PLANE", where+"/planeId", pid, id)
		}
		if lid := Str(o["x-layerId"]); lid != "" && layers[lid] == nil {
			return issue("DANGLING_LAYER", where+"/layerId", lid, id)
		}
		if asset := Str(o["x-assetId"]); asset != "" {
			a := b.Get("assets", asset)
			if a == nil {
				b.Warnings = append(b.Warnings, Problem{Code: "MISSING_ASSET", Path: where + "/assetId", IDs: []string{sid, id, asset}})
			} else if assets[asset] == nil {
				assets[asset] = PublicAsset(a)
			}
		}
		if o["x-kind"] == "figure" {
			for _, item := range List(Obj(o["x-data"])["items"]) {
				key := Str(Obj(item)["assetId"])
				if a := b.Get("assets", key); a != nil {
					if assets[key] == nil {
						assets[key] = PublicAsset(a)
					}
				} else {
					b.Warnings = append(b.Warnings, Problem{Code: "MISSING_ASSET", Path: where + "/data/items", IDs: []string{sid, id, key}})
				}
			}
		}
		if key := Str(o["x-datasetId"]); key != "" {
			data := b.Get("datasets", key)
			if data == nil {
				return issue("DANGLING_DATASET", where+"/datasetId", id, key)
			}
			o["x-dataset"] = data
		}
		if role := Str(o["x-role"]); role != "" && o["type"] != "group" {
			style, sources := ResolvedStyle(role, o, roleTheme, master, layout, slide)
			if o["type"] == "shape" && !Has(style, "bg") && !Has(style, "fill") && Has(roleTheme, "shapeFill") {
				style["bg"], sources["bg"] = roleTheme["shapeFill"], "theme"
			}
			if (o["type"] == "shape" || o["x-mask"] == "rounded") && !Has(style, "radius") && Has(roleTheme, "radius") {
				style["radius"], sources["radius"] = roleTheme["radius"], "theme"
			}
			if strings.HasPrefix(Str(o["x-slotId"]), "body") && !Has(style, "verticalAlign") {
				style["verticalAlign"], sources["verticalAlign"] = "top", "layout"
			}
			o["style"] = style
			o["x-styleSources"] = sources
		}
		if slices.Contains(List(slide["unplaced"]), any(id)) {
			o["visible"] = false
		}
		return nil
	}
	for i, v := range List(base["elements"]) {
		if err := process(Obj(v), fmt.Sprintf("%s/base/elements/%d", path, i)); err != nil {
			return nil, err
		}
	}
	for i, v := range steps {
		step := Obj(v)
		for _, key := range []string{"advanceMs", "stageId"} {
			if Has(step, key) {
				step["x-"+key] = step[key]
				delete(step, key)
			}
		}
		for j, u := range List(step["ops"]) {
			op := Obj(u)
			if o := Obj(op["element"]); o != nil {
				if err := process(o, fmt.Sprintf("%s/steps/%d/ops/%d/element", path, i, j)); err != nil {
					return nil, err
				}
			}
			if set := Obj(op["set"]); set != nil {
				LowerObject(set)
				if _, ok := set["x-assetId"]; ok || Has(set, "x-datasetId") || Has(set, "x-data") {
					tmp := maps.Clone(set)
					tmp["id"] = op["targetId"]
					tmp["x-kind"] = Definition(flat, Str(op["targetId"]))["x-kind"]
					if err := process(tmp, fmt.Sprintf("%s/steps/%d/ops/%d/set", path, i, j)); err != nil {
						return nil, err
					}
					if Has(tmp, "x-dataset") {
						set["x-dataset"] = tmp["x-dataset"]
					}
				}
			}
		}
	}
	if len(List(slide["unplaced"])) > 0 {
		b.Warnings = append(b.Warnings, Problem{Code: "UNPLACED_CONTENT", Path: path, IDs: []string{sid}})
	}
	for id, a := range b.Collections["assets"] {
		if strings.HasPrefix(Str(a["mediaType"]), "font/") && a["private"] != true {
			assets[id] = PublicAsset(a)
		}
	}
	if len(assets) > 0 {
		meta["x-assets"] = assets
	}
	if len(layers) > 0 {
		meta["x-layers"] = scene["layers"]
	}
	if err := applyContainers(flat, scene, path); err != nil {
		return nil, err
	}
	return flat, nil
}

// A style is a per-property cascade. Its origin is available to the inspector
// and MCP independently of an object's explicit overrides.
func ResolvedStyle(role string, o, theme, master, layout, slide O) (O, O) {
	style := O{}
	sources := O{}
	set := func(key string, src O) {
		maps.Copy(style, src)
		for k := range src {
			sources[k] = key
		}
	}
	for i, source := range []O{theme, master, layout, slide} {
		key := []string{"theme", "master", "layout", "slide"}[i]
		styles := Obj(source["styles"])
		set(key, Obj(styles["*"]))
		set(key, Obj(styles[role]))
	}
	set("object", Obj(o["style"]))
	return style, sources
}

// Flow/grid containers resolve once in authoring coordinates. Animation then
// changes the solved rectangles without triggering layout on every frame.
func applyContainers(d, scene O, path string) error {
	containers := List(scene["containers"])
	index, err := indexCollection(containers, path+"/containers")
	if err != nil {
		return err
	}
	placed := map[string]bool{}
	active := map[string]bool{}
	var layout func(O, string) error
	layout = func(c O, where string) error {
		cid := Str(c["id"])
		if active[cid] {
			return issue("LAYOUT_CYCLE", where, cid)
		}
		active[cid] = true
		defer delete(active, cid)
		ids := List(c["children"])
		pad, gap := Num(c["padding"], 0), Num(c["gap"], 0)
		mode := Str(c["mode"])
		cols := max(1, int(Num(c["columns"], 1)))
		if mode == "row" {
			cols = max(1, len(ids))
		}
		if mode == "column" {
			cols = 1
		}
		w, h := Num(c["w"], 0)-pad*2, Num(c["h"], 0)-pad*2
		if mode == "row" && c["wrap"] == true {
			cols = min(cols, max(1, int((w+gap)/max(1, Num(c["minWidth"], 100)+gap))))
		}
		rows := max(1, (len(ids)+cols-1)/cols)
		cw, ch := (w-gap*float64(cols-1))/float64(cols), (h-gap*float64(rows-1))/float64(rows)
		if cw <= 0 || ch <= 0 || cw < Num(c["minWidth"], 0) || ch < Num(c["minHeight"], 0) {
			return issue("UNSATISFIABLE_LAYOUT", where, cid)
		}
		for i, key := range ids {
			id := Str(key)
			nested := index[id]
			if active[id] {
				return issue("LAYOUT_CYCLE", where, cid, id)
			}
			if placed[id] {
				return issue("LAYOUT_CONFLICT", where, id)
			}
			placed[id] = true
			o := Definition(d, id)
			if nested != nil {
				o = Copy(nested)
			}
			if o == nil {
				return issue("DANGLING_REFERENCE", where, id)
			}
			if Obj(o["meta"])["lockedLayout"] == true || o["x-locked"] == true {
				continue
			}
			if o["type"] == "edge" || o["type"] == "group" {
				return issue("INVALID_LAYOUT_TARGET", where, id)
			}
			row, col := i/cols, i%cols
			opts := Obj(o["x-layout"])
			col = int(Num(opts["column"], float64(col)))
			row = int(Num(opts["row"], float64(row)))
			sx, sy := int(Num(opts["colSpan"], 1)), int(Num(opts["rowSpan"], 1))
			if col < 0 || row < 0 || sx < 1 || sy < 1 || col+sx > cols || row+sy > rows {
				return issue("UNSATISFIABLE_LAYOUT", where, cid, id)
			}
			x, y := Num(c["x"], 0)+pad+float64(col)*(cw+gap), Num(c["y"], 0)+pad+float64(row)*(ch+gap)
			width, height := float64(sx)*(cw+gap)-gap, float64(sy)*(ch+gap)-gap
			fit := func(pos, size float64, k string) (float64, float64) {
				if opts[k] != "fixed" && opts[k] != "fit" {
					return pos, size
				}
				item := Num(o[k], size)
				if opts[k] == "fit" {
					item = min(item, size)
				}
				switch c["align"] {
				case "center":
					pos += (size - item) / 2
				case "end":
					pos += size - item
				}
				return pos, item
			}
			o["x"], o["w"] = fit(x, width, "w")
			o["y"], o["h"] = fit(y, height, "h")
			if nested != nil {
				if err := layout(o, where+"/"+id); err != nil {
					return err
				}
			}
		}
		return nil
	}
	child := map[string]bool{}
	for _, v := range containers {
		for _, id := range List(Obj(v)["children"]) {
			child[Str(id)] = true
		}
	}
	for i, v := range containers {
		if !child[Str(Obj(v)["id"])] {
			if err := layout(Obj(v), path+"/containers/"+strconv.Itoa(i)); err != nil {
				return err
			}
		}
	}
	for id := range index {
		if child[id] && !placed[id] {
			return issue("LAYOUT_CYCLE", path+"/containers", id)
		}
	}
	return nil
}
