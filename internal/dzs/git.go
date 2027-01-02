package dzs

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
)

const (
	GitFormat = "deziro-git/1"
	GitEntry  = "project.deziro.json"
)

var gitID = regexp.MustCompile(`^[a-z0-9_-][a-z0-9._-]{0,63}$`)
var gitPath = regexp.MustCompile(`^(recordings/[a-z0-9_~.-]+/visits/[a-z0-9_~.-]+|(slides|datasets)/[a-z0-9_~.-]+|scenes/[a-z0-9_~.-]+/(scene|steps/[a-z0-9_~.-]+))\.json$`)

// Do not make case, normalization, separators or device names part of a
// filesystem identity. Keep simple IDs readable, qualify the rest by hash.
func gitKey(id string) string {
	if gitID.MatchString(id) && !reserved.MatchString(id) && !strings.HasSuffix(id, ".") {
		return id
	}
	prefix := strings.ToLower(id)
	if !gitID.MatchString(prefix) || reserved.MatchString(prefix) {
		prefix = "id"
	}
	return prefix + "~" + Sum([]byte(id))[:16]
}
func GitRecord(kind, id string) string {
	if kind == "scenes" {
		return "scenes/" + gitKey(id) + "/scene.json"
	}
	return kind + "/" + gitKey(id) + ".json"
}
func GitStep(scene, id string) string {
	return "scenes/" + gitKey(scene) + "/steps/" + gitKey(id) + ".json"
}
func GitVisit(recording, visit string) string {
	return "recordings/" + gitKey(recording) + "/visits/" + gitKey(visit) + ".json"
}

func (p Package) HasGitVisit(recording, visit string) bool {
	return p.git != nil && p.git.raw[GitVisit(recording, visit)] != ""
}

// Keep one recorded visit per file, so replacing narration or laser events
// in one visit never regenerates the event stream of a different visit.
func joinVisits(header Object, read func(string) (Object, error)) error {
	for _, raw := range array(header["recordings"]) {
		take := obj(raw)
		id := str(take["id"])
		for j, v := range array(take["visits"]) {
			link := obj(v)
			// Early Git sources may contain an inline visit.
			if has(link, "events") {
				continue
			}
			vid := str(link["id"])
			name := GitVisit(id, vid)
			if vid == "" || id == "" || link["path"] != name || len(link) != 2 {
				return invalid("/recordings/visits")
			}
			record, err := read(name)
			if err != nil {
				return err
			}
			if record["id"] != vid || !has(record, "events") {
				return invalid(name)
			}
			array(take["visits"])[j] = record
		}
	}
	return nil
}

func treeName(name string, git bool) bool {
	if !git {
		return safeName(binaryName(name)) && name == textName(binaryName(name))
	}
	if mediaName.MatchString(name) || extensionName.MatchString(name) {
		return safeName(name)
	}
	if (!gitPath.MatchString(name) && !gitLuaPath.MatchString(name)) || !filepath.IsLocal(name) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if len(part) > 96 || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") || reserved.MatchString(part) {
			return false
		}
	}
	return true
}

func gitDirectory(entry string) (string, error) {
	const suffix = ".deziro.json"
	name := filepath.Base(entry)
	if !strings.HasSuffix(strings.ToLower(name), suffix) || len(name) <= len(suffix) {
		return "", Fail("KIND_MISMATCH", "/filename")
	}
	sibling := name[:len(name)-len(suffix)] + ".files"
	if !filepath.IsLocal(sibling) || strings.ContainsAny(sibling, `\:/`) {
		return "", unsafePath()
	}
	return filepath.Join(filepath.Dir(entry), sibling), nil
}

func ReadGit(entry string, source Object) (Object, Package, error) {
	if source["sourceFormat"] != GitFormat {
		return nil, Package{}, Fail("UNSUPPORTED_VERSION", "/sourceFormat")
	}
	m := obj(source["manifest"])
	id := str(m["documentId"])
	if len(id) != 36 || uuid.Validate(id) != nil || id == uuid.Nil.String() || str(m["createdWith"]) == "" || obj(source["storage"]) == nil {
		return nil, Package{}, invalid(Manifest)
	}
	dir, e := gitDirectory(entry)
	if e != nil {
		return nil, Package{}, e
	}
	return readTree(dir, source)
}

func joinSteps(scene Object, read func(string) (Object, error)) error {
	for i, v := range array(scene["steps"]) {
		link := obj(v)
		id := str(link["id"])
		name := GitStep(str(scene["id"]), id)
		if id == "" || link["path"] != name || len(link) != 2 {
			return invalid("/steps")
		}
		step, e := read(name)
		if e != nil {
			return e
		}
		if step["id"] != id {
			return invalid(name)
		}
		array(scene["steps"])[i] = step
	}
	return nil
}

func pretty(w io.Writer, v Object) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// ExportGit creates a new source set. Existing working trees are never
// overwritten, even when the caller asked to overwrite a single file.
func (a *Archive) ExportGit(ctx context.Context, entry string) error {
	dir, e := gitDirectory(entry)
	if e != nil {
		return e
	}
	if err := a.Verify(); err != nil {
		return err
	}
	if _, e = os.Lstat(entry); !os.IsNotExist(e) {
		return Fail("CONFLICT", "/destination")
	}
	if e = os.Mkdir(dir, 0700); e != nil {
		if os.IsExist(e) {
			return Fail("CONFLICT", "/directory")
		}
		return writeFailed(e)
	}
	root, e := treeRoot(dir)
	if e != nil {
		return e
	}
	// Roll back only files we created. No recursive deletion of a user tree.
	var written []string
	folders := map[string]bool{}
	committed := false
	defer func() {
		if committed {
			_ = root.Close()
			return
		}
		for _, n := range written {
			_ = root.Remove(n)
		}
		for _, n := range slices.Backward(slices.Sorted(maps.Keys(folders))) {
			_ = root.Remove(n)
		}
		_ = root.Close()
		_ = os.Remove(dir)
	}()
	put := func(n string, write func(io.Writer) error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(written) >= Desktop().Entries {
			return limit("/directory")
		}
		if err := checkTreePath(root, n, true, true); err != nil {
			return err
		}
		path := filepath.FromSlash(n)
		for part := filepath.Dir(path); part != "."; part = filepath.Dir(part) {
			folders[part] = true
		}
		file, e := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return writeFailed(e)
		}
		written = append(written, path)
		err := write(stream{ctx, file})
		if err == nil {
			info, e := file.Stat()
			if e != nil {
				err = e
			} else if info.Size() > Desktop().size(n) {
				err = limit(n)
			}
		}
		if e := file.Close(); err == nil {
			err = e
		}
		return err
	}
	emit := func(n string, v Object) error {
		return put(n, func(w io.Writer) error { return pretty(w, v) })
	}
	source, e := splitGit(a.Meta, a.Index, a.Record, emit, func(n string, data []byte) error {
		return put(n, func(w io.Writer) error { _, err := w.Write(data); return err })
	})
	if e != nil {
		return e
	}
	for _, n := range slices.Sorted(maps.Keys(a.Files)) {
		if !mediaName.MatchString(n) && !extensionName.MatchString(n) {
			continue
		}
		if e := put(n, func(w io.Writer) error { return a.Stream(n, w) }); e != nil {
			return e
		}
	}
	t := Transaction{Path: entry, Write: func(w io.Writer) error { return pretty(w, source) }}
	if err := t.Run(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

// Export and incremental saves use the same representation and stable paths.
func splitGit(meta, index Object, load func(Object) (Object, error), emit func(string, Object) error, emitText func(string, []byte) error) (Object, error) {
	m := skip(meta, "cover", "title", "entries", "pageCount", "assetCount", "modifiedWith", sourceKey)
	m["entry"] = textName(Document)
	extra := Object{}
	for n, v := range obj(meta["entries"]) {
		if fields := skip(obj(v), "size", "sha256"); !preview(n) && len(fields) > 0 {
			extra[textName(n)] = fields
		}
	}
	if len(extra) > 0 {
		m["entries"] = extra
	}
	tree := maps.Clone(index)
	header := encodeRich(obj(index["header"]))
	tree["header"] = header
	for _, raw := range array(header["recordings"]) {
		take := obj(raw)
		id := str(take["id"])
		for j, v := range array(take["visits"]) {
			vid := str(obj(v)["id"])
			if id == "" || vid == "" {
				return nil, invalid("/recordings/visits")
			}
			path := GitVisit(id, vid)
			if err := emit(path, obj(v)); err != nil {
				return nil, err
			}
			array(take["visits"])[j] = Object{"id": vid, "path": path}
		}
	}
	storage := Object{}
	for _, kind := range records {
		if !has(index, kind) {
			continue
		}
		rows := []any{}
		for _, v := range array(index[kind]) {
			row := maps.Clone(obj(v))
			record, err := load(row)
			if err != nil {
				return nil, err
			}
			id := str(row["id"])
			n := GitRecord(kind, id)
			storage[n] = row["path"]
			row["path"] = n
			rows = append(rows, row)
			if kind == "scenes" {
				record, err = splitSources(record, emitText)
				if err != nil {
					return nil, err
				}
				if steps := array(record["steps"]); steps != nil {
					record = maps.Clone(record)
					record["steps"] = slices.Clone(steps)
				}
				for i, s := range array(record["steps"]) {
					step := obj(s)
					sid := str(step["id"])
					if sid == "" {
						return nil, invalid(n)
					}
					file := GitStep(id, sid)
					if err := emit(file, encodeRich(step)); err != nil {
						return nil, err
					}
					array(record["steps"])[i] = Object{"id": sid, "path": file}
				}
			}
			if err := emit(n, encodeRich(record)); err != nil {
				return nil, err
			}
		}
		tree[kind] = rows
	}
	return Object{"sourceFormat": GitFormat, "manifest": m, "document": tree, "storage": storage}, nil
}
