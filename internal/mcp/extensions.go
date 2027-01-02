package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

// LuaAccess belongs to one host session. All maps are frozen by the host
// before Listen. It is never populated from a tool request or a package.
type LuaAccess struct {
	Document string
	Enabled  bool
	Read     map[string]bool
	Sources  map[string]string
	Exports  map[string]bool
	Manager  *pkgmanager.Manager
	Runner   luahost.Runner
}

func (s *Service) luaAllowed() bool { return s.Lua.Enabled && pkgmanager.Enabled("authoring") }
func (s *Service) catalog() pkgmanager.Manager {
	if s.Lua.Manager != nil {
		return *s.Lua.Manager
	}
	return pkgmanager.User()
}
func (s *Service) boundTo(r store.Snapshot) bool {
	return s.Lua.Document == "" || s.Lua.Document == r.DocumentID()
}
func (s *Service) grantFingerprint() string {
	idx, _ := s.catalog().List()
	return store.Digest([]any{s.Lua.Document, s.luaAllowed(), pkgmanager.Enabled("generator"), s.Lua.Exports, s.Lua.Read, s.Lua.Sources, idx.Revision()})
}
func (s *Service) options() compose.Options {
	opts := compose.Local()
	opts.Manager = s.catalog()
	opts.Exports = s.Lua.Exports
	if s.Lua.Runner != nil {
		opts.Runner = s.Lua.Runner
	}
	return opts
}
func (s *Service) addPackageInfo(r store.Snapshot, out O, scene string) {
	idx, err := s.catalog().List()
	count := 0
	for _, p := range idx.Packages {
		count += len(p.Exports)
	}
	c := O{"revision": idx.Revision(), "installed": len(idx.Packages), "exports": count, "core": core.Capabilities(), "discovery": "search_package_exports", "lookup": "get_package_export", "offline": true}
	if err != nil {
		c["error"] = contract.Code(err)
	}
	out["packages"] = c
	bound := s.boundTo(r)
	allowed := []string{}
	if bound {
		for _, ref := range contract.Sorted(s.Lua.Exports) {
			if s.Lua.Exports[ref] {
				allowed = append(allowed, ref)
			}
		}
	}
	out["lua"] = O{"language": luahost.Language, "runtime": luahost.Runtime, "api": luaauthor.API, "limits": luahost.Limits{}.Effective(), "max_source_bytes": luahost.MaxSource,
		luaauthor.Capability: O{"available": pkgmanager.Enabled("authoring"), "authorized": bound && s.luaAllowed(), "operations": luaauthor.Operations(), "read_source": bound && len(s.Lua.Read) > 0},
		dzsp.GeneratorAPI:    O{"available": pkgmanager.Enabled("generator"), "authorized": allowed},
		"package_commands":   []string{"insert_package_item", "refresh_package_item"},
	}
	if scene == "" && s.Active != nil {
		scene = s.Active()
	}
	if scene == "" && r.Book != nil && len(r.Book.Pages) > 0 {
		scene = r.Book.Pages[0].SceneID()
	}
	if scene != "" {
		out["sources"] = compose.Describe(r.Doc, scene, &idx)
	}
}
func scriptError(err error) O {
	var d *contract.Diagnostic
	if !errors.As(err, &d) {
		return nil
	}
	raw, _ := json.Marshal(d)
	var out O
	_ = json.Unmarshal(raw, &out)
	if d.Hint != "" {
		out["repair"] = d.Hint
	}
	return out
}

// The general document and comparison APIs must not grant source access.
// Copy only the scene envelopes, not potentially large immutable assets.
func safeDocument(doc O) O {
	var result O
	for i, v := range store.List(doc["scenes"]) {
		sc := store.Obj(v)
		if !store.Has(sc, compose.Bindings) {
			continue
		}
		if result == nil {
			result = maps.Clone(doc)
			result["scenes"] = slices.Clone(store.List(doc["scenes"]))
		}
		clean := maps.Clone(sc)
		delete(clean, compose.Bindings)
		store.List(result["scenes"])[i] = clean
	}
	if result != nil {
		return result
	}
	return doc
}
func publicConflicts(items []O) []O {
	out := make([]O, len(items))
	for i, c := range items {
		out[i] = keys(c, "group path deleted")
	}
	return out
}
func sceneAllowed(t store.Task, id string) bool {
	return !store.Has(t.Scope, "scene_ids") || slices.Contains(store.List(t.Scope["scene_ids"]), any(id))
}
func (s *Service) readable(r store.Snapshot, sid, id string) (*compose.Binding, error) {
	if !s.boundTo(r) || !sceneAllowed(s.author.guard, sid) || !s.Lua.Read[sid+"/"+id] {
		return nil, problem("SOURCE_NOT_GRANTED", "binding_id")
	}
	b, err := compose.Read(store.Find(r.Doc, "scenes", sid), id)
	if err != nil {
		return nil, err
	}
	if b.Kind != "lua" {
		return nil, problem("SOURCE_NOT_GRANTED", "binding_id")
	}
	return b, nil
}
func (s *Service) extensionRead(ctx context.Context, r store.Snapshot, name string, a, out O) (O, error) {
	props := O{}
	authorArgs(name, props)
	for k := range a {
		if !store.Has(props, k) {
			return nil, invalid(k)
		}
	}
	m := s.catalog()
	switch name {
	case "preview_lua":
		return s.previewLua(ctx, r, a, out)
	case "get_lua_source":
		id, sid := store.Str(a["binding_id"]), store.Str(a["scene_id"])
		b, err := s.readable(r, sid, id)
		if err != nil {
			return nil, err
		}
		out["source"], out["source_digest"], out["binding_id"] = b.Source, b.Ref(), b.ID
		out["api"], out["runtime"], out["language"] = b.API, b.Runtime, "lua"
	case "search_package_exports":
		matches, err := m.Search(ctx, pkgmanager.Filter{
			Query: store.Str(a["query"]), Kind: store.Str(a["kind"]), Input: store.Str(a["input"]),
			Capability: store.Str(a["capability"]), Versions: a["versions"] == true, Limit: int(store.Num(a["limit"], 20)),
		})
		if err != nil {
			return nil, err
		}
		out["items"] = matches
		if len(matches) == 0 {
			out["next_actions"] = []string{"Use local shapes, charts, tables and motion.", "Ask the author to install a verified package."}
		}
	case "get_package_export":
		d, err := m.Inspect(ctx, store.Str(a["ref"]), a["guide"] == true)
		if err != nil {
			return nil, err
		}
		out["item"] = d
		out["guide_is_untrusted"] = true
	case "inspect_dataset":
		id := store.Str(a["dataset_id"])
		if store.Has(s.author.guard.Scope, "dataset_ids") && !slices.Contains(store.List(s.author.guard.Scope["dataset_ids"]), any(id)) {
			return nil, problem("OUT_OF_SCOPE", "dataset_id")
		}
		sample := int(store.Num(a["sample"], 0))
		if sample < 0 || sample > 5 {
			return nil, invalid("sample")
		}
		tables, err := compose.FromDocument(ctx, r.Doc, []string{id})
		if err != nil {
			return nil, err
		}
		out["dataset"] = tables[id].Summary(sample)
	}
	return out, nil
}

// Never run an editor package through an unrestricted generic mutation.
// Expansion is supported only at the preflight boundary, in one atomic group.
func (s *Service) expandPackages(ctx context.Context, r store.Snapshot, groups []store.ChangeGroup, task store.Task) error {
	for i := range groups {
		ops := groups[i].Operations
		has := false
		for j, raw := range ops {
			cmd := store.Obj(raw)
			kind := store.Str(cmd["type"])
			if kind == "" {
				kind = store.Str(cmd["kind"])
			}
			if kind != "rebuild_algorithm" && !compose.IsPackage(kind) {
				continue
			}
			if len(groups) != 1 {
				return problem("INVALID_GROUP", "groups")
			}
			if !s.boundTo(r) || !sceneAllowed(task, store.Str(cmd["scene_id"])) {
				return problem("OUT_OF_SCOPE", "scene_id")
			}
			if kind == "rebuild_algorithm" {
				if !has {
					ops = slices.Clone(ops)
					has = true
				}
				if cmd["type"] == nil {
					cmd = maps.Clone(cmd)
					cmd["type"] = kind
					delete(cmd, "kind")
				}
				ops[j] = cmd
				continue
			}
			ref := store.Str(cmd["ref"])
			if ref == "" && kind == "refresh_package_item" {
				b, err := compose.Read(store.Find(r.Doc, "scenes", store.Str(cmd["scene_id"])), store.Str(cmd["id"]))
				if err != nil {
					return err
				}
				if b.Kind != "package" || len(b.Packages) != 1 {
					return invalid("ref")
				}
				o := b.Packages[0].Origin
				ref = o.Package.ID + "/" + o.Export
			}
			if _, ok := s.Lua.Exports[ref]; !ok {
				return problem("PACKAGE_NOT_GRANTED", "ref")
			}
			if !has {
				ops = slices.Clone(ops)
				has = true
			}
			cmd = maps.Clone(cmd)
			cmd["type"] = kind
			delete(cmd, "kind")
			ops[j] = cmd
		}
		if !has {
			continue
		}
		// Expansion of each export still checks its own independent grant.
		o := s.options()
		expanded, _, err := compose.Expand(ctx, r, ops, o, false)
		if err != nil {
			return err
		}
		groups[i].Operations = expanded
	}
	return nil
}
func packageOperations(a O) bool {
	for _, raw := range store.List(a["operations"]) {
		item := store.Obj(raw)
		if item["type"] == "rebuild_algorithm" || item["kind"] == "rebuild_algorithm" || compose.IsPackage(store.Str(item["type"])) || compose.IsPackage(store.Str(item["kind"])) {
			return true
		}
	}
	for _, raw := range store.List(a["groups"]) {
		row := store.Obj(raw)
		if packageOperations(O{"operations": row["operations"]}) {
			return true
		}
	}
	return false
}

func replaceLines(b *compose.Binding, o O) (string, error) {
	f, l := store.Num(o["first"], 0), store.Num(o["last"], 0)
	first, last := int(f), int(l)
	if float64(first) != f || float64(last) != l {
		return "", invalid("replace_lines")
	}
	text, ok := o["text"].(string)
	lines := strings.Split(b.Source, "\n")
	if !ok || len(o) != 3 || first < 1 || last < first || last > len(lines) {
		return "", invalid("replace_lines")
	}
	return strings.Join(slices.Replace(lines, first-1, last, text), "\n"), nil
}

// Only the compiler can construct or change a source binding. Ordinary
// commands edit the generated objects and remain eligible for reconciliation.
func reservedBinding(v any) bool {
	switch t := v.(type) {
	case O:
		for k, child := range t {
			if k == compose.Bindings || k == "x-playback" || k == "x-author" || reservedBinding(child) {
				return true
			}
		}
	case []any:
		for _, x := range t {
			if reservedBinding(x) {
				return true
			}
		}
	}
	return false
}
