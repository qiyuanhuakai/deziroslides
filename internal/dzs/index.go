package dzs

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
)

var records = []string{"slides", "scenes", "datasets"}

type Package struct {
	Kind, ID, Created   string
	Entry               Object
	Meta, Index         Object
	Archive             *Archive
	Extensions          map[string][]byte
	Previews            map[string][]byte
	jsonSource, jsonSum string
	omitJSONPreviews    bool
	// LegacyStorage writes ordinary DZS 1.0 maps without the numeric extensions.
	LegacyStorage bool
	git           *gitBaseline
}

func New(kind string) Package { return Package{Kind: kind, ID: uuid.NewString(), Created: Writer} }
func (a *Archive) Package() Package {
	return Package{Kind: str(a.Meta["kind"]), ID: str(a.Meta["documentId"]), Created: str(a.Meta["createdWith"]), Entry: obj(a.Index["entryPoint"]), Meta: a.Meta, Index: a.Index, Archive: a}
}
func (a *Archive) ReadIndex() error {
	a.indexMu.Lock()
	defer a.indexMu.Unlock()
	if a.indexed {
		return nil
	}
	if e := a.readIndex(false); e != nil {
		return e
	}
	a.indexed = true
	return nil
}

// ReadRecoveryIndex still verifies the complete manifest and global index.
// Missing or damaged referenced records are checked separately by the caller.
func (a *Archive) ReadRecoveryIndex() error {
	a.indexMu.Lock()
	defer a.indexMu.Unlock()
	if a.indexed {
		return nil
	}
	return a.readIndex(true)
}
func (a *Archive) readIndex(recovering bool) error {
	if err := a.compatible(); err != nil {
		return err
	}
	index, e := a.Object(Document)
	if e != nil {
		return e
	}
	header := obj(index["header"])
	if header == nil || header["schemaVersion"] != a.Meta["documentVersion"] || obj(index["entryPoint"]) == nil {
		return invalid(Document)
	}
	for _, key := range []string{"slides", "scenes", "datasets", "assets"} {
		if has(header, key) {
			return invalid(Document)
		}
	}
	if len(array(index["slides"])) != int(number(a.Meta["pageCount"])) || has(a.Meta, "assetCount") && len(array(index["assets"])) != int(number(a.Meta["assetCount"])) {
		return invalid(Document)
	}
	wanted := map[string]bool{Document: true}
	ids := map[string]map[string]bool{}
	for _, k := range []string{"slides", "scenes", "datasets", "assets"} {
		ids[k] = map[string]bool{}
		if !has(index, k) && (k == "datasets" || k == "assets") {
			continue
		}
		if array(index[k]) == nil {
			return invalid(Document)
		}
		for _, v := range array(index[k]) {
			row := obj(v)
			path := str(row["path"])
			id := str(row["id"])
			if k == "assets" {
				rec := obj(row["record"])
				id = str(rec["id"])
				sum := strings.ToLower(strings.TrimPrefix(str(rec["digest"]), "sha256:"))
				if has(rec, "data") || !digestPattern.MatchString(sum) || path != mediaPath(sum) || a.digest(path) != sum {
					return badDigest(Document)
				}
			} else {
				match := numbered.FindStringSubmatch(path)
				if len(match) == 0 || match[1] != k || wanted[path] {
					return invalid(Document)
				}
			}
			if id == "" || ids[k][id] {
				return invalid(Document)
			}
			ids[k][id] = true
			if !has(obj(a.Meta["entries"]), path) {
				return invalid(Document)
			}
			if a.Files[path] == nil && !recovering {
				return Fail("MISSING_DEPENDENCY", path, id)
			}
			wanted[path] = true
		}
	}
	for name := range obj(a.Meta["entries"]) {
		if preview(name) {
			continue
		}
		if !wanted[name] && !strings.HasPrefix(name, "extensions/") {
			return invalid(name)
		}
		if f := a.Files[name]; f != nil && !recovering && number(obj(obj(a.Meta["entries"])[name])["size"]) != float64(f.UncompressedSize64) {
			return badDigest(name)
		}
		if a.Files[name] == nil && !recovering {
			return Fail("MISSING_DEPENDENCY", name)
		}
	}
	ep := obj(index["entryPoint"])
	switch str(a.Meta["kind"]) {
	case Scene:
		anchor := obj(ep["anchor"])
		if len(ids["slides"]) != 1 || !ids["scenes"][str(ep["sceneId"])] || ep["mode"] != "scene" && ep["mode"] != "component" {
			return invalid(Document)
		}
		for _, axis := range []string{"x", "y"} {
			if _, ok := anchor[axis].(float64); !ok {
				return invalid(Document)
			}
		}
	case Template:
		if !ids["slides"][str(ep["slideId"])] || array(ep["exampleSlideIds"]) == nil {
			return invalid(Document)
		}
		seen := map[string]bool{str(ep["slideId"]): true}
		for _, v := range array(ep["exampleSlideIds"]) {
			id := str(v)
			if !ids["slides"][id] || seen[id] {
				return invalid(Document)
			}
			seen[id] = true
		}
		if len(seen) != len(ids["slides"]) {
			return invalid(Document)
		}
	case Presentation:
		if !ids["slides"][str(ep["slideId"])] {
			return invalid(Document)
		}
	}
	a.Index = index
	return nil
}

func (a *Archive) Record(row Object) (Object, error) {
	return a.record(row, ordinary, new(bytes.Buffer))
}

// EditorScene uses the same compact motion decoder on first paint and
// during background indexing. General-purpose Record returns mutable JSON.
func (a *Archive) EditorScene(row Object) (Object, error) {
	return a.record(row, sceneField, new(bytes.Buffer))
}

func (a *Archive) record(row Object, at recordField, scratch *bytes.Buffer) (Object, error) {
	name := str(row["path"])
	if !numbered.MatchString(name) {
		return nil, invalid(Document)
	}
	o, err := a.object(name, at, scratch)
	if err != nil {
		return nil, err
	}
	if str(o["id"]) == "" || str(o["id"]) != str(row["id"]) {
		return nil, invalid(name)
	}
	return o, nil
}
func (a *Archive) Assets() []any {
	list := make([]any, 0, len(array(a.Index["assets"])))
	for _, v := range array(a.Index["assets"]) {
		row := obj(v)
		r := maps.Clone(obj(row["record"]))
		r["data"] = &Blob{a, str(row["path"])}
		list = append(list, r)
	}
	return list
}
func (a *Archive) Materialize() (Object, error) { return a.MaterializeContext(context.Background()) }
func (a *Archive) MaterializeContext(ctx context.Context) (Object, error) {
	return a.materialize(ctx, false)
}

// MaterializeEditor keeps dense scene trajectories immutable. General
// archive callers and conversion tools still receive ordinary JSON arrays.
func (a *Archive) MaterializeEditor(ctx context.Context) (Object, error) {
	return a.materialize(ctx, true)
}
func (a *Archive) materialize(ctx context.Context, compact bool) (Object, error) {
	if e := a.ReadIndex(); e != nil {
		return nil, e
	}
	// decodeRecord takes ownership of strings and typed columns. Reuse
	// decompression space across successive records, but never lend the
	// scratch bytes to the lazy assets or keep them on the open document.
	var scratch bytes.Buffer
	doc := maps.Clone(obj(a.Index["header"]))
	for _, k := range records {
		if !has(a.Index, k) {
			continue
		}
		at := ordinary
		if compact && k == "scenes" {
			at = sceneField
		}
		list := make([]any, 0, len(array(a.Index[k])))
		for _, v := range array(a.Index[k]) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			o, e := a.record(obj(v), at, &scratch)
			if e != nil {
				return nil, e
			}
			list = append(list, o)
		}
		doc[k] = list
	}
	if has(a.Index, "assets") {
		doc["assets"] = a.Assets()
	}
	if a.Meta["kind"] == Scene && obj(array(doc["slides"])[0])["sceneId"] != obj(a.Index["entryPoint"])["sceneId"] {
		return nil, invalid(Document)
	}
	return doc, nil
}

func entryFor(p Package, d Object) Object {
	entry := skip(p.Entry)
	if p.Kind == Scene {
		if len(array(d["slides"])) != 1 {
			return nil
		}
		entry["sceneId"] = obj(array(d["slides"])[0])["sceneId"]
		if !has(entry, "mode") {
			entry["mode"] = "scene"
		}
		if !has(entry, "anchor") {
			entry["anchor"] = Object{"x": 0, "y": 0}
		}
		return entry
	}
	if len(array(d["slides"])) == 0 {
		return nil
	}
	byID := map[string]Object{}
	for _, v := range array(d["slides"]) {
		byID[str(obj(v)["id"])] = obj(v)
	}
	if byID[str(entry["slideId"])] == nil {
		entry["slideId"] = obj(array(d["slides"])[0])["id"]
	outer:
		for _, v := range array(d["sections"]) {
			s := obj(v)
			if s["hidden"] == true || s["private"] == true || s["x-private"] == true {
				continue
			}
			for _, sid := range array(s["slideIds"]) {
				if page := byID[str(sid)]; page != nil && page["hidden"] != true && page["private"] != true && page["x-private"] != true {
					entry["slideId"] = sid
					break outer
				}
			}
		}
	}
	if p.Kind == Template {
		// Preserve the author's sample order, including when it differs from
		// storage order. Drop deleted examples and append newly added slides.
		examples := []any{}
		used := map[string]bool{str(entry["slideId"]): true}
		for _, v := range array(entry["exampleSlideIds"]) {
			id := str(v)
			if byID[id] != nil && !used[id] {
				examples = append(examples, id)
				used[id] = true
			}
		}
		for _, v := range array(d["slides"]) {
			if id := str(obj(v)["id"]); !used[id] {
				examples = append(examples, id)
			}
		}
		entry["exampleSlideIds"] = examples
	}
	return entry
}

// Reuse existing storage keys by ID, even when page order changes.
func makeIndex(d Object, p Package) (Object, map[string]Object, error) {
	if d["schemaVersion"] != Model {
		return nil, nil, Fail("UNSUPPORTED_VERSION", "/schemaVersion")
	}
	index := skip(p.Index, "header", "slides", "scenes", "datasets", "assets", "entryPoint")
	index["header"] = skip(d, "slides", "scenes", "assets", "datasets")
	index["entryPoint"] = entryFor(p, d)
	if obj(index["entryPoint"]) == nil {
		return nil, nil, invalid(Document)
	}
	parts := map[string]Object{}
	for _, k := range records {
		if !has(d, k) {
			continue
		}
		old := map[string]Object{}
		taken := map[string]bool{}
		for _, v := range array(p.Index[k]) {
			row := obj(v)
			path := str(row["path"])
			old[str(row["id"])] = row
			taken[path] = true
		}
		items := []any{}
		n := 1
		for _, it := range array(d[k]) {
			record := obj(it)
			id := str(record["id"])
			row := skip(old[id])
			path := str(row["path"])
			if path == "" {
				for {
					path = fmt.Sprintf("%s/%08d.msgpack", k, n)
					n++
					if !taken[path] {
						break
					}
				}
			}
			if !safeName(path) || !strings.HasPrefix(path, k+"/") || parts[path] != nil {
				return nil, nil, invalid(Document)
			}
			row["path"] = path
			row["id"] = id
			items = append(items, row)
			parts[path] = record
		}
		index[k] = items
	}
	if has(d, "assets") {
		old := map[string]Object{}
		for _, v := range array(p.Index["assets"]) {
			row := obj(v)
			old[str(obj(row["record"])["id"])] = row
		}
		items := []any{}
		for _, it := range array(d["assets"]) {
			rec := obj(it)
			sum := strings.ToLower(strings.TrimPrefix(str(rec["digest"]), "sha256:"))
			if !digestPattern.MatchString(sum) {
				return nil, nil, badDigest("/assets")
			}
			row := skip(old[str(rec["id"])])
			row["record"] = skip(rec, "data")
			row["path"] = mediaPath(sum)
			items = append(items, row)
		}
		index["assets"] = items
	}
	return index, parts, nil
}
func (p Package) extensionNames() []string {
	names := map[string]bool{}
	if p.Archive != nil {
		for n := range p.Archive.Files {
			if strings.HasPrefix(n, "extensions/") {
				names[n] = true
			}
		}
	}
	for n := range p.Extensions {
		names[n] = true
	}
	return slices.Sorted(maps.Keys(names))
}
