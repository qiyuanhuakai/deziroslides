package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const fileProtocol = "dzs/1.0"
const chunkLimit = 256 << 10

var fileTools = map[string]string{
	"get_document_index":     "Read the ordered slide and scene index without loading media into JSON.",
	"get_slide":              "Get a single authored slide by slide_id. No media bytes are included.",
	"get_scene":              "Get a single authored scene by scene_id, including its original timeline.",
	"list_assets":            "Get ordered logical asset metadata only. Use read_asset_chunk for content.",
	"read_asset_chunk":       "Explicitly read up to 262144 original bytes using a zero-based byte offset. Returns base64.",
	"validate_package":       "Fully verify the current document or an explicitly granted package.",
	"save_as":                "Atomically save as a new file in --output-dir and adopt its path. Existing files are protected.",
	"save_document":          "Save the active working document only if created by save_as in this session.",
	"create_template":        "Review or save a new template in --output-dir. Public examples are optional.",
	"instantiate_template":   "Create a new independent presentation from a granted template in --output-dir. Leaves the editor open.",
	"extract_scene":          "Review or export a page, child scene or object selection as a new scene package.",
	"preflight_insert_scene": "Check dependencies, placement, scale and naming conflicts without changing the editor.",
	"insert_scene":           "Insert a granted scene package in one undoable transaction. Animated scenes keep their own timeline.",
}

// Package IDs are explicit process grants, never paths supplied by a document.
// Only command-line inputs and newly committed outputs enter this registry.
type Files struct {
	root      string
	directory os.FileInfo
	mu        sync.RWMutex
	inputs    map[string]*store.Project
	owned     map[string]string
	Previews  func(context.Context, *store.Plan, dzs.Package) (map[string][]byte, error)
}

func NewFiles(dir string, paths []string) (*Files, error) {
	f := &Files{inputs: map[string]*store.Project{}, owned: map[string]string{}}
	if dir != "" {
		abs, e := filepath.Abs(dir)
		if e != nil {
			return nil, invalid("output_dir")
		}
		info, e := os.Lstat(abs)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, invalid("output_dir")
		}
		f.root = abs
		f.directory = info
	}
	for _, src := range paths {
		id := filepath.Base(src)
		if f.inputs[id] != nil {
			return nil, invalid("package_id")
		}
		pr, e := store.OpenProject(src, true)
		if e != nil {
			return nil, store.FileError(e)
		}
		f.inputs[id] = pr
	}
	return f, nil
}
func (f *Files) get(id string) *store.Project {
	if f == nil {
		return nil
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.inputs[id]
}
func (f *Files) remember(path string, p *store.Project, owned bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if owned {
		f.owned[path] = p.Origin.ID()
	}
	f.inputs[filepath.Base(path)] = p
}
func (f *Files) destination(name string) (string, error) {
	if f == nil || f.root == "" {
		return "", &store.Problem{Code: "OUTPUT_NOT_GRANTED", Path: "/filename"}
	}
	if name == "" || !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:\x00") || strings.TrimSpace(name) != name || dzs.Kind(name) == "" {
		return "", invalid("filename")
	}
	st, e := os.Lstat(f.root)
	if e != nil || !st.IsDir() || !os.SameFile(st, f.directory) {
		return "", &store.Problem{Code: "OUTPUT_NOT_GRANTED", Path: "/filename"}
	}
	return filepath.Join(f.root, name), nil
}

func (s *Service) fileCapabilities() O {
	inputs := []any{}
	if f := s.Files; f != nil {
		f.mu.RLock()
		for _, id := range slices.Sorted(maps.Keys(f.inputs)) {
			p := f.inputs[id]
			inputs = append(inputs, O{"package_id": id, "kind": p.Origin.Kind(), "document_id": p.Origin.ID()})
		}
		f.mu.RUnlock()
	}
	return O{"protocol": fileProtocol, "extensions": []string{".dzs", ".dzst", ".dzss"}, "package_grants": inputs, "tools": slices.Sorted(maps.Keys(fileTools)), "chunk_limit": chunkLimit, "write_enabled": s.Files != nil && s.Files.directory != nil}
}
func fileArgs(name string, props O) []string {
	str := O{"type": "string", "minLength": 1}
	positive := O{"type": "integer", "minimum": 0}
	boolean := O{"type": "boolean"}
	required := []string{}
	props["file_protocol"] = O{"enum": []string{fileProtocol}}
	props["expected_revision"] = positive
	props["package_id"] = str
	switch name {
	case "get_document_index", "list_assets", "validate_package":
	case "get_slide":
		props["slide_id"] = str
		required = append(required, "slide_id")
	case "get_scene":
		props["scene_id"] = str
		required = append(required, "scene_id")
	case "read_asset_chunk":
		props["asset_id"] = str
		props["offset"] = positive
		props["length"] = O{"type": "integer", "minimum": 1, "maximum": chunkLimit}
		required = append(required, "expected_revision", "asset_id", "offset", "length")
	default:
		required = append(required, "expected_revision")
		switch name {
		case "preflight_insert_scene", "insert_scene":
			required = append(required, "package_id")
			props["mode"] = O{"enum": []string{"component", "child", "page"}}
			props["target_theme"] = boolean
			props["label"] = str
			props["scene_id"] = str
			props["slide_id"] = str
		case "save_document":
			delete(props, "package_id")
			props["no_previews"] = boolean
		default:
			props["filename"] = str
			props["no_previews"] = boolean
			if name == "instantiate_template" {
				required = append(required, "package_id")
			} else {
				delete(props, "package_id")
			}
			if name == "create_template" || name == "extract_scene" {
				props["preflight"] = boolean
			} else {
				required = append(required, "filename")
			}
			if name == "create_template" {
				props["examples"] = boolean
				props["language"] = O{"enum": []string{"zh", "en"}}
			}
			if name == "extract_scene" {
				props["slide_id"] = str
				props["scene_id"] = str
				props["step_index"] = positive
				props["element_ids"] = O{"type": "array", "items": str, "uniqueItems": true}
				props["resolve"] = O{"enum": []string{"expand", "detach"}}
				props["rebind"] = O{"type": "object", "additionalProperties": str}
			}
		}
	}
	return required
}

func (s *Service) fileCall(ctx context.Context, name string, r store.Snapshot, a O) (O, error) {
	props := O{}
	for _, key := range fileArgs(name, props) {
		if !store.Has(a, key) {
			return nil, invalid(key)
		}
	}
	for key, value := range a {
		spec := store.Obj(props[key])
		if spec == nil {
			return nil, invalid(key)
		}
		switch spec["type"] {
		case "boolean":
			if _, ok := value.(bool); !ok {
				return nil, invalid(key)
			}
		case "string":
			if store.Str(value) == "" {
				return nil, invalid(key)
			}
		case "integer":
			v := store.Num(value, -1)
			if v < 0 || v != math.Trunc(v) || v > 1<<53-1 {
				return nil, invalid(key)
			}
		case "object":
			if store.Obj(value) == nil {
				return nil, invalid(key)
			}
		}
		if allowed, ok := spec["enum"].([]string); ok && !slices.Contains(allowed, store.Str(value)) {
			return nil, invalid(key)
		}
	}
	var source *store.Project
	if id := store.Str(a["package_id"]); id != "" {
		source = s.Files.get(id)
		if source == nil {
			return nil, &store.Problem{Code: "INPUT_NOT_GRANTED", Path: "/package_id"}
		}
	}
	p := source
	if p == nil {
		p = &store.Project{Plan: r.Plan, Origin: *r.Origin}
	}
	if p.Book == nil {
		return nil, invalid("schemaVersion")
	}
	out := O{"revision": r.Revision}
	switch name {
	case "get_document_index":
		var slides []O
		for _, v := range p.Book.Pages {
			slides = append(slides, O{"slide_id": v.ID(), "scene_id": v.SceneID(), "section_id": v.Section["id"], "title": v.Title(), "hidden": v.Hidden(), "private": !v.Hidden() && !p.PublicPage(v)})
		}
		ids := []string{}
		for _, v := range store.List(p.Doc["scenes"]) {
			ids = append(ids, store.Str(store.Obj(v)["id"]))
		}
		out["slides"] = slides
		out["scene_ids"] = ids
		out["kind"] = p.Origin.Kind()
		out["document_id"] = p.Origin.ID()
		out["entry_point"] = p.Origin.Container.Entry
	case "get_slide", "get_scene":
		k := strings.TrimPrefix(name, "get_")
		id := store.Str(a[k+"_id"])
		v := p.Book.Get(k+"s", id)
		if v == nil {
			return nil, invalid(k + "_id")
		}
		if k == "scene" && store.Has(v, compose.Bindings) {
			v = maps.Clone(v)
			delete(v, compose.Bindings)
		}
		out[k] = v
	case "list_assets":
		list := []O{}
		for _, v := range store.List(p.Doc["assets"]) {
			if store.RecordingMedia(store.Obj(v)) {
				continue
			}
			record := maps.Clone(store.Obj(v))
			delete(record, "data")
			record["byte_length"] = assetSize(store.Obj(v))
			list = append(list, record)
		}
		out["assets"] = list
	case "read_asset_chunk":
		id := store.Str(a["asset_id"])
		rec := p.Book.Get("assets", id)
		if rec == nil || store.RecordingMedia(rec) {
			return nil, invalid("asset_id")
		}
		start := int64(store.Num(a["offset"], 0))
		length := int64(store.Num(a["length"], 0))
		if length <= 0 || length > chunkLimit {
			return nil, invalid("length")
		}
		n := assetSize(rec)
		if start > n {
			return nil, invalid("offset")
		}
		raw, e := assetChunk(ctx, rec, start, min(length, n-start))
		if e != nil {
			return nil, store.FileError(e)
		}
		out["offset"] = start
		out["total"] = n
		out["eof"] = start+int64(len(raw)) == n
		out["encoding"] = "base64"
		out["data"] = base64.StdEncoding.EncodeToString(raw)
	case "validate_package":
		if z := p.Origin.Container.Archive; z != nil {
			if e := z.Verify(); e != nil {
				return nil, store.FileError(e)
			}
		}
		if e := store.ValidateReferences(p.Plan); e != nil {
			return nil, store.FileError(e)
		}
		if e := store.ValidateMedia(p.Doc); e != nil {
			return nil, store.FileError(e)
		}
		out["scope"] = "full"
		out["kind"] = p.Origin.Kind()
		out["valid"] = true
	case "preflight_insert_scene", "insert_scene":
		preview := name == "preflight_insert_scene"
		if !preview && s.ReadOnly != nil && s.ReadOnly() {
			return nil, &store.Problem{Code: "READ_ONLY", Path: "/document"}
		}
		var opt store.InsertOptions
		if !decodeArgs(a, &opt) {
			return nil, invalid("mode")
		}
		if opt.SceneID == "" && opt.SlideID == "" && s.Active != nil {
			opt.SceneID = s.Active()
		}
		if opt.SlideID == "" && opt.SceneID != "" {
			opt.SlideID = store.Str(r.Book.Roots[opt.SceneID]["id"])
		}
		result, e := s.Store.AgentInsert(r.Revision, preview, source, opt)
		if e != nil {
			if preview && result.Review.Kind != "" {
				result.Review.Issues = append(result.Review.Issues, *store.FileError(e))
			} else {
				return nil, store.FileError(e)
			}
		}
		if !preview && s.Edited != nil {
			s.Edited()
		}
		out["revision"] = result.Revision
		out["review"] = result.Review
		out["slide_id"] = result.SlideID
		out["scene_id"] = result.SceneID
		out["element_ids"] = result.IDs
	default:
		if r.Origin.ReadOnly || s.ReadOnly != nil && s.ReadOnly() {
			return nil, &store.Problem{Code: "READ_ONLY", Path: "/document"}
		}
		return s.writePackage(ctx, name, r, source, a)
	}
	return out, nil
}

func decodeArgs(a O, out any) bool {
	buf, e := json.Marshal(a)
	return e == nil && json.Unmarshal(buf, out) == nil
}
func (s *Service) writePackage(ctx context.Context, name string, r store.Snapshot, source *store.Project, a O) (O, error) {
	f := s.Files
	out := O{"revision": r.Revision}
	doc, c := r.Doc, r.Origin.Container
	if c.Kind == "" {
		c = dzs.New(dzs.Presentation)
	}
	var b *store.Bundle
	var err error
	clean := func(e error) (O, error) { return nil, store.FileError(e) }
	switch name {
	case "instantiate_template":
		p, e := source.Instance()
		if e != nil {
			return clean(e)
		}
		doc, c = p.Doc, p.Origin.Container
	case "create_template":
		b, err = store.MakeTemplate(r.Plan, a["examples"] == true, store.Str(a["language"]))
	case "extract_scene":
		var sel store.Selection
		if !decodeArgs(a, &sel) || sel.SceneID != "" && sel.SlideID != "" {
			return nil, invalid("scene_id")
		}
		if sel.SceneID == "" && sel.SlideID == "" && s.Active != nil {
			sel.SceneID = s.Active()
		}
		b, err = store.Extract(r.Plan, sel)
	}
	if err != nil {
		return clean(err)
	}
	if b != nil {
		out["review"] = b.Review
		if a["preflight"] == true {
			return out, nil
		}
		if err = b.Ready(); err != nil {
			return clean(err)
		}
		doc, c = b.Doc, b.File
	}
	file := store.Str(a["filename"])
	if name == "save_document" {
		file = filepath.Base(r.Path)
	}
	path, e := f.destination(file)
	if e != nil {
		return nil, e
	}
	if c.Kind != dzs.Kind(path) {
		return nil, &store.Problem{Code: "KIND_MISMATCH", Path: "/filename"}
	}
	if name == "save_document" {
		f.mu.RLock()
		granted := f.owned[path]
		f.mu.RUnlock()
		if r.Path != path || granted == "" || granted != r.Origin.ID() {
			return nil, &store.Problem{Code: "OUTPUT_NOT_GRANTED", Path: "/filename"}
		}
	} else {
		if _, err := os.Lstat(path); !os.IsNotExist(err) || f.get(file) != nil {
			return nil, &store.Problem{Code: "OUTPUT_EXISTS", Path: "/filename"}
		}
	}
	if f.Previews != nil && a["no_previews"] != true {
		plan := r.Plan
		if b != nil || source != nil {
			plan, err = store.Compile(doc)
			if err != nil {
				return clean(err)
			}
		}
		c.Previews, e = f.Previews(ctx, plan, c)
		if e != nil {
			return clean(e)
		}
	}
	adopt := name == "save_as" || name == "save_document"
	if adopt {
		e = s.Store.SaveProject(ctx, path, store.SaveOptions{Directory: f.directory, Revision: r.Revision, Copy: name == "save_as", Previews: c.Previews})
	} else {
		t := dzs.Transaction{Path: path, Directory: f.directory, Protect: []string{r.Path, r.Origin.Source}, Commit: func(swap func() (dzs.Fingerprint, error)) error { return s.Store.CommitExport(r, swap) }}
		e = store.WriteProject(ctx, t, doc, c)
	}
	if e != nil {
		return clean(e)
	}
	result, err := store.OpenProject(path, false)
	if err != nil {
		return clean(err)
	}
	f.remember(path, result, adopt)
	if adopt && s.Edited != nil {
		s.Edited()
	}
	out["filename"] = file
	out["package_id"] = file
	out["document_id"] = result.Origin.ID()
	out["kind"] = result.Origin.Kind()
	return out, nil
}

func assetSize(rec O) int64 {
	if b, ok := rec["data"].(*dzs.Blob); ok {
		return b.Size()
	}
	v := store.Str(rec["data"])
	n := base64.StdEncoding.DecodedLen(len(v))
	if strings.HasSuffix(v, "==") {
		n -= 2
	} else if strings.HasSuffix(v, "=") {
		n--
	}
	return int64(max(0, n))
}

type span struct {
	ctx context.Context
	off int64
	dst []byte
}

func (s *span) Write(data []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	n := len(data)
	skip := min(int64(n), s.off)
	s.off -= skip
	s.dst = s.dst[copy(s.dst, data[skip:]):]
	return n, nil
}
func assetChunk(ctx context.Context, rec O, offset, n int64) ([]byte, error) {
	buf := make([]byte, n)
	w := &span{ctx, offset, buf}
	var e error
	if b, ok := rec["data"].(*dzs.Blob); ok {
		if b.Size() <= 16<<20 {
			raw, done, err := b.Acquire()
			if err != nil {
				return nil, err
			}
			defer done()
			copy(buf, raw[offset:])
			return buf, nil
		}
		e = b.Stream(w)
	} else {
		reader := base64.NewDecoder(base64.StdEncoding, strings.NewReader(store.Str(rec["data"])))
		_, e = io.Copy(w, reader)
	}
	if e != nil || len(w.dst) != 0 {
		return nil, errors.New("CORRUPT_ASSET")
	}
	return buf, nil
}
