package store

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

const sceneOps = "create_base_element delete_base_element update_base_element insert_step delete_step reorder_steps update_step_meta insert_op update_op delete_op set_camera"

var localCollections = strings.Fields("events views stages layers planes variables containers namedViews occurrences relations beats overrides instances controls diagrams simulations composites")
var documentOps = strings.Fields("insert_slide update_slide delete_slide duplicate_slide move_slide insert_section update_section delete_section move_section set_meta resize apply_layout set_scene set_motion edit_timeline upsert_record delete_record upsert_scene_item delete_scene_item update_content edit_text_range edit_part reorder_elements reset_style detach_references edit_grid replace_text replace_font replace_asset assign_plane derive_route pair_terms rebuild_algorithm rebuild_generator sync_members replace_object set_parameter duplicate_instance detach_instance upgrade_instances split_entity set_brief set_outline")

func CommandNames() []string { return append(strings.Fields(sceneOps), documentOps...) }

func SlideScene(d O, slide string) string { return Str(Find(d, "slides", slide)["sceneId"]) }
func idsAt(d O, id string) (O, int) {
	for _, v := range List(d["sections"]) {
		s := Obj(v)
		if j := slices.Index(List(s["slideIds"]), any(id)); j >= 0 {
			return s, j
		}
	}
	return nil, -1
}

// after_slide_id absent means append; explicit null means first.
func PlacePage(d O, id string, section string, c O) error {
	parent, old := idsAt(d, id)
	if parent != nil {
		if c["after_slide_id"] == id {
			return nil
		}
		parent["slideIds"] = slices.Delete(List(parent["slideIds"]), old, old+1)
	}
	index := -1
	if after := Str(c["after_slide_id"]); after != "" {
		s, j := idsAt(d, after)
		if s == nil || section != "" && section != s["id"] {
			return issue("NOT_FOUND", "/after_slide_id", after)
		}
		section = Str(s["id"])
		index = j + 1
	} else if Has(c, "after_slide_id") {
		index = 0
	}
	if section == "" {
		section = Str(parent["id"])
	}
	if section == "" && len(List(d["sections"])) > 0 {
		section = Str(Obj(List(d["sections"])[0])["id"])
	}
	s := Find(d, "sections", section)
	if s == nil {
		return issue("NOT_FOUND", "/section_id", section)
	}
	ids := List(s["slideIds"])
	if index < 0 {
		index = len(ids)
	}
	s["slideIds"] = slices.Insert(ids, index, any(id))
	return nil
}

func AddPage(d, slide, scene, c O) error {
	if slide == nil || scene == nil {
		return issue("INVALID_COMMAND", "/slide")
	}
	id, sid := Str(slide["id"]), Str(scene["id"])
	if id == "" || sid == "" {
		return issue("INVALID_ID", "/slide")
	}
	if existing := Str(slide["sceneId"]); existing != "" && sid != existing {
		return issue("DANGLING_SCENE", "/sceneId", existing)
	}
	if Find(d, "slides", id) != nil || Find(d, "scenes", sid) != nil {
		return issue("DUPLICATE_ID", "/slides", id, sid)
	}
	slide["sceneId"] = sid
	d["slides"] = append(List(d["slides"]), slide)
	d["scenes"] = append(List(d["scenes"]), scene)
	return PlacePage(d, id, Str(c["section_id"]), c)
}
func DropPage(d O, id string) error {
	s, j := idsAt(d, id)
	if s == nil {
		return issue("NOT_FOUND", "/slide_id", id)
	}
	s["slideIds"] = slices.Delete(List(s["slideIds"]), j, j+1)
	sid := SlideScene(d, id)
	if err := removeRecord(d, "slides", id); err != nil {
		return err
	}
	if err := removeRecord(d, "scenes", sid); err != nil {
		return err
	}
	for _, v := range List(d["sections"]) {
		if Obj(v)["spaceOverviewId"] == id {
			delete(Obj(v), "spaceOverviewId")
		}
	}
	for _, v := range List(d["routes"]) {
		o := Obj(v)
		delete(Obj(o["stops"]), sid)
		o["slideIds"] = slices.DeleteFunc(List(o["slideIds"]), func(x any) bool { return x == id })
	}
	return nil
}
func removeRecord(o O, key, id string) error {
	a := List(o[key])
	i := indexOf(a, "id", id)
	if i < 0 {
		return issue("NOT_FOUND", "/"+key, id)
	}
	o[key] = slices.Delete(a, i, i+1)
	return nil
}
func putRecord(o O, key string, record O) error {
	id := Str(record["id"])
	if id == "" {
		return issue("INVALID_ID", "/"+key)
	}
	a := List(o[key])
	if i := indexOf(a, "id", id); i >= 0 {
		a[i] = record
	} else {
		a = append(a, record)
	}
	o[key] = a
	return nil
}
func allObjects(scene O) []O {
	var result []O
	for _, v := range List(Obj(scene["base"])["elements"]) {
		result = append(result, Obj(v))
	}
	for _, v := range List(scene["steps"]) {
		for _, op := range List(Obj(v)["ops"]) {
			if elem := Obj(Obj(op)["element"]); elem != nil {
				result = append(result, elem)
			}
		}
	}
	return result
}
func rewriteRefs(x any, slides, scenes map[string]string) {
	switch v := x.(type) {
	case O:
		for k, item := range v {
			switch k {
			case "slideId":
				if next := slides[Str(item)]; next != "" {
					v[k] = next
				}
			case "sceneId":
				if next := scenes[Str(item)]; next != "" {
					v[k] = next
				}
			default:
				rewriteRefs(item, slides, scenes)
			}
		}
	case []any:
		for _, u := range v {
			rewriteRefs(u, slides, scenes)
		}
	}
}
func ensureContinuity(o O) string {
	id := Str(o["continuityId"])
	if id == "" {
		id = Str(o["x-continuityId"])
	}
	if id == "" {
		id = Unique("link")
	}
	o["continuityId"] = id
	return id
}

func DuplicatePage(d O, id, next, sid string, continuity bool, c O) error {
	src := Find(d, "slides", id)
	if src == nil {
		return issue("NOT_FOUND", "/slide_id", id)
	}
	source := Find(d, "scenes", Str(src["sceneId"]))
	if source == nil {
		return issue("DANGLING_SCENE", "/slides", id)
	}
	if continuity {
		for _, o := range allObjects(source) {
			ensureContinuity(o)
		}
	}
	page, scene := Copy(src), Copy(source)
	if !continuity {
		for _, o := range allObjects(scene) {
			delete(o, "continuityId")
			delete(o, "x-continuityId")
		}
	}
	page["id"], scene["id"] = next, sid
	rewriteRefs([]any{page, scene}, map[string]string{id: next}, map[string]string{Str(source["id"]): sid})
	if !Has(c, "after_slide_id") && Str(c["section_id"]) == "" {
		c["after_slide_id"] = id
	}
	if err := AddPage(d, page, scene, c); err != nil {
		return err
	}
	for _, v := range List(d["protections"]) {
		src := Obj(v)
		if src["sceneId"] != source["id"] && src["slideId"] != id {
			continue
		}
		rule := Copy(src)
		rule["id"] = Unique("guard")
		if Has(rule, "sceneId") {
			rule["sceneId"] = sid
		}
		if Has(rule, "slideId") {
			rule["slideId"] = next
		}
		d["protections"] = append(List(d["protections"]), rule)
	}
	return nil
}

func executeBook(d, c O, i int, guards map[string]map[string]bool, r *Result, source *Plan) (bool, error) {
	k := Str(c["type"])
	page, scene, section := Str(c["slide_id"]), Str(c["scene_id"]), Str(c["section_id"])
	bad := func(key string) error { return issue("INVALID_COMMAND", fmt.Sprintf("/commands/%d/%s", i, key), k) }
	patch := Obj(c["patch"])
	unset := func(node O) error {
		for _, raw := range List(c["unset"]) {
			key := Str(raw)
			if key == "" || slices.Contains([]string{"id", "type", "base", "steps", "slideIds", "sceneId", "elements"}, key) {
				return bad("unset")
			}
			delete(node, key)
		}
		return nil
	}
	affect := func(id string) {
		if id != "" && !slices.Contains(r.Affected, id) {
			r.Affected = append(r.Affected, id)
		}
	}
	var err error
	switch k {
	case "pair_terms", "rebuild_algorithm", "rebuild_generator", "edit_text_range", "edit_part", "edit_timeline", "edit_grid", "set_motion", "set_scene", "upsert_scene_item", "delete_scene_item", "assign_plane":
		if scene == "" && page != "" {
			scene = SlideScene(d, page)
		}
		if scene == "" && page == "" && len(List(d["slides"])) == 1 {
			scene = Str(Obj(List(d["slides"])[0])["sceneId"])
		}
		if scene == "" && page == "" {
			return false, issue("AMBIGUOUS_TARGET", "/scene_id")
		}
		if page != "" && scene != SlideScene(d, page) {
			return false, issue("AMBIGUOUS_TARGET", "/scene_id", page, scene)
		}
	}
	switch k {
	case "visual_intent":
		if len(guards) > 0 {
			return false, issue("AUTHOR_ONLY", "/visual")
		}
		err = recordIntent(d, c)
	case "edit_protections":
		if guards != nil && len(guards) > 0 {
			return false, issue("AUTHOR_ONLY", "/protections")
		}
		if List(c["protections"]) == nil {
			return false, issue("INVALID_COMMAND", "/protections")
		}
		d["protections"] = clone(c["protections"])
	case "pair_terms":
		err = pairTerms(Find(d, "scenes", scene), c)
		affect(scene)
	case "rebuild_generator":
		err = applyGenerator(Find(d, "scenes", scene), c)
		affect(scene)
	case "rebuild_algorithm":
		err = applyAlgorithm(d, Find(d, "scenes", scene), c, affect)
		affect(scene)
	case "derive_route":
		err = deriveRoute(d, c)
		affect(Str(c["target_route"]))
	case "sync_members", "replace_object", "duplicate_instance", "set_parameter", "detach_instance", "upgrade_instances", "split_entity", "set_brief", "set_outline":
		if scene == "" {
			scene = SlideScene(d, page)
		}
		err = authorCommand(d, scene, c)
	case "edit_timeline":
		err = editTimeline(d, Find(d, "scenes", scene), c)
		affect(scene)
	case "set_motion":
		err = setMotion(d, Find(d, "scenes", scene), List(c["steps"]), c["replace"] == true)
		affect(scene)
	case "assign_plane":
		plane := Str(c["plane_id"])
		ids := List(c["element_ids"])
		if len(ids) == 0 {
			return false, bad("element_ids")
		}
		if Has(c, "plane_id") && plane == "" {
			return false, bad("plane_id")
		}
		err = assignPlane(d, scene, ids, plane)
		for _, id := range ids {
			affect(Str(id))
		}
		affect(plane)
	case "replace_asset":
		old, target := Str(c["id"]), Str(c["replacement"])
		asset := Find(d, "assets", target)
		if old == "" || target == "" || asset == nil || !strings.HasPrefix(Str(asset["mediaType"]), "image/") {
			return false, bad("replacement")
		}
		if id := Str(c["element_id"]); id != "" {
			if scene == "" {
				scene = SlideScene(d, page)
			}
			if scene == "" || !replaceInstance(Find(d, "scenes", scene), id, old, target) {
				return false, issue("NOT_FOUND", "/element_id", scene, id, old)
			}
			affect(scene)
			affect(id)
		} else {
			if c["only_instance"] == true {
				return false, bad("element_id")
			}
			for _, key := range collections {
				if key == "assets" {
					continue
				}
				for _, v := range List(d[key]) {
					if replaceMedia(v, old, target) {
						affect(Str(Obj(v)["id"]))
					}
				}
			}
			if replaceMedia(d["meta"], old, target) {
				affect("meta")
			}
		}
	case "edit_grid":
		if scene == "" {
			scene = SlideScene(d, page)
		}
		err = editGridCommand(d, c, scene, affect)
	case "replace_text":
		if _, ok := c["replacement"].(string); !ok {
			return false, bad("replacement")
		}
		for _, key := range []string{"match_case", "whole_word", "shared", "notes", "titles"} {
			if Has(c, key) {
				if _, ok := c[key].(bool); !ok {
					return false, bad(key)
				}
			}
		}
		if scene != "" && (Find(d, "scenes", scene) == nil || c["shared"] == true) {
			return false, bad("scene_id")
		}
		opt := SearchQuery{Find: Str(c["find"]), Replacement: Str(c["replacement"]), Scene: scene, Exact: c["match_case"] == true, Word: c["whole_word"] == true, Shared: c["shared"] == true, Notes: c["notes"] == true, Titles: c["titles"] == true}
		var changed SearchResults
		changed, err = searchFields(&Plan{Doc: d}, d, opt, -1, true)
		for _, hit := range changed.Matches {
			if !hit.Locked {
				if hit.Scene != "" {
					affect(hit.Scene)
				} else {
					affect(hit.Source)
				}
			}
		}
	case "replace_font":
		err = replaceFont(d, Str(c["family"]), Str(c["replacement"]))
		for _, item := range List(d["scenes"]) {
			affect(Str(Obj(item)["id"]))
		}
	case "set_meta":
		if len(patch) == 0 && len(List(c["unset"])) == 0 {
			return false, bad("patch")
		}
		deepMerge(Ensure(d, "meta"), patch)
		err = unset(Obj(d["meta"]))
		affect("meta")
	case "insert_slide":
		slide, sc := Obj(c["slide"]), Obj(c["scene"])
		if slide == nil {
			return false, bad("slide")
		}
		page = Str(slide["id"])
		if sc == nil {
			sc = O{"id": cmp.Or(Str(slide["sceneId"]), Unique("scene")), "base": O{"elements": []any{}}, "steps": []any{}}
		}
		err = AddPage(d, slide, sc, c)
		if err == nil && Str(slide["layoutId"]) != "" {
			err = ApplyLayout(d, page, Str(slide["layoutId"]), Str(c["language"]))
		}
	case "duplicate_slide":
		next, sid := cmp.Or(Str(c["new_slide_id"]), Unique("page")), cmp.Or(Str(c["new_scene_id"]), Unique("scene"))
		err = DuplicatePage(d, page, next, sid, c["continuity"] == true, c)
		page = next
	case "delete_slide":
		err = DropPage(d, page)
	case "move_slide":
		if Find(d, "slides", page) == nil {
			return false, issue("NOT_FOUND", "/slide_id", page)
		}
		err = PlacePage(d, page, section, c)
	case "insert_section", "move_section":
		entry := Obj(c["section"])
		a := List(d["sections"])
		if k == "move_section" {
			n := indexOf(a, "id", section)
			if n < 0 {
				return false, issue("NOT_FOUND", "/section_id", section)
			}
			entry = Obj(a[n])
			a = slices.Delete(a, n, n+1)
		}
		if entry == nil {
			return false, bad("section")
		}
		section = Str(entry["id"])
		if !Has(entry, "slideIds") {
			entry["slideIds"] = []any{}
		}
		n := len(a)
		if Has(c, "after_section_id") {
			n = 0
			if after := Str(c["after_section_id"]); after != "" {
				n = indexOf(a, "id", after) + 1
				if n == 0 {
					return false, issue("NOT_FOUND", "/after_section_id", after)
				}
			}
		}
		d["sections"] = slices.Insert(a, n, any(entry))
	case "delete_section":
		s := Find(d, "sections", section)
		if len(List(s["slideIds"])) > 0 {
			if c["delete_slides"] != true {
				return false, issue("SECTION_NOT_EMPTY", "/section_id", section)
			}
			for _, id := range slices.Clone(List(s["slideIds"])) {
				if err := DropPage(d, Str(id)); err != nil {
					return false, err
				}
			}
		}
		for _, v := range List(d["sections"]) {
			if Obj(v)["spaceParentId"] == section {
				delete(Obj(v), "spaceParentId")
			}
		}
		err = removeRecord(d, "sections", section)
	case "update_slide", "update_section", "set_scene":
		which, id := "slides", page
		if k == "update_section" {
			which, id = "sections", section
		}
		if k == "set_scene" {
			which, id = "scenes", scene
		}
		node := Find(d, which, id)
		if node == nil {
			return false, issue("NOT_FOUND", "/"+which, id)
		}
		if (len(patch) == 0 && len(List(c["unset"])) == 0) || Has(patch, "id") {
			return false, bad("patch")
		}
		deepMerge(node, patch)
		err = unset(node)
	case "upsert_record", "delete_record", "upsert_scene_item", "delete_scene_item":
		root, allowed := d, collections[2:]
		if strings.HasSuffix(k, "scene_item") {
			if scene == "" {
				scene = SlideScene(d, page)
			}
			root = Find(d, "scenes", scene)
			if root == nil {
				return false, issue("NOT_FOUND", "/scene_id", scene)
			}
			allowed = localCollections
		}
		key := Str(c["collection"])
		if !slices.Contains(allowed, key) {
			return false, bad("collection")
		}
		if strings.HasPrefix(k, "upsert") {
			if key == "components" {
				old := Find(root, key, Str(Obj(c["record"])["id"]))
				if old != nil && !reflect.DeepEqual(old, c["record"]) {
					return false, issue("NEW_VERSION_REQUIRED", "/components", Str(old["id"]))
				}
			}
			if key == "datasets" {
				next := Obj(c["record"])
				id := Str(next["id"])
				if before := Find(d, key, id); before != nil && !reflect.DeepEqual(before, next) {
					if err := ValidateGridSource(d, before, next); err != nil {
						return false, err
					}
					for _, use := range DatasetUses(d, id) {
						scene := Find(d, "scenes", use.Scene)
						el := Definition(scene, use.Element)
						if el == nil {
							continue
						}
						if err := validateBoundNumbers(el, before, next); err != nil {
							return false, err
						}
						if err := remapGridMembers(scene, el, before, next); err != nil {
							return false, err
						}
					}
				}
			}
			err = putRecord(root, key, Obj(c["record"]))
			affect(Str(Obj(c["record"])["id"]))
		} else {
			err = removeRecord(root, key, Str(c["id"]))
			affect(Str(c["id"]))
		}
	case "apply_layout":
		err = ApplyLayout(d, page, Str(c["layout_id"]), Str(c["language"]))
	case "detach_references":
		if scene == "" {
			scene = SlideScene(d, page)
		}
		if scene == "" {
			return false, issue("AMBIGUOUS_TARGET", "/scene_id")
		}
		err = DetachReferences(d, scene, Str(c["element_id"]))
	case "resize":
		err = Resize(d, Num(c["width"], 0), Num(c["height"], 0), Str(c["mode"]))
	default:
		if scene == "" {
			scene = SlideScene(d, page)
		}
		if scene == "" && len(List(d["slides"])) == 1 {
			scene = Str(Obj(List(d["slides"])[0])["sceneId"])
		}
		guard := guards[scene]
		var timed *Plan
		if k == "update_content" && (Has(c, "at_ms") || Has(c, "time_target") || Has(c, "scope") || Has(c, "step_id")) {
			if page != "" && scene != SlideScene(d, page) {
				return false, issue("AMBIGUOUS_TARGET", "/scene_id", page, scene)
			}
			// A preceding command may have changed an assignment, its
			// timing or the step map. Never consult the old index then.
			if source == nil || i > 0 {
				source, err = recompile(d, source)
				if err != nil {
					return false, err
				}
			}
			timed, err = source.Local("", scene)
			if err != nil {
				return false, err
			}
		}
		applied := true
		err = EditLocal(d, page, scene, func(local O) error {
			switch k {
			case "update_content", "edit_text_range", "edit_part", "reset_style":
				id := Str(c["element_id"])
				node := Definition(local, id)
				if node == nil {
					return issue("NOT_FOUND", "/element_id", id)
				}
				if timed != nil {
					return applyTimedContent(timed, local, node, c, guard[id])
				}
				if k == "edit_text_range" {
					changed, e := editRange(node, c)
					if e != nil {
						return e
					}
					deepMerge(node, localOverride(local, id, changed))
					return nil
				}
				if k == "edit_part" {
					return editPart(local, node, c, Find(d, "datasets", Str(node["datasetId"])))
				}
				if k == "reset_style" {
					key := Str(c["key"])
					if key == "" {
						return bad("key")
					}
					if target := Str(c["op_id"]); target != "" {
						for _, row := range List(local["steps"]) {
							step := Obj(row)
							ops := List(step["ops"])
							j := indexOf(ops, "op_id", target)
							if j < 0 {
								continue
							}
							op := Obj(ops[j])
							set := Obj(op["set"])
							if op["targetId"] != id || !Has(Obj(set["style"]), key) {
								return bad("op_id")
							}
							delete(Obj(set["style"]), key)
							if len(Obj(set["style"])) == 0 {
								delete(set, "style")
							}
							if len(set) == 0 {
								step["ops"] = slices.Delete(ops, j, j+1)
							}
							return nil
						}
						return issue("NOT_FOUND", "/op_id", target)
					}
					delete(Obj(node["style"]), key)
					if len(Obj(node["style"])) == 0 {
						delete(node, "style")
					}
					return nil
				}
				if (len(patch) == 0 && len(List(c["unset"])) == 0) || Has(patch, "id") {
					return bad("patch")
				}
				if Has(patch, "type") && (!contentType(Str(node["type"])) || !contentType(Str(patch["type"]))) {
					return bad("patch/type")
				}
				deepMerge(node, localOverride(local, id, patch))
				return unset(node)
			case "reorder_elements":
				base := Obj(local["base"])
				elements := List(base["elements"])
				order := List(c["element_ids"])
				if len(order) != len(elements) {
					return bad("element_ids")
				}
				sorted := make([]any, 0, len(order))
				for _, id := range order {
					j := indexOf(elements, "id", Str(id))
					if j < 0 {
						return issue("NOT_FOUND", "/element_ids", Str(id))
					}
					sorted = append(sorted, elements[j])
				}
				base["elements"] = sorted
				return nil
			}
			var e error
			applied, e = execute(local, c, i, guard, r)
			return e
		})
		if !applied {
			return false, err
		}
	}
	affect(page)
	affect(scene)
	affect(section)
	affect(Str(c["element_id"]))
	affect(Str(c["step_id"]))
	affect(Str(c["op_id"]))
	for _, key := range []string{"element", "step", "op"} {
		obj := Obj(c[key])
		affect(Str(obj["id"]))
		affect(Str(obj["op_id"]))
		affect(Str(obj["targetId"]))
	}
	return err == nil, err
}
func contentType(kind string) bool {
	return slices.Contains(strings.Fields("text image svg code equation table chart figure citation reference markdown"), kind)
}
