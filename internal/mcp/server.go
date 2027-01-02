// Package mcp exposes the editor's current document over an opt-in stdio
// transport. Delivery is confined to an explicitly granted directory.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/progress"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"golang.org/x/net/html"
)

type O = store.O
type Service struct {
	Lua           LuaAccess
	author        taskState
	AuthorPolicy  func() store.Task
	Reviews       *store.ReviewCache
	Selection     func() O
	ReviewChanged func()
	CheckLayout   func(context.Context, store.Snapshot, O) (O, error)
	receipts      receipts
	Store         *store.Store
	Files         *Files
	Current       func() int
	Active        func() string
	Edited        func()
	Layout        func(context.Context, O) ([]O, error)
	Preview       func(context.Context, store.Snapshot, int, O) (O, error)
	Export        func(context.Context, store.Snapshot, O) (O, error)
	Release       func(string)
	ReadOnly      func() bool
}

func (s *Service) Server(version string) *server.MCPServer {
	srv := server.NewMCPServer("DeziroSlides", version, server.WithToolCapabilities(false), server.WithRecovery())
	str := O{"type": "string", "minLength": 1}
	list := O{"type": "array", "items": str, "uniqueItems": true}
	descriptions := map[string]string{
		"get_document":           "Read editable content and revision. Private recordings are omitted.",
		"list_recordings":        "List recording IDs and visit durations for explicit export. No stream events or samples.",
		"get_capabilities":       "Read command and file schemas, selectors, layouts, content types and export availability.",
		"export_document":        "Export a revision to a new file inside the operator's --output-dir. Pass a basename with extension.",
		"history":                "Undo or redo one complete transaction against expected_revision.",
		"get_step_definition":    "Return a step's original ops and notes. Supply step_id or step_index (1..N).",
		"get_scene_summary":      "List steps, visible objects, text, projected bounds and layout locks. Defaults to current step.",
		"get_step_state":         "Read immutable P and S states by step_id or step_index (0 is Base).",
		"validate_commands":      "Dry-run an ordered atomic command batch against expected_revision. Layout locks are respected by default.",
		"mutate_scene":           "Commit a validated command batch as one undo record. Use expected_revision from get_document.",
		"preview_generator":      "Build a detached editable candidate from a rule, or preview releasing its bindings. Returns stable ports, computed values, affected edits and a digest.",
		"preview_algorithm":      "Validate an algorithm update in isolation. Returns a candidate digest, a review summary and the stops. Unresolved edits require author review in the editor.",
		"auto_layout_graph":      "Suggest local coordinates for nodes. Does not mutate the document.",
		"wait_for_render_settle": "Render the requested step in an isolated preview. Capture only capture_target, release afterwards.",
		"release_preview":        "Destroy an isolated preview and remove its temporary image. Idempotent.",
	}
	if s.CheckLayout != nil {
		descriptions["validate_layout"] = "Measure visible text, fonts, overflow, page bounds and overlaps in a snapshot. Defaults to all public presentation stops. Check ok and layout.issues."
	}
	maps.Copy(descriptions, fileTools)
	maps.Copy(descriptions, motionTools)
	maps.Copy(descriptions, authorTools)
	for name, desc := range descriptions {
		props := O{}
		required := []string{}
		schema := O{"type": "object", "properties": props, "additionalProperties": false}
		switch name {
		case "preview_generator":
			props["request"] = O{"type": "object", "required": []string{"scene_id", "generator_id"}, "properties": O{"scene_id": O{"type": "string"}, "generator_id": O{"type": "string"}, "rule": O{"type": "object"}, "animate": O{"type": "boolean"}, "freeze": O{"type": "boolean"}}, "additionalProperties": false}
			required = []string{"request"}
		case "preview_algorithm":
			props["request"] = O{"type": "object", "properties": algorithmArgs(), "additionalProperties": false}
			required = []string{"request"}
		case "get_document", "list_recordings":
		case "get_motion_catalog", "get_motion_targets", "preflight_motion", "apply_motion":
			required = motionArgs(name, props)
		case "get_capabilities":
			props["detail"] = O{"enum": []string{"summary", "full"}}
			props["file_protocol"] = str
		case "history":
			props["expected_revision"] = O{"type": "integer", "minimum": 0}
			props["direction"] = O{"enum": []string{"undo", "redo"}}
			required = []string{"expected_revision", "direction"}
		case "validate_layout":
			for _, key := range []string{"width", "height"} {
				props[key] = O{"type": "integer", "minimum": 1, "maximum": 16384}
			}
			props["visual"] = O{"type": "boolean"}
			props["target"] = O{"enum": []string{"auto", "native", "html", "web", "mygo"}}
			props["element_ids"] = O{"type": "array", "items": str}
			props["min_projected_px"] = O{"type": "number", "exclusiveMinimum": 0}
			props["expected_revision"] = O{"type": "integer", "minimum": 0}
			props["min_font_px"] = O{"type": "number", "exclusiveMinimum": 0}
			for _, k := range []string{"pages", "states", "route"} {
				props[k] = str
			}
			for _, k := range []string{"include_hidden", "supplements"} {
				props[k] = O{"type": "boolean"}
			}
		case "export_document":
			props["expected_revision"] = O{"type": "integer", "minimum": 0}
			props["filename"] = str
			props["fps"] = O{"enum": []int{30, 60}}
			props["resolution"] = O{"enum": strings.Fields("720p 1080p 4k")}
			props["quality"] = O{"enum": strings.Fields("standard high")}
			props["timing"] = O{"enum": strings.Fields("animation fixed rehearsal recording")}
			props["hold_ms"] = O{"type": "number", "minimum": 0}
			for _, key := range strings.Fields("from to recording_id visits background") {
				props[key] = str
			}
			for _, key := range strings.Fields("sequence narration laser annotations transparent") {
				props[key] = O{"type": "boolean"}
			}
			props["target"] = O{"enum": []string{"auto", "mygo", "web"}}
			props["pptx_mode"] = O{"enum": []string{"image", "editable", "motion"}}
			props["pptx_views"] = O{"enum": []string{"layout", "sequential"}}
			props["pptx_text"] = O{"enum": []string{"editable", "layout"}}
			props["pptx_morph"] = O{"enum": []string{"auto", "off"}}
			props["pptx_play"] = O{"enum": []string{"click", "auto"}}
			for _, key := range []string{"pptx_native", "pptx_raster", "pptx_clips"} {
				props[key] = list
			}
			for _, key := range []string{"preflight", "detailed", "pptx_video"} {
				props[key] = O{"type": "boolean"}
			}
			props["language"] = O{"enum": []string{"en", "zh"}}
			props["player_theme"] = O{"enum": []string{"flat", "glass", "scifi", "cove", "folio"}}
			props["player_dark"] = O{"type": "boolean", "default": false}
			required = []string{"expected_revision", "filename"}
			for _, k := range []string{"pages", "states", "route", "stage", "scene_id", "named_view"} {
				props[k] = str
			}
			for _, k := range []string{"notes", "include_hidden", "supplements", "folder", "reading", "verify"} {
				props[k] = O{"type": "boolean", "default": false}
			}
			for _, k := range []string{"scale", "width", "height", "position_ms", "progress"} {
				props[k] = O{"type": "number", "minimum": 0}
			}
			props["camera"] = O{"type": "object"}
			props["interactions"] = O{"type": "array", "items": O{"type": "object"}, "maxItems": 512}
			props["mode"] = O{"enum": []string{"single", "pair", "four", "overview", "focus", "row", "summary"}}
			props["view_ids"] = list
		case "mutate_scene", "validate_commands":
			props["expected_revision"] = O{"type": "integer", "minimum": 0}
			props["respect_user_layout"] = O{"type": "boolean", "default": true}
			props["commands"] = O{"type": "array", "minItems": 1, "items": commandSchema()}
			required = []string{"commands", "expected_revision"}
		case "release_preview":
			props["preview_id"] = str
			required = []string{"preview_id"}
		default:
			if authorTools[name] != "" {
				required = authorArgs(name, props)
				break
			}
			if fileTools[name] != "" {
				required = fileArgs(name, props)
				break
			}
			props["step_id"] = str
			props["step_index"] = O{"type": "integer", "minimum": 0}
			if name != "get_scene_summary" {
				schema["oneOf"] = []O{{"required": []string{"step_id"}}, {"required": []string{"step_index"}}, {"required": []string{"stop"}}}
			}
			if name == "auto_layout_graph" {
				props["node_ids"] = list
				props["edge_ids"] = list
				props["algo"] = O{"enum": []string{"dagre", "force"}}
				required = []string{"node_ids", "edge_ids", "algo"}
			}
			if name == "wait_for_render_settle" {
				props["position_ms"] = O{"type": "number", "minimum": 0}
				props["camera"] = O{"type": "object"}
				props["interactions"] = O{"type": "array", "items": O{"type": "object"}}
				props["stage"] = str
				props["named_view"] = str
				props["mode"] = O{"enum": []string{"single", "pair", "four", "overview", "focus", "row", "summary"}}
				props["view_ids"] = list
				props["progress"] = O{"type": "number", "minimum": 0, "maximum": 1}
				props["timeout_ms"] = O{"type": "integer", "minimum": 1, "maximum": 60000, "default": 5000}
			}
		}
		if fileTools[name] == "" && authorTools[name] == "" && (props["step_index"] != nil || props["commands"] != nil) {
			for _, k := range []string{"scene_id", "slide_id", "view_id"} {
				props[k] = str
			}
			if props["step_index"] != nil {
				props["route"] = str
				props["expected_revision"] = O{"type": "integer", "minimum": 0}
				props["stop"] = O{"type": "object", "required": []string{"slideId"}, "properties": O{"slideId": str, "stepId": O{"type": "string"}, "routeIndex": O{"type": "integer", "minimum": 0}}}
			}
		}
		schema["required"] = required
		b, _ := json.Marshal(schema)
		srv.AddTool(mcp.NewToolWithRawSchema(name, desc, b), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if meta := req.Params.Meta; meta != nil && meta.ProgressToken != nil {
				callCtx := ctx
				sent := -1.
				ctx = progress.With(ctx, func(phase string, n, total int) {
					if total <= 0 {
						return
					}
					pct := float64(n) * 100 / float64(total)
					if pct <= sent {
						return
					}
					sent = pct
					_ = srv.SendProgressNotificationToClient(callCtx, mcp.ProgressNotification{Params: mcp.ProgressNotificationParams{ProgressToken: meta.ProgressToken, Progress: pct, Total: 100, Message: phase}})
				})
			}
			out, err := s.Call(ctx, name, req.GetArguments())
			if err != nil {
				var data O
				if p, ok := err.(*store.Problem); ok {
					raw, _ := json.Marshal(p)
					json.Unmarshal(raw, &data)
				} else if detail := scriptError(err); detail != nil {
					data = detail
				} else {
					data = O{"code": err.Error(), "path": ""}
				}
				r := s.Store.Read()
				data["revision"] = r.Revision
				data["message_key"] = "error." + store.Str(data["code"])
				if strings.HasPrefix(store.Str(data["code"]), "DANGLING_") {
					data["repair"] = "Retarget the indicated IDs or remove their references in the same batch."
				}
				if data["code"] == "CONFLICT" {
					if r.Book == nil {
						data["summary"] = summary(r, 0)
					} else {
						data["summary"] = O{"stops": r.Stops, "warnings": r.Book.Warnings}
					}
				}
				describeError(data)
				payload, _ := json.Marshal(data)
				return mcp.NewToolResultError(string(payload)), nil
			}
			return mcp.NewToolResultJSON(out)
		})
	}
	return srv
}
func invalid(field string) error { return &store.Problem{Code: "INVALID_ARGUMENT", Path: "/" + field} }
func (s *Service) call(ctx context.Context, name string, a O, r store.Snapshot) (O, error) {
	if motionTools[name] != "" {
		return s.motionCall(name, a)
	}
	out := O{"revision": r.Revision, "document_id": r.DocumentID()}
	if store.Has(a, "expected_revision") || name == "history" || name == "export_document" {
		v := store.Num(a["expected_revision"], -1)
		if v < 0 || v != float64(uint64(v)) {
			return nil, invalid("expected_revision")
		}
		if uint64(v) != r.Revision {
			return nil, &store.Problem{Code: "CONFLICT", Path: "/expected_revision"}
		}
	}
	a = maps.Clone(a)
	if (name == "get_capabilities" || fileTools[name] != "") && store.Has(a, "file_protocol") && store.Str(a["file_protocol"]) != fileProtocol {
		return nil, invalid("file_protocol")
	}
	if fileTools[name] != "" {
		return s.fileCall(ctx, name, r, a)
	}
	switch name {
	case "get_capabilities":
		if a["detail"] == "summary" {
			out["schema_version"] = store.PresentationVersion
			out["export_enabled"] = s.Export != nil
			out["authoring"] = keys(s.authorCapabilities(), "version tools modes approval preflight_ttl_seconds selection layout isolated_capture")
			out["schemas_available"] = "get_capabilities with detail=full"
		} else if a["detail"] == nil || a["detail"] == "full" {
			maps.Copy(out, s.capabilities())
		} else {
			return nil, invalid("detail")
		}
		s.addPackageInfo(r, out, "")
		out["files"] = s.fileCapabilities()
		return out, nil
	case "validate_layout":
		if s.CheckLayout == nil {
			return nil, invalid("name")
		}
		return s.CheckLayout(ctx, r, a)
	case "export_document":
		if s.Export == nil {
			return nil, &store.Problem{Code: "OUTPUT_NOT_GRANTED", Path: "/filename"}
		}
		result, err := s.Export(ctx, r, a)
		maps.Copy(out, result)
		return out, err
	case "history":
		if s.ReadOnly != nil && s.ReadOnly() {
			return nil, fmt.Errorf("READ_ONLY_VERSION")
		}
		if a["direction"] != "undo" && a["direction"] != "redo" {
			return nil, invalid("direction")
		}
		rev, e := s.Store.HistoryAt(r.Revision, a["direction"] == "redo")
		if e != nil {
			return nil, e
		}
		if rev != r.Revision && s.Edited != nil {
			s.Edited()
		}
		out["revision"] = rev
		return out, nil
	case "list_recordings":
		out["recordings"] = store.RecordingSummaries(r.Doc)
		return out, nil
	case "preview_algorithm", "preview_generator":
		request := store.Obj(a["request"])
		if request == nil {
			return nil, invalid("request")
		}
		preview := store.PreviewAlgorithm
		if name == "preview_generator" {
			preview = store.PreviewGenerator
		} else {
			options := s.options()
			if !s.boundTo(r) || !sceneAllowed(s.author.guard, store.Str(request["scene_id"])) {
				options.Exports = nil
			}
			prepared, err := compose.Algorithm(ctx, r.Doc, request, options, false)
			if err != nil {
				return nil, err
			}
			request = prepared
		}
		_, info, err := preview(r.Plan, request)
		if err != nil {
			return nil, err
		}
		out["candidate"] = info
		return out, nil
	case "get_document":
		if rules := store.GeneratorSummaries(r.Doc); len(rules) > 0 {
			out["generators"] = rules
		}
		if models := store.Algorithms(r.Doc); len(models) > 0 {
			out["algorithms"] = models
		}
		out["document"] = safeDocument(store.WithoutRecordings(r.Doc))
		out["stops"] = r.Stops
		if r.Book != nil {
			out["warnings"] = r.Book.Warnings
			if components := store.ComponentParameters(r.Doc, "", ""); len(components) > 0 {
				out["components"] = components
			}
		}
		return out, nil
	case "release_preview":
		id := store.Str(a["preview_id"])
		if id == "" {
			return nil, invalid("preview_id")
		}
		if s.Release != nil {
			s.Release(id)
		}
		out["released"] = true
		return out, nil
	case "mutate_scene", "validate_commands":
		if s.ReadOnly != nil && s.ReadOnly() {
			return nil, fmt.Errorf("READ_ONLY_VERSION")
		}
		rev := store.Num(a["expected_revision"], -1)
		if rev < 0 || float64(uint64(rev)) != rev {
			return nil, invalid("expected_revision")
		}
		if _, ok := a["respect_user_layout"].(bool); !ok && store.Has(a, "respect_user_layout") {
			return nil, invalid("respect_user_layout")
		}
		cmds, e := s.targetCommands(r, a)
		if e != nil {
			return nil, e
		}
		res, err := s.Store.CommandsFor(uint64(rev), cmds, true, name == "validate_commands", s.author.guard)
		if err != nil {
			return nil, err
		}
		if name == "mutate_scene" && res.Revision != r.Revision && s.Edited != nil {
			s.Edited()
		}
		return O{"applied": res.Applied, "skipped": res.Skipped, "revision": res.Revision, "affected": res.Affected, "warnings": res.Warnings, "preferred": res.Preferred}, nil
	}
	root := r
	var err error
	r, err = s.target(r, a, out)
	if err != nil {
		return nil, err
	}
	i := -1
	switch {
	case store.Has(a, "step_id") && store.Has(a, "step_index"):
		return nil, invalid("step_id")
	case store.Has(a, "step_id"):
		id := store.Str(a["step_id"])
		if id == "" {
			return nil, invalid("step_id")
		}
		i = r.Index(id)
	case store.Has(a, "step_index"):
		v := store.Num(a["step_index"], -1)
		i = int(v)
		if float64(i) != v {
			return nil, invalid("step_index")
		}
	case name == "get_scene_summary":
		i = 0
		if s.Current != nil && !hasSelector(a) {
			i = s.Current()
		}
	default:
		return nil, invalid("step_index")
	}
	if i < 0 || i > len(r.Steps) || i == 0 && name == "get_step_definition" {
		return nil, &store.Problem{Code: "NOT_FOUND", Path: "/step_index", IDs: []string{store.Str(a["step_id"])}}
	}
	step := r.At(i)
	out["step_id"] = nil
	if i > 0 {
		out["step_id"] = r.ID(i)
	}
	switch name {
	case "get_step_definition":
		out["step"] = store.List(r.Doc["steps"])[i-1]
		if root.Book != nil {
			out["step"] = store.List(root.Book.Get("scenes", store.Str(out["scene_id"]))["steps"])[i-1]
		}
	case "get_step_state":
		out["P"] = step.P
		out["S"] = step.S
	case "get_scene_summary":
		maps.Copy(out, summary(r, i))
		out["font_usage"] = r.Plan.FontReport()
		return out, nil
	case "auto_layout_graph":
		if s.Layout == nil {
			return nil, fmt.Errorf("LAYOUT_UNAVAILABLE")
		}
		req, e := LayoutRequest(r, i, a)
		if e != nil {
			return nil, e
		}
		timed, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		result, err := s.Layout(timed, req)
		if err != nil {
			return nil, err
		}
		out["positions"] = result
	case "wait_for_render_settle":
		if len(store.List(a["interactions"])) > 512 {
			return nil, invalid("interactions")
		}
		if s.Preview == nil {
			return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
		}
		ms := store.Num(a["timeout_ms"], 5000)
		if ms <= 0 || ms > 60000 {
			return nil, invalid("timeout_ms")
		}
		timed, cancel := context.WithTimeout(ctx, time.Duration(ms)*time.Millisecond)
		defer cancel()
		if store.Has(a, "position_ms") {
			pos := store.Num(a["position_ms"], -1)
			if pos < 0 || pos > float64(step.Duration) {
				return nil, invalid("position_ms")
			}
		}
		out["font_usage"] = r.Plan.FontReport()
		if root.Book != nil {
			a["scene_id"] = out["scene_id"]
			r = root
		}
		v, err := s.Preview(timed, r, i, a)
		if err != nil {
			return nil, err
		}
		for k, x := range v {
			out[k] = x
		}
	default:
		return nil, invalid("name")
	}
	return out, nil
}
func LayoutRequest(r store.Snapshot, i int, a O) (O, error) {
	algo := store.Str(a["algo"])
	if algo != "dagre" && algo != "force" {
		return nil, invalid("algo")
	}
	if len(store.List(a["node_ids"])) == 0 || store.List(a["edge_ids"]) == nil {
		return nil, invalid("node_ids")
	}
	state := r.At(i).S
	nodes, edges := []O{}, []O{}
	ids := map[string]bool{}
	for _, field := range []string{"node_ids", "edge_ids"} {
		for _, v := range store.List(a[field]) {
			id := store.Str(v)
			o := state.Elements[id]
			if o == nil {
				return nil, &store.Problem{Code: "NOT_FOUND", Path: "/" + field, IDs: []string{id}}
			}
			if ids[id] {
				return nil, invalid(field)
			}
			ids[id] = true
			if field == "node_ids" {
				if o["type"] != "shape" && o["type"] != "text" {
					return nil, invalid(field)
				}
				nodes = append(nodes, o)
			} else {
				if o["type"] != "edge" || !ids[store.Str(o["from"])] || !ids[store.Str(o["to"])] {
					return nil, invalid(field)
				}
				edges = append(edges, o)
			}
		}
	}
	w, h := store.Viewport(r.Doc)
	return O{"nodes": nodes, "edges": edges, "algo": algo, "width": w, "height": h}, nil
}
func plain(s string) string {
	z := html.NewTokenizer(strings.NewReader(s))
	var b strings.Builder
	skip := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return b.String()
		case html.TextToken:
			if !skip {
				b.Write(z.Text())
			}
		case html.StartTagToken:
			n, _ := z.TagName()
			if string(n) == "script" || string(n) == "style" {
				skip = true
			}
			if string(n) == "br" || string(n) == "p" && b.Len() > 0 {
				b.WriteString("\n")
			}
		case html.EndTagToken:
			n, _ := z.TagName()
			if string(n) == "script" || string(n) == "style" {
				skip = false
			}
		}
	}
}
func summary(r store.Snapshot, i int) O {
	s := r.At(i).S
	w, h := store.Viewport(r.Doc)
	steps := []O{}
	for j, v := range store.List(r.Doc["steps"]) {
		step := store.Obj(v)
		steps = append(steps, O{"step_index": j + 1, "step_id": r.ID(j + 1), "title": store.Str(step["title"])})
	}
	objects := []O{}
	for _, id := range s.Order {
		if !s.Shown(id) {
			continue
		}
		o := s.Elements[id]
		text := store.Str(o["content"]) + store.Str(o["text"]) + store.Str(o["label"])
		kind := o["type"]
		if o["x-kind"] != nil {
			kind = o["x-kind"]
		}
		objects = append(objects, O{"id": id, "type": kind, "bounds": s.Bounds(id, w, h), "text": plain(text), "locked_layout": store.Obj(o["meta"])["lockedLayout"] == true, "style_sources": o["x-styleSources"]})
	}
	return O{"revision": r.Revision, "steps": steps, "step_index": i, "elements": objects, "viewport": O{"width": w, "height": h}}
}
