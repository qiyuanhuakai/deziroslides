package mcp

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	contract "github.com/qiyuanhuakai/deziroslides/schema"
)

// The schema exposed through tools/list and get_capabilities is built from
// the same command set as the transaction executor. Optional fields use ?.
var arguments = map[string]string{
	"pair_terms":         "scene_id step_id from to ?pairs ?copy ?emphasis ?duration_ms ?at",
	"rebuild_generator":  "scene_id generator_id ?rule ?animate ?freeze",
	"rebuild_algorithm":  "scene_id ?kind ?input ?events ?route ?stops ?language ?alignment",
	"sync_members":       "scene_id members ?anchor_id ?columns ?gap ?row_gap ?remove_ids ?step_id ?stagger_ms",
	"duplicate_instance": "scene_id instance_id ?step_id ?copy_data",
	"derive_route":       "scene_id target_route stops ?source_route ?title ?preserve_source",
	"replace_object":     "scene_id element_id element", "set_parameter": "scene_id instance_id ?parameter_id ?value ?reset ?pinned",
	"detach_instance": "scene_id instance_id", "upgrade_instances": "scene_id component_id instance_ids ?mapping",
	"split_entity": "scene_id occurrence_id new_entity_id ?name", "set_brief": "brief", "set_outline": "outline",
	"replace_asset":       "id replacement ?scene_id ?element_id ?only_instance",
	"replace_text":        "find replacement ?match_case ?whole_word ?notes ?titles ?shared ?scene_id",
	"replace_font":        "family replacement",
	"edit_text_range":     "element_id ?field start end expected ?replacement ?format",
	"edit_part":           "element_id part ?row_id ?column_id ?patch ?unset ?expected ?label",
	"detach_references":   "element_id",
	"create_base_element": "element", "delete_base_element": "element_id", "update_base_element": "element_id patch",
	"insert_step": "step after_step_id", "delete_step": "step_id", "reorder_steps": "step_ids", "update_step_meta": "step_id patch",
	"insert_op": "step_id after_op_id op", "update_op": "step_id op_id patch", "delete_op": "step_id op_id",
	"set_motion":      "steps ?replace",
	"edit_timeline":   "step_id operation ?action_id ?op_id ?action ?patch ?unset ?index ?to_step_id ?new_step_id ?at_ms ?hold_ms ?title ?confirm ?rebind ?key_time ?expected",
	"edit_grid":       "dataset_id element_id edits ?mode ?new_dataset_id ?step_id ?op_id",
	"set_camera":      "target ?patch ?op ?after_op_id ?step_id",
	"assign_plane":    "element_ids ?plane_id",
	"insert_slide":    "slide ?scene ?section_id ?after_slide_id ?language",
	"duplicate_slide": "slide_id ?new_slide_id ?new_scene_id ?continuity ?section_id ?after_slide_id",
	"update_slide":    "slide_id patch ?unset", "delete_slide": "slide_id", "move_slide": "slide_id ?section_id ?after_slide_id",
	"insert_section": "section ?after_section_id", "move_section": "section_id ?after_section_id",
	"update_section": "section_id patch ?unset", "delete_section": "section_id ?delete_slides",
	"set_meta": "patch ?unset", "resize": "width height mode", "apply_layout": "layout_id slide_id ?language", "set_scene": "patch ?unset",
	"upsert_record": "collection record", "delete_record": "collection id",
	"upsert_scene_item": "collection record", "delete_scene_item": "collection id",
	"update_content": "element_id patch ?unset ?step_id ?at_ms ?time_target ?scope", "reorder_elements": "element_ids", "reset_style": "element_id key ?op_id",
}

// CommandCatalog describes the same transactions in MCP and the offline CLI.
// The returned schema is freshly built so a caller can narrow it to one type.
func CommandCatalog() O {
	return O{"command_names": store.CommandNames(), "command_schema": commandSchema(), "schema_version": store.PresentationVersion}
}

// Both the non-mutating preview and the command describe the same input.
// IDs can be omitted in a simple integer list, but are needed to distinguish
// records when more than one correspondence is possible.
func algorithmArgs() O {
	id := O{"type": "string", "pattern": "^[A-Za-z0-9_-]{1,64}$"}
	value := O{"type": "integer", "minimum": -999, "maximum": 999}
	return O{
		"scene_id":  O{"type": "string", "minLength": 1},
		"kind":      O{"enum": []string{"insertion", "bubble", "trace"}},
		"route":     O{"enum": []string{"full", "brief"}},
		"alignment": O{"enum": []string{"move", "compare"}, "description": "For a paired comparison, align by inversions removed or completed comparisons."},
		"language":  O{"enum": []string{"zh", "en"}},
		"input": O{"type": "array", "minItems": 1, "maxItems": 16, "items": O{"oneOf": []O{value,
			{"type": "object", "required": []string{"value"}, "properties": O{"id": id, "value": value}}}}},
		"events": O{"type": "array", "minItems": 1, "maxItems": 512, "items": O{
			"type": "object", "required": []string{"id", "kind", "order"}, "properties": O{
				"id": id, "kind": O{"enum": []string{"compare", "move", "insert", "done"}},
				"a": id, "b": id, "caption": O{"type": "string", "maxLength": 256},
				"order": O{"type": "array", "minItems": 1, "maxItems": 16, "uniqueItems": true, "items": id}}}},
		"stops": O{"type": "array", "maxItems": 512, "uniqueItems": true, "items": id, "description": "Event IDs in order, ending with the final done event."},
	}
}
func commandSchema() O {
	variants := []O{}
	for _, name := range store.CommandNames() {
		props := O{"type": O{"const": name},
			"depends_on": O{"type": "array", "uniqueItems": true, "items": O{"type": "integer", "minimum": 0}},
			"required":   O{"type": "boolean"}, "scene_id": O{"type": "string"}, "slide_id": O{"type": "string"}}
		required := []string{"type"}
		for _, param := range strings.Fields(arguments[name]) {
			k := strings.TrimPrefix(param, "?")
			if k == param {
				required = append(required, k)
			}
			rule := O{"type": "string", "minLength": 1}
			switch k {
			case "duration_ms", "at":
				rule = O{"type": "integer", "minimum": 0, "maximum": 600000}
			case "copy":
				rule = O{"type": "boolean"}
			case "from", "to", "emphasis":
				rule = O{"type": "array", "items": O{"type": "string"}, "uniqueItems": true, "maxItems": 128}
			case "pairs":
				rule = O{"type": "array", "maxItems": 128, "items": O{"type": "object", "required": []string{"kind", "from", "to"}, "properties": O{
					"kind": O{"enum": strings.Fields("match copyTransform merge split fadeOut fade")}, "from": O{"type": "array", "items": O{"type": "string"}}, "to": O{"type": "array", "items": O{"type": "string"}}}}}
			case "replacement":
				if name == "replace_text" || name == "edit_text_range" {
					delete(rule, "minLength")
				}
			case "value":
				rule = O{}
			case "expected":
				rule = O{}
				if name == "edit_text_range" {
					rule = O{"type": "string"}
				} else if name == "edit_part" {
					rule = O{"type": "object"}
				}
			case "label":
				rule = O{"type": []string{"string", "null"}}
			case "key_time":
				rule = O{"type": "number", "minimum": 0, "maximum": 1}
			case "part":
				rule = O{"enum": strings.Fields(store.TableParts + " " + store.ChartParts)}
			case "field":
				rule = O{"enum": strings.Fields("content backContent text label caption source")}
			case "format":
				rule = O{"type": "object", "additionalProperties": false, "properties": O{
					"fontFamily": O{"type": "string", "minLength": 1, "maxLength": 128},
					"fontSize":   O{"type": "number", "exclusiveMinimum": 0, "maximum": 2048}, "fontWeight": O{"type": "integer", "minimum": 100, "maximum": 900},
					"color": O{"type": "string"}, "highlight": O{"type": "string"}, "italic": O{"type": "boolean"},
					"baseline": O{"enum": []string{"super", "sub"}}, "decoration": O{"enum": []string{"none", "underline", "line-through", "underline line-through"}},
				}}
			case "start", "end":
				rule = O{"type": "integer", "minimum": 0, "description": "Unicode code point offset in visible text. Start inclusive, end exclusive."}
			case "rule", "brief", "mapping", "action", "element", "step", "op", "slide", "scene", "section", "patch", "record":
				rule = O{"type": "object"}
			case "operation":
				rule = O{"enum": strings.Fields("insert patch patch_values replace remove move unlock duplicate split join unjoin delete_stop insert_key patch_key remove_key")}
			case "time_target":
				rule = O{"enum": []string{"source", "from-time", "start", "end"}, "description": "With step_id and at_ms, edit the authored source (default), insert a change at this time with scope, or adjust an active interpolation endpoint."}
			case "scope":
				rule = O{"enum": []string{"from-step", "step-only"}}
			case "index", "at_ms", "hold_ms":
				rule = O{"type": "integer", "minimum": 0}
				if k != "index" {
					rule["maximum"] = 600000
				}
			case "confirm":
				rule = O{"type": "boolean"}
			case "title":
				rule = O{"type": "string"}
			case "mode":
				if name == "edit_grid" {
					rule = O{"enum": []string{"local", "shared"}}
				}
			case "edits":
				rule = O{"type": "array", "minItems": 1, "items": O{"type": "object", "required": []string{"kind"}, "properties": O{
					"kind":   O{"enum": strings.Fields("set paste insert_row insert_column delete_row delete_column move_row move_column")},
					"row_id": O{"type": "string"}, "column_id": O{"type": "string"}, "id": O{"type": "string"}, "to_id": O{"type": "string"}, "title": O{"type": "string"},
					"value": O{}, "expected": O{}, "values": O{"type": "array", "items": O{"type": "array"}}, "expand": O{"type": "boolean"}, "before": O{"type": "boolean"},
				}}}
			case "target":
				rule = O{"enum": []string{"base", "step"}}
			case "after_step_id", "after_op_id", "after_slide_id", "after_section_id":
				rule = O{"type": []string{"string", "null"}}
			case "members":
				rule = O{"type": "array", "minItems": 1, "maxItems": 512, "items": O{"type": "object", "required": []string{"id"}, "properties": O{"id": O{"type": "string", "minLength": 1}, "copy_from": O{"type": "string", "minLength": 1}}}}
			case "columns":
				rule = O{"type": "integer", "minimum": 1, "maximum": 512}
			case "gap", "row_gap":
				rule = O{"type": "number", "minimum": 0}
			case "stagger_ms":
				rule = O{"type": "integer", "minimum": 0, "maximum": 1000}
			case "outline", "steps":
				rule = O{"type": "array", "items": O{"type": "object"}}
			case "animate", "freeze", "match_case", "whole_word", "shared", "notes", "titles", "only_instance", "copy_data", "pinned", "reset", "preserve_source", "delete_slides", "continuity", "replace":
				rule = O{"type": "boolean"}
			case "width", "height":
				rule = O{"type": "number", "exclusiveMinimum": 0}
			case "remove_ids", "stops", "instance_ids", "step_ids", "element_ids", "unset":
				rule = O{"type": "array", "uniqueItems": true, "items": O{"type": "string"}}
			case "collection":
				values := "scenes themes masters layouts assets datasets references routes variables links entities components outline"
				if strings.HasSuffix(name, "scene_item") {
					values = "events views stages layers planes variables containers namedViews occurrences relations beats overrides instances controls diagrams simulations composites"
				}
				rule = O{"enum": strings.Fields(values)}
			}
			props[k] = rule
		}
		if name == "rebuild_algorithm" {
			for key, rule := range algorithmArgs() {
				props[key] = rule
			}
		}
		variant := O{"properties": props, "required": required}
		if name == "update_content" {
			// Keep ordinary definition edits intact. Time-addressed edits
			// require a complete cursor and only insertions need a scope.
			variant["oneOf"] = []any{
				O{"not": O{"anyOf": []any{
					O{"required": []string{"step_id"}}, O{"required": []string{"at_ms"}}, O{"required": []string{"time_target"}}, O{"required": []string{"scope"}},
				}}},
				O{"required": []string{"step_id", "at_ms"}, "properties": O{
					"scope": false, "unset": false, "time_target": O{"enum": []string{"source", "start", "end"}},
				}},
				O{"required": []string{"step_id", "at_ms", "time_target", "scope"}, "properties": O{
					"unset": false, "time_target": O{"const": "from-time"},
				}},
			}
		}
		variants = append(variants, variant)
	}
	return O{"type": "object", "oneOf": variants}
}
func (s *Service) capabilities() O {
	return O{"authoring": s.authorCapabilities(), "schema_version": store.PresentationVersion, "command_names": store.CommandNames(), "command_schema": commandSchema(),
		"document_schema": json.RawMessage(contract.Presentation), "motion_schema": json.RawMessage(contract.Motion), "motion_version": 1, "legacy_schema": json.RawMessage(contract.Document),
		"layouts": store.Layouts, "content_features": []string{dzs.Direct, dzs.Sequence, dzs.Parameters, dzs.Diagrams, dzs.Generators, dzs.Simulations, dzs.Composites, dzs.Algorithm, dzs.ShapePath}, "content_types": strings.Fields("shape group text edge markdown image svg code equation table chart figure citation reference"),
		"selectors": strings.Fields("slide_id scene_id view_id step_id step_index stop route"), "export_enabled": s.Export != nil,
		"export": O{"formats": strings.Fields("html pdf png pptx mp4 sequence"), "movie": O{"timing": strings.Fields("animation fixed rehearsal recording"), "fps": []int{30, 60}, "resolution": strings.Fields("720p 1080p 4k"), "quality": strings.Fields("standard high"), "sequence": true, "opts": strings.Fields("from to hold_ms recording_id visits narration laser annotations background transparent"), "microphone": false}, "preflight": true, "detailed": true, "renderer": strings.Fields("auto mygo web"), "pptx": O{
			"modes": strings.Fields("image editable motion"), "default": "image", "text": strings.Fields("editable layout"), "morph": strings.Fields("auto off"), "video": true, "play": strings.Fields("click auto"), "clips": "page.step[]", "native": strings.Fields("text shape connector table path image group none"), "raster": "scene/id[]", "motion_default_states": "all", "report": "pptx.pages"}}}
}
func hasSelector(a O) bool {
	return store.Has(a, "slide_id") || store.Has(a, "scene_id") || store.Has(a, "view_id") || store.Has(a, "stop")
}
func (s *Service) target(r store.Snapshot, a O, out O) (store.Snapshot, error) {
	slide, scene, view := store.Str(a["slide_id"]), store.Str(a["scene_id"]), store.Str(a["view_id"])
	if r.Book == nil {
		if hasSelector(a) {
			return r, invalid("scene_id")
		}
		return r, nil
	}
	if stop := store.Obj(a["stop"]); stop != nil {
		if slide != "" || scene != "" || store.Has(a, "step_index") || store.Has(a, "step_id") {
			return r, invalid("stop")
		}
		route, err := r.Route(store.Str(a["route"]), false)
		if err != nil {
			return r, err
		}
		idx := store.Num(stop["routeIndex"], -1)
		pos := slices.IndexFunc(route.Stops, func(t store.Stop) bool {
			return (idx < 0 || float64(t.Route) == idx) && t.SlideID == store.Str(stop["slideId"]) && t.StepID == store.Str(stop["stepId"])
		})
		if pos < 0 {
			return r, &store.Problem{Code: "OFF_ROUTE", Path: "/stop"}
		}
		z := route.Stops[pos]
		slide = z.SlideID
		a["step_index"] = float64(z.Index)
		out["stop"] = z
	}
	if !hasSelector(a) && s.Active != nil {
		scene = s.Active()
	}
	if slide != "" && scene == "" {
		scene = store.SlideScene(r.Doc, slide)
	}
	if slide == "" && scene == "" && len(r.Book.Pages) == 1 {
		scene = r.Book.Pages[0].SceneID()
	}
	local, err := r.Local(slide, scene)
	if err != nil {
		return r, err
	}
	if view != "" {
		v := store.Find(r.Book.Get("scenes", scene), "views", view)
		if v == nil {
			return r, &store.Problem{Code: "NOT_FOUND", Path: "/view_id", IDs: []string{view}}
		}
		scene = store.Str(v["sceneId"])
		local, err = r.Local("", scene)
		if err != nil {
			return r, err
		}
		out["view_id"] = view
	}
	if page := r.Book.Roots[scene]; page != nil {
		out["slide_id"] = page["id"]
	}
	out["scene_id"] = scene
	r.Plan = local
	return r, nil
}
func (s *Service) targetCommands(r store.Snapshot, a O) ([]any, error) {
	cmds := store.List(a["commands"])
	if !hasSelector(a) {
		return cmds, nil
	}
	dest := O{}
	if _, err := s.target(r, a, dest); err != nil {
		return nil, err
	}
	scoped := make([]any, 0, len(cmds))
	for _, item := range cmds {
		c := store.Copy(store.Obj(item))
		if c == nil {
			return nil, invalid("commands")
		}
		if !store.Has(c, "slide_id") && !store.Has(c, "scene_id") {
			switch c["type"] {
			case "update_slide", "move_slide", "delete_slide", "duplicate_slide", "apply_layout":
				if dest["slide_id"] == nil {
					return nil, invalid("slide_id")
				}
				c["slide_id"] = dest["slide_id"]
			default:
				c["scene_id"] = dest["scene_id"]
			}
		}
		scoped = append(scoped, c)
	}
	return scoped, nil
}
