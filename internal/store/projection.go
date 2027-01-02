package store

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/marks"
)

// Keep the authoring model intact. Compile resolved styles, layouts, rich
// content and plane groups to the same motion primitives used by 1.0 files.
var extendedFields = strings.Fields("lockAspect appearance motionStyle role slotId continuityId planeId layerId name data assetId datasetId referenceId citationIds source language crop mask alt fit caption codeLines semanticZoom billboard screenFixed anchor slice layout containerId autoFit locked bindings styleId referenceKey dataKey")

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

// Projection only writes into elements and patches that need lowering.
// Common numeric updates, their timing and their easing stay immutable.
// Keep a private slice: semantic overrides can append operations.
func projectOps(raw any) any {
	src, ok := raw.([]any)
	if !ok {
		return clone(raw)
	}
	out := slices.Clone(src)
	for i, v := range src {
		o := Obj(v)
		if o["action"] == "update" && o["element"] == nil && basicPatch(Obj(o["set"])) {
			continue
		}
		out[i] = clone(v)
	}
	return out
}

func basicPatch(p O) bool {
	for k := range p {
		switch k {
		case "x", "y", "z", "w", "h", "opacity", "rotateZ", "scale", "content":
		default:
			return false
		}
	}
	return true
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
	if IsPrivate(theme) || IsPrivate(master) || IsPrivate(layout) {
		meta["x-private"] = true
	}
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
	defaultFont := Str(global["x-defaultFont"])
	if roleTheme == nil {
		roleTheme = Theme("academic")
		Obj(Obj(roleTheme["styles"])["*"])["fontFamily"] = cmp.Or(defaultFont, "Segoe UI")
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
	// Lowering mutates the element maps but never their immutable geometry.
	// Preserve the same vertex buffer in the editable and projected scenes.
	base := copyObject(Obj(scene["base"]), true)
	if master != nil && slide != nil && slide["hideMaster"] != true {
		decor := b.masterElements(doc, slide, master)
		base["elements"] = append(decor, List(base["elements"])...)
	}
	if style := motionCascade(global, slide, scene); len(style) > 0 {
		meta["x-motionStyle"] = style
	}
	if len(List(scene["namedViews"])) > 0 {
		meta["x-namedViews"] = scene["namedViews"]
	}
	// Resolve and lower ops in private maps. Motion tracks are read-only:
	// a compiled spec overlays its own defaults. Share the immutable motion
	// paths instead of duplicating every coordinate in the projection.
	authored := List(scene["steps"])
	steps := make([]any, len(authored))
	for i, raw := range authored {
		step := maps.Clone(Obj(raw))
		step["ops"] = projectOps(step["ops"])
		steps[i] = step
	}
	flat := O{"schemaVersion": "1.0.0", "meta": meta, "base": base, "steps": steps}
	if err := b.resolveSemantics(flat, scene, path); err != nil {
		return nil, err
	}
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
			for _, k := range []string{"x", "y", "z", "scale", "rotateX", "rotateY", "rotateZ", "pivotX", "pivotY", "parentId", "visible", "opacity", "meta", "locked", "layerId", "continuityId"} {
				if Has(plane, k) {
					group[k] = plane[k]
				}
			}
			elements = append(elements, group)
		}
		base["elements"] = append(elements, List(base["elements"])...)
	}
	var replays map[string]*marks.Replay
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
			} else if !strings.HasPrefix(Str(a["mediaType"]), "image/") {
				return issue("UNSUPPORTED_MEDIA", where+"/assetId", sid, id, asset)
			} else if assets[asset] == nil {
				assets[asset] = PublicAsset(a)
			}
		}
		if video := Str(Obj(o["x-data"])["videoAssetId"]); video != "" {
			if a := b.Get("assets", video); a == nil {
				b.Warnings = append(b.Warnings, Problem{Code: "MISSING_ASSET", Path: where + "/data/videoAssetId", IDs: []string{sid, id, video}})
			} else if a["mediaType"] != "video/mp4" || o["x-kind"] != "image" && o["x-kind"] != "svg" {
				return issue("UNSUPPORTED_MEDIA", where+"/data/videoAssetId", sid, id, video)
			} else {
				// Editing and thumbnails need only the poster. Include MP4
				// bytes exactly once when starting a show or packing HTML.
				assets[video] = O{"id": video, "mediaType": "video/mp4"}
			}
		}
		if o["x-kind"] == "figure" {
			for _, item := range List(Obj(o["x-data"])["items"]) {
				key := Str(Obj(item)["assetId"])
				if a := b.Get("assets", key); a != nil {
					if !strings.HasPrefix(Str(a["mediaType"]), "image/") {
						return issue("UNSUPPORTED_MEDIA", where+"/data/items", sid, id, key)
					}
					if assets[key] == nil {
						assets[key] = PublicAsset(a)
					}
				} else {
					b.Warnings = append(b.Warnings, Problem{Code: "MISSING_ASSET", Path: where + "/data/items", IDs: []string{sid, id, key}})
				}
			}
		}
		if cfg := Obj(o["x-data"]); o["x-kind"] == "chart" && (cfg["chartType"] == "marks" || cfg["chartType"] == "matrix") {
			ix, err := marks.Open(cfg)
			if err != nil {
				k := Str(cfg["chartType"])
				return &Problem{Code: "INVALID_" + strings.ToUpper(k), Path: where + "/data/" + k, IDs: []string{sid, id}, Detail: err.Error()}
			}
			if replays == nil {
				replays = map[string]*marks.Replay{}
			}
			replays[id] = ix
			if Has(o, "x-gridCursor") && !ix.Accepts(o["x-gridCursor"]) {
				return issue("INVALID_GRID_CURSOR", where+"/x-gridCursor", sid, id)
			}
			o["x-dataset"] = O{"columns": []any{}, "rows": []any{}}
		} else if key := Str(o["x-datasetId"]); key != "" {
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
		if defaultFont != "" && o["type"] != "group" && Str(Obj(o["style"])["fontFamily"]) == "" {
			Ensure(o, "style")["fontFamily"] = defaultFont
			if sources := Obj(o["x-styleSources"]); sources != nil {
				sources["fontFamily"] = "theme"
			}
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
	// Include the duration in the lowered step so that changing just a
	// stage invalidates the cached step, without touching earlier plans.
	stages := List(scene["stages"])
	namedStages := map[string]O{}
	for _, raw := range stages {
		if stage := Obj(raw); Has(stage, "stepId") {
			namedStages[Str(stage["stepId"])] = stage
		}
	}
	for i, v := range steps {
		step := Obj(v)
		delete(step, "origins")
		stage := namedStages[Str(step["id"])]
		if stage == nil && i+1 < len(stages) && !Has(Obj(stages[i+1]), "stepId") {
			stage = Obj(stages[i+1])
		}
		if ms := Num(stage["durationMs"], 0); ms > 0 {
			step["x-stageDurationMs"] = ms
		}
		for _, key := range []string{"advanceMs", "stageId", "motion", "stopBefore", "joinNext", "minDurationMs", "autoMotion", "enter"} {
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
			if set := Obj(op["set"]); set != nil && !basicPatch(set) {
				LowerObject(set)
				if _, ok := set["x-assetId"]; ok || Has(set, "x-datasetId") || Has(set, "x-data") {
					tmp := maps.Clone(set)
					tmp["id"] = op["targetId"]
					tmp["x-kind"] = Definition(flat, Str(op["targetId"]))["x-kind"]
					if err := process(tmp, fmt.Sprintf("%s/steps/%d/ops/%d/set", path, i, j)); err != nil {
						return nil, err
					}
					if Has(set, "x-data") && Obj(set["x-data"])["chartType"] != "matrix" && Obj(set["x-data"])["chartType"] != "marks" {
						delete(replays, Str(op["targetId"]))
					}
					if Has(tmp, "x-dataset") {
						set["x-dataset"] = tmp["x-dataset"]
					}
				}
				if Has(set, "x-gridCursor") && !replays[Str(op["targetId"])].Accepts(set["x-gridCursor"]) {
					return nil, issue("INVALID_GRID_CURSOR", fmt.Sprintf("%s/steps/%d/ops/%d/set/x-gridCursor", path, i, j), sid, Str(step["id"]), Str(op["targetId"]))
				}
			}
		}
	}
	if len(List(slide["unplaced"])) > 0 {
		b.Warnings = append(b.Warnings, Problem{Code: "UNPLACED_CONTENT", Path: path, IDs: []string{sid}})
	}
	for id, a := range b.Collections["assets"] {
		if strings.HasPrefix(Str(a["mediaType"]), "font/") && !IsPrivate(a) && needsFont(flat, Str(a["family"])) {
			assets[id] = PublicAsset(a)
		}
	}
	if len(assets) > 0 {
		meta["x-assets"] = assets
	}
	if len(layers) > 0 {
		meta["x-layers"] = scene["layers"]
	}
	if Has(scene, "spatial") {
		meta["x-spatial"] = scene["spatial"]
	}
	if err := applyContainers(flat, scene, path); err != nil {
		return nil, err
	}
	if len(List(scene["containers"])) > 0 {
		meta["x-containers"] = scene["containers"]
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
