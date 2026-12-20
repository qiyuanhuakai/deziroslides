// Package mcp exposes the editor's current document over an opt-in stdio
// transport. There is deliberately no network listener or file-write tool.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"golang.org/x/net/html"
)

type O = store.O
type Service struct {
	Store    *store.Store
	Current  func() int
	Edited   func()
	Layout   func(context.Context, O) ([]O, error)
	Preview  func(context.Context, store.Snapshot, int) (O, error)
	Release  func(string)
	ReadOnly func() bool
}

func (s *Service) Server(version string) *server.MCPServer {
	srv := server.NewMCPServer("DeziroSlides", version, server.WithToolCapabilities(false), server.WithRecovery())
	str := O{"type": "string", "minLength": 1}
	list := O{"type": "array", "items": str, "uniqueItems": true}
	for name, desc := range map[string]string{
		"get_document":           "Read the complete editable document and current revision.",
		"get_step_definition":    "Return a step's original ops and notes. Supply step_id or step_index (1..N).",
		"get_scene_summary":      "List steps, visible objects, text, projected bounds and layout locks. Defaults to current step.",
		"get_step_state":         "Read immutable P and S states by step_id or step_index (0 is Base).",
		"validate_commands":      "Dry-run an ordered atomic command batch against expected_revision. Layout locks are respected by default.",
		"mutate_scene":           "Commit a validated command batch as one undo record. Use expected_revision from get_document.",
		"auto_layout_graph":      "Suggest local coordinates for nodes. Does not mutate the document.",
		"wait_for_render_settle": "Render the requested step in an isolated preview. Capture only capture_target, release afterwards.",
		"release_preview":        "Destroy an isolated preview and remove its temporary image. Idempotent.",
	} {
		props := O{}
		required := []string{}
		schema := O{"type": "object", "properties": props, "additionalProperties": false}
		switch name {
		case "get_document":
		case "mutate_scene", "validate_commands":
			props["expected_revision"] = O{"type": "integer", "minimum": 0}
			props["respect_user_layout"] = O{"type": "boolean", "default": true}
			props["commands"] = O{"type": "array", "minItems": 1, "items": O{"type": "object", "required": []string{"type"}, "properties": O{"type": O{"enum": strings.Fields("create_base_element delete_base_element update_base_element insert_step delete_step reorder_steps update_step_meta insert_op update_op delete_op set_camera")}}}}
			required = []string{"commands", "expected_revision"}
		case "release_preview":
			props["preview_id"] = str
			required = []string{"preview_id"}
		default:
			props["step_id"] = str
			props["step_index"] = O{"type": "integer", "minimum": 0}
			if name != "get_scene_summary" {
				schema["oneOf"] = []O{{"required": []string{"step_id"}}, {"required": []string{"step_index"}}}
			}
			if name == "auto_layout_graph" {
				props["node_ids"] = list
				props["edge_ids"] = list
				props["algo"] = O{"enum": []string{"dagre", "force"}}
				required = []string{"node_ids", "edge_ids", "algo"}
			}
			if name == "wait_for_render_settle" {
				props["timeout_ms"] = O{"type": "integer", "minimum": 1, "maximum": 60000, "default": 5000}
			}
		}
		schema["required"] = required
		b, _ := json.Marshal(schema)
		srv.AddTool(mcp.NewToolWithRawSchema(name, desc, b), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			out, err := s.Call(ctx, name, req.GetArguments())
			if err != nil {
				var data O
				if p, ok := err.(*store.Problem); ok {
					raw, _ := json.Marshal(p)
					json.Unmarshal(raw, &data)
				} else {
					data = O{"code": err.Error(), "path": ""}
				}
				r := s.Store.Read()
				data["revision"] = r.Revision
				if data["code"] == "CONFLICT" {
					data["summary"] = summary(r, 0)
				}
				payload, _ := json.Marshal(data)
				return mcp.NewToolResultError(string(payload)), nil
			}
			return mcp.NewToolResultJSON(out)
		})
	}
	return srv
}
func invalid(field string) error { return &store.Problem{Code: "INVALID_ARGUMENT", Path: "/" + field} }
func (s *Service) Call(ctx context.Context, name string, a O) (O, error) {
	r := s.Store.Read()
	out := O{"revision": r.Revision}
	switch name {
	case "get_document":
		out["document"] = r.Doc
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
		res, err := s.Store.Commands(uint64(rev), store.List(a["commands"]), a["respect_user_layout"] != false, name == "validate_commands")
		if err != nil {
			return nil, err
		}
		if name == "mutate_scene" && res.Revision != r.Revision && s.Edited != nil {
			s.Edited()
		}
		return O{"applied": res.Applied, "skipped": res.Skipped, "revision": res.Revision}, nil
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
		if s.Current != nil {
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
	case "get_step_state":
		out["P"] = step.P
		out["S"] = step.S
	case "get_scene_summary":
		return summary(r, i), nil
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
		if s.Preview == nil {
			return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
		}
		ms := store.Num(a["timeout_ms"], 5000)
		if ms <= 0 || ms > 60000 {
			return nil, invalid("timeout_ms")
		}
		timed, cancel := context.WithTimeout(ctx, time.Duration(ms)*time.Millisecond)
		defer cancel()
		v, err := s.Preview(timed, r, i)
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
		objects = append(objects, O{"id": id, "type": o["type"], "bounds": s.Bounds(id, w, h), "text": plain(text), "locked_layout": store.Obj(o["meta"])["lockedLayout"] == true})
	}
	return O{"revision": r.Revision, "steps": steps, "step_index": i, "elements": objects, "viewport": O{"width": w, "height": h}}
}
