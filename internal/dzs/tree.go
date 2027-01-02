package dzs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

func textName(s string) string {
	if strings.HasSuffix(s, ".msgpack") && !strings.HasPrefix(s, "extensions/") {
		return strings.TrimSuffix(s, ".msgpack") + ".json"
	}
	return s
}
func binaryName(s string) string {
	if strings.HasSuffix(s, ".json") && !strings.HasPrefix(s, "extensions/") {
		return strings.TrimSuffix(s, ".json") + ".msgpack"
	}
	return s
}
func treeRoot(dir string) (*os.Root, error) {
	if st, e := os.Lstat(dir); e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, unsafePath()
	}
	r, e := os.OpenRoot(dir)
	if e != nil {
		return nil, unsafePath()
	}
	return r, nil
}
func checkTreePath(r *os.Root, name string, create, git bool) error {
	if !treeName(name, git) {
		return unsafePath()
	}
	dir := ""
	for _, piece := range strings.Split(path.Dir(name), "/") {
		if piece == "." {
			continue
		}
		dir = filepath.Join(dir, piece)
		if create {
			if err := r.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
				return writeFailed(err)
			}
		}
		info, e := r.Lstat(dir)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return unsafePath()
		}
	}
	return nil
}
func mapIndex(index Object, name func(string) string) Object {
	out := maps.Clone(index)
	for _, k := range records {
		if !has(index, k) {
			continue
		}
		a := []any{}
		for _, item := range array(index[k]) {
			row := skip(obj(item))
			row["path"] = name(str(row["path"]))
			a = append(a, row)
		}
		out[k] = a
	}
	return out
}
func (a *Archive) Unpack(ctx context.Context, dir string) error {
	if e := a.Verify(); e != nil {
		return e
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return writeFailed(e)
	}
	root, e := treeRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	entries, e := fs.ReadDir(root.FS(), ".")
	if e != nil || len(entries) != 0 {
		return Fail("CONFLICT", "/directory")
	}
	put := func(n string, write func(io.Writer) error) error {
		if err := checkTreePath(root, n, true, false); err != nil {
			return err
		}
		f, e := root.OpenFile(filepath.FromSlash(n), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return writeFailed(e)
		}
		e = write(stream{ctx, f})
		if err := f.Close(); err != nil && e == nil {
			e = err
		}
		if e != nil {
			return writeFailed(e)
		}
		return nil
	}
	emit := func(n string, o Object) error {
		return put(n, func(w io.Writer) error {
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			return enc.Encode(o)
		})
	}
	m := skip(a.Meta, "entries", "cover")
	m["entry"] = textName(Document)
	idx := Object{}
	for _, n := range slices.Sorted(maps.Keys(a.Files)) {
		if n == Manifest || preview(n) {
			continue
		}
		idx[textName(n)] = obj(a.Meta["entries"])[n]
		switch {
		case n == Document:
			e = emit(textName(n), mapIndex(a.Index, textName))
		case numbered.MatchString(n):
			var x Object
			x, e = a.Object(n)
			if e == nil {
				e = emit(textName(n), x)
			}
		default:
			e = put(n, func(w io.Writer) error { return a.Stream(n, w) })
		}
		if e != nil {
			return e
		}
	}
	m["entries"] = idx
	return emit(textName(Manifest), m)
}

// ReadTree accepts only regular files explicitly named by the index. Neither
// a manifest nor a symlink can grant access to paths outside the chosen root.
func ReadTree(dir string) (Object, Package, error) {
	return readTree(dir, nil)
}

func readTree(dir string, source Object) (Object, Package, error) {
	git := source != nil
	root, e := treeRoot(dir)
	if e != nil {
		return nil, Package{}, e
	}
	defer root.Close()
	l := Desktop()
	var baseline *gitBaseline
	if git {
		info, err := root.Stat(".")
		if err != nil {
			return nil, Package{}, unsafePath()
		}
		baseline = &gitBaseline{dir: info, raw: map[string]string{}, canonical: map[string]string{}}
		digest, err := gitDigest(source)
		if err != nil {
			return nil, Package{}, err
		}
		baseline.canonical[""] = digest
	}
	files := map[string]bool{}
	budget := l.Total
	e = fs.WalkDir(root.FS(), ".", func(n string, d fs.DirEntry, e error) error {
		if e != nil || d.Type()&os.ModeSymlink != 0 {
			return unsafePath()
		}
		if d.IsDir() {
			if strings.Count(n, "/") > 60 {
				return unsafePath()
			}
			return nil
		}
		if !d.Type().IsRegular() || checkTreePath(root, n, false, git) != nil || preview(n) {
			return unsafePath()
		}
		if len(files) >= l.Entries {
			return limit("/directory")
		}
		files[n] = true
		return nil
	})
	if e != nil {
		return nil, Package{}, e
	}
	read := func(n string) ([]byte, error) {
		if !treeName(n, git) {
			return nil, unsafePath()
		}
		if !files[n] {
			return nil, Fail("MISSING_DEPENDENCY", "/tree")
		}
		if err := checkTreePath(root, n, false, git); err != nil {
			return nil, err
		}
		info, e := root.Lstat(filepath.FromSlash(n))
		if e != nil || !info.Mode().IsRegular() {
			return nil, unsafePath()
		}
		if git && gitLuaPath.MatchString(n) && info.Size() > maxAuthorBytes {
			return nil, limit(n)
		}
		if info.Size() > l.size(binaryName(n)) || info.Size() > budget {
			return nil, limit(n)
		}
		f, e := root.Open(filepath.FromSlash(n))
		if e != nil {
			return nil, unsafePath()
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil || !os.SameFile(st, info) || !uniqueFile(f, st) {
			return nil, unsafePath()
		}
		b, e := io.ReadAll(io.LimitReader(f, info.Size()+1))
		if e != nil || int64(len(b)) != info.Size() {
			return nil, invalid(n)
		}
		if git {
			baseline.raw[n] = Sum(b)
		}
		budget -= int64(len(b))
		delete(files, n)
		return b, nil
	}
	readObject := func(n string) (Object, error) {
		b, e := read(n)
		if e != nil {
			return nil, e
		}
		o, err := ReadJSON(b)
		if git && err == nil {
			baseline.canonical[n], err = gitDigest(o)
		}
		return o, err
	}
	meta, tree := obj(source["manifest"]), obj(source["document"])
	if !git {
		meta, e = readObject(textName(Manifest))
		if e != nil {
			return nil, Package{}, e
		}
		tree, e = readObject(textName(Document))
		if e != nil {
			return nil, Package{}, e
		}
	}
	if meta["format"] != Format || meta["entry"] != textName(Document) || str(meta["documentId"]) == "" || Ext(str(meta["kind"])) == "" {
		return nil, Package{}, invalid(Manifest)
	}
	trial := &Archive{Meta: meta}
	if e = trial.compatible(); e != nil {
		return nil, Package{}, e
	}
	if obj(tree["header"]) == nil || obj(tree["entryPoint"]) == nil || obj(tree["header"])["schemaVersion"] != meta["documentVersion"] {
		return nil, Package{}, invalid(Document)
	}
	for _, k := range []string{"slides", "scenes", "assets", "datasets"} {
		if has(obj(tree["header"]), k) || (has(tree, k) || k == "slides" || k == "scenes") && array(tree[k]) == nil {
			return nil, Package{}, invalid(Document)
		}
	}
	toStorage := binaryName
	if git {
		toStorage = func(name string) string { return str(obj(source["storage"])[name]) }
	}
	index := mapIndex(tree, toStorage)
	preserved := Object{}
	for path, info := range obj(meta["entries"]) {
		if !safeName(binaryName(path)) || textName(binaryName(path)) != path {
			return nil, Package{}, unsafePath()
		}
		preserved[binaryName(path)] = info
	}
	meta["entries"] = preserved
	p := Package{git: baseline, Kind: str(meta["kind"]), ID: str(meta["documentId"]), Created: str(meta["createdWith"]), Meta: meta, Index: index, Entry: obj(index["entryPoint"]), Extensions: map[string][]byte{}}
	if git {
		if e = joinVisits(obj(tree["header"]), readObject); e != nil {
			return nil, p, e
		}
		if e = decodeRich(obj(tree["header"])); e != nil {
			return nil, p, e
		}
	}
	d := skip(obj(tree["header"]))
	for _, k := range records {
		if !has(tree, k) {
			continue
		}
		list := []any{}
		for _, item := range array(tree[k]) {
			row := obj(item)
			n := str(row["path"])
			if git {
				if str(row["id"]) == "" || n != GitRecord(k, str(row["id"])) {
					return nil, p, unsafePath()
				}
				if original := toStorage(n); original != "" && (!strings.HasPrefix(original, k+"/") || !safeName(original)) {
					return nil, p, unsafePath()
				}
			} else if !strings.HasPrefix(n, k+"/") || !numbered.MatchString(binaryName(n)) {
				return nil, p, unsafePath()
			}
			rec, err := readObject(n)
			if err != nil {
				return nil, p, err
			}
			if rec["id"] != str(row["id"]) {
				return nil, p, invalid(n)
			}
			if git {
				if k == "scenes" {
					if err := joinSources(rec, read); err != nil {
						return nil, p, err
					}
					if err := joinSteps(rec, readObject); err != nil {
						return nil, p, err
					}
				}
				if err := decodeRich(rec); err != nil {
					return nil, p, err
				}
			}
			list = append(list, rec)
		}
		d[k] = list
	}
	if has(tree, "assets") {
		type binary struct{ digest, data string }
		known := map[string]binary{}
		items := []any{}
		for _, item := range array(tree["assets"]) {
			row := obj(item)
			rec := skip(obj(row["record"]))
			if len(rec) == 0 || has(rec, "data") {
				return nil, p, invalid(Document)
			}
			name := str(row["path"])
			if !mediaName.MatchString(name) {
				return nil, p, unsafePath()
			}
			m, ok := known[name]
			if !ok {
				data, e := read(name)
				if e != nil {
					return nil, p, e
				}
				m = binary{Sum(data), base64.StdEncoding.EncodeToString(data)}
				known[name] = m
			}
			if strings.ToLower(strings.TrimPrefix(str(rec["digest"]), "sha256:")) != m.digest {
				rec["digest"] = m.digest
			}
			rec["data"] = m.data
			items = append(items, rec)
		}
		d["assets"] = items
	}
	for _, n := range slices.Sorted(maps.Keys(files)) {
		if !extensionName.MatchString(n) {
			return nil, p, invalid("/orphan")
		}
		p.Extensions[n], e = read(n)
		if e != nil {
			return nil, p, e
		}
	}
	return d, p, nil
}
