package store

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

type InsertOptions struct {
	SlideID     string `json:"slide_id"`
	SceneID     string `json:"scene_id"`
	Mode        string `json:"mode"`
	TargetTheme bool   `json:"target_theme"`
	Label       string `json:"label"`
}
type InsertResult struct {
	Revision uint64   `json:"revision"`
	SlideID  string   `json:"slide_id,omitempty"`
	SceneID  string   `json:"scene_id,omitempty"`
	IDs      []string `json:"element_ids,omitempty"`
	Review   Review   `json:"review"`
}

// Rebase local identifiers as well as the document collections. Step and
// stage keys are local to the owning timeline, including its view mappings.
func isolateElements(clip O) {
	byScene := map[string]map[string]string{}
	for _, raw := range List(clip["scenes"]) {
		sc := Obj(raw)
		names := map[string]string{}
		for _, o := range allObjects(sc) {
			names[Str(o["id"])] = Unique(Str(o["type"]))
		}
		byScene[Str(sc["id"])] = names
	}
	sub := func(o O, k string, n map[string]string) {
		if id := n[Str(o[k])]; id != "" {
			o[k] = id
		}
	}
	for _, raw := range List(clip["scenes"]) {
		sc := Obj(raw)
		names := byScene[Str(sc["id"])]
		views := map[string]string{}
		for _, v := range List(sc["namedViews"]) {
			o := Obj(v)
			views[Str(o["id"])] = Unique("pose")
			sub(o, "id", views)
		}
		for _, step := range List(sc["steps"]) {
			for _, m := range List(Obj(step)["motion"]) {
				a := Obj(m)
				a["id"] = Unique("cue")
				sub(a, "viewId", views)
				sub(a, "to", names)
				sub(a, "followId", names)
				for i, v := range List(a["to"]) {
					if target := names[Str(v)]; target != "" {
						List(a["to"])[i] = target
					}
				}
				for _, v := range List(a["pairs"]) {
					sub(Obj(v), "from", names)
					sub(Obj(v), "to", names)
				}
			}
		}
		bindings := map[string]string{}
		for _, v := range List(sc["bindings"]) {
			o := Obj(v)
			if o["targetId"] == "camera" && o["property"] == "target" {
				sub(o, "expr", names)
			}
			if to := names[Str(o["targetId"])]; to != "" {
				old := bindingKey(o)
				m := maps.Clone(o)
				m["targetId"] = to
				bindings[old] = bindingKey(m)
			}
		}
		locals := map[string]string{}
		for _, v := range List(sc["variables"]) {
			o := Obj(v)
			id := Str(o["id"])
			locals[id] = Unique("var")
			o["id"] = locals[id]
		}
		for _, o := range allObjects(sc) {
			sub(o, "id", names)
			if o["type"] == "edge" {
				sub(o, "from", names)
				sub(o, "to", names)
			}
		}
		usedBy(sc, func(o O) {
			n := names
			if id := Str(o["sceneId"]); byScene[id] != nil {
				n = byScene[id]
			}
			for _, k := range []string{"targetId", "sourceId", "parentId", "elementId", "x-elementId", "x-targetId"} {
				sub(o, k, n)
			}
			for i, v := range List(o["targets"]) {
				if to := n[Str(v)]; to != "" {
					List(o["targets"])[i] = to
				}
			}
			if o["type"] != "compare" {
				for i, v := range List(o["ids"]) {
					if to := n[Str(v)]; to != "" {
						List(o["ids"])[i] = to
					}
				}
			}
			sub(o, "ref", bindings)
			sub(o, "var", locals)
			sub(o, "variableId", locals)
		})
		remapSemantics(sc, names)
		for _, v := range List(sc["containers"]) {
			for i, child := range List(Obj(v)["children"]) {
				if id := names[Str(child)]; id != "" {
					List(Obj(v)["children"])[i] = id
				}
			}
		}
	}
	for _, v := range List(clip["protections"]) {
		r := Obj(v)
		sub(r, "elementId", byScene[Str(r["sceneId"])])
	}
	for _, raw := range List(clip["slides"]) {
		slide := Obj(raw)
		names := byScene[Str(slide["sceneId"])]
		for _, v := range List(Obj(slide["transition"])["matches"]) {
			m := Obj(v)
			sub(m, "from", byScene[SlideScene(clip, Str(m["slideId"]))])
			sub(m, "to", names)
		}
		for i, el := range List(slide["unplaced"]) {
			if next := names[Str(el)]; next != "" {
				List(slide["unplaced"])[i] = next
			}
		}
	}
	for _, v := range List(clip["links"]) {
		for _, point := range linkPoints(Obj(v)) {
			o := Obj(point)
			sub(o, "elementId", byScene[Str(o["sceneId"])])
		}
	}
}
func materializeStyle(doc O, source *Project) {
	for _, v := range List(doc["scenes"]) {
		sc := Obj(v)
		plan := source.Book.Scenes[Str(sc["id"])]
		if plan == nil {
			continue
		}
		for _, el := range allObjects(sc) {
			def := Definition(plan.Doc, Str(el["id"]))
			if style := Obj(def["style"]); len(style) > 0 {
				el["style"] = Copy(style)
			}
		}
		if bg := Str(Obj(plan.Doc["meta"])["x-background"]); bg != "" {
			sc["background"] = bg
		}
	}
}

func (s *Store) InsertPackage(rev uint64, preview bool, source *Project, opt InsertOptions) (InsertResult, error) {
	return s.insertPackage(rev, preview, source, opt, "human")
}
func (s *Store) AgentInsert(rev uint64, preview bool, source *Project, opt InsertOptions) (InsertResult, error) {
	return s.insertPackage(rev, preview, source, opt, "ai")
}
func (s *Store) insertPackage(rev uint64, preview bool, source *Project, opt InsertOptions, actor string) (InsertResult, error) {
	out := InsertResult{}
	if source == nil || source.Book == nil || source.Origin.Kind() != dzs.Scene || len(source.Book.Pages) != 1 || source.Origin.ReadOnly {
		return out, issue("KIND_MISMATCH", "/kind", dzs.Scene)
	}
	current, err := s.changeAs(rev, preview, actor, func(d O, p *Plan) error {
		if p.Book == nil {
			return issue("INVALID_SCHEMA", "/slides")
		}
		review := ReviewImport(p, source)
		out.Review = review
		if opt.SlideID == "" {
			opt.SlideID = p.Book.Pages[0].ID()
		}
		page, ok := p.Book.Page(opt.SlideID)
		if !ok {
			return issue("NOT_FOUND", "/slide_id", opt.SlideID)
		}
		sid := cmp.Or(opt.SceneID, page.SceneID())
		target := Find(d, "scenes", sid)
		if target == nil {
			return issue("NOT_FOUND", "/scene_id", sid)
		}
		src := source.Book.Pages[0]
		mode := opt.Mode
		if mode == "" {
			mode = "page"
			if review.Entry["mode"] == "component" && !review.RequiresTimeline {
				mode = "component"
			}
		}
		if !slices.Contains([]string{"page", "child", "component"}, mode) {
			return issue("INVALID_COMMAND", "/mode", mode)
		}
		if mode == "component" && (review.RequiresTimeline || review.Entry["mode"] != "component") {
			return issue("INDEPENDENT_TIMELINE", "/mode", mode)
		}
		if !preview {
			if e := ValidateMedia(source.Doc); e != nil {
				return e
			}
		}
		clip := Copy(source.Doc)
		isolateData(clip)
		if opt.TargetTheme {
			delete(clip, "themes")
			for _, k := range []string{"slides", "masters", "layouts", "scenes"} {
				for _, v := range List(clip[k]) {
					delete(Obj(v), "themeId")
				}
			}
			if id := cmp.Or(Str(page.Slide["themeId"]), Str(Obj(d["meta"])["themeId"])); id != "" {
				Find(clip, "slides", src.ID())["themeId"] = id
			}
		} else if mode != "page" {
			materializeStyle(clip, source)
		}
		w, h := Viewport(d)
		sw, sh := Viewport(clip)
		if mode == "component" {
			isolateContinuity(clip)
			scale := min(1., review.Scale)
			out.Review.Scale = scale
			if scale != 1 {
				if err := Resize(clip, sw*scale, sh*scale, "fit"); err != nil {
					return err
				}
			}
			if _, e := importWithPolicy(d, clip, false, true); e != nil {
				return e
			}
			sc := Find(clip, "scenes", src.SceneID())
			anchor := Obj(review.Entry["anchor"])
			x := w/2 - Num(anchor["x"], sw/2)*scale
			y := h/2 - Num(anchor["y"], sh/2)*scale
			var items []O
			for _, el := range allObjects(sc) {
				if el["type"] != "edge" && Str(el["parentId"]) == "" {
					el["x"] = Num(el["x"], 0) + x - 24
					el["y"] = Num(el["y"], 0) + y - 24
				}
				delete(el, "slotId")
				items = append(items, el)
			}
			if len(items) == 0 {
				return issue("NO_VISIBLE_SELECTION", "/elements")
			}
			ed := Edit{Doc: target, Scope: "global"}
			var e error
			names := map[string]string{}
			out.IDs, e = ed.pasteMapped(items, src.SceneID(), sid, true, names)
			if e == nil {
				pasteSemantics(d, clip, target, sc, names)
			}
			out.SceneID = sid
			out.SlideID = page.ID()
			return e
		}
		if w != sw || h != sh {
			if err := Resize(clip, w, h, "fit"); err != nil {
				return err
			}
		}
		isolateElements(clip)
		if mode == "page" {
			id, e := pasteBatch(d, clip, placement{after: page.ID(), isolate: true})
			if e != nil {
				return e
			}
			out.SlideID = id
			out.SceneID = SlideScene(d, id)
			return nil
		}
		// Child scenes have no wrapper slide. A jump to the wrapper would
		// otherwise silently become a jump to the current document.
		for _, raw := range List(clip["scenes"]) {
			for _, evt := range List(Obj(raw)["events"]) {
				for _, v := range List(Obj(evt)["actions"]) {
					if Obj(v)["type"] == "jump" {
						return issue("INDEPENDENT_TIMELINE", "/events", Str(Obj(evt)["id"]))
					}
				}
			}
		}
		isolateContinuity(clip)
		ren, e := importWithPolicy(d, clip, true, true)
		if e != nil {
			return e
		}
		root := ren["scenes"][src.SceneID()]
		entry := Unique("open")
		at := min(5, len(List(target["events"])))
		label := cmp.Or(strings.TrimSpace(opt.Label), Str(src.Slide["title"]), src.SceneID())
		ed := Edit{Doc: target, Scope: "global"}
		ed.Add(O{"id": entry, "type": "text", "content": label, "x": w * .35, "y": h*.4 + float64(at)*h*.06, "w": w * .30, "h": h * .10, "style": O{"fontSize": max(10, h*.036), "align": "center", "verticalAlign": "middle", "bg": "#335ecb", "color": "#ffffff", "radius": 10}})
		target["events"] = append(List(target["events"]), O{"id": Unique("open"), "on": O{"type": "activate", "elementId": entry}, "actions": []any{O{"type": "openScene", "sceneId": root}}})
		out.SlideID = page.ID()
		out.SceneID = sid
		out.IDs = []string{entry}
		return nil
	}, func(prev, next *Plan) error {
		if actor == "ai" {
			if err := enforceFields(prev, next, Differences(prev.Doc, next.Doc), Task{}, nil); err != nil {
				return err
			}
		}
		return ValidateReferences(next)
	})
	out.Revision = current
	if err != nil || preview {
		out.SlideID = ""
		out.SceneID = ""
		out.IDs = nil
	}
	return out, err
}
