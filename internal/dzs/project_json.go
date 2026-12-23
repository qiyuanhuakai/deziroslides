package dzs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// JSON keeps the editable model at the root. Only information which belongs to
// the container travels separately. In particular, neither the ZIP nor another
// copy of the slide content / media is embedded here.
const packageKey = "x-deziro-package"
const sourceKey = "x-deziro-json-source"

func documentSum(doc Object) (string, error) {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(doc); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// FromJSON is for conversion, not Save As. A pure JSON source can be rebuilt
// repeatedly without a different document ID polluting every Git diff.
func FromJSON(doc Object, v1 bool) (Package, error) {
	sum, err := documentSum(doc)
	if err != nil {
		return Package{}, err
	}
	p := Package{Kind: Presentation, Created: Writer}
	p.ID = uuid.NewHash(sha256.New(), uuid.NameSpaceURL, []byte("deziroslides:json:"+sum), 8).String()
	p.jsonSource = Model
	if v1 {
		p.jsonSource = "1.0.0"
	}
	return p, nil
}

// A plain source may be recovered only if the original conversion manifest
// (including all record digests) and logical content are still intact.
func (p Package) plainSource() string {
	stamp := obj(p.Meta[sourceKey])
	if stamp == nil || len(p.extensionNames()) != 0 || p.Kind != Presentation {
		return ""
	}
	b, err := Marshal(skip(p.Meta, sourceKey))
	if err != nil || str(stamp["manifest"]) != Sum(b) {
		return ""
	}
	return str(stamp["schemaVersion"])
}

// WithoutPreviewCache omits expendable renderings for text-oriented Git exports.
func (p Package) WithoutPreviewCache() Package {
	p.omitJSONPreviews = true
	return p
}

func (p Package) JSONVersion() string {
	if p.plainSource() == "1.0.0" {
		return "1.0.0"
	}
	return Model
}

func (p Package) JSONDocument(ctx context.Context, doc Object) (Object, error) {
	if p.Kind == "" {
		return doc, nil
	}
	if !Supported(array(p.Meta["requiredFeatures"])) {
		return nil, Fail("UNSUPPORTED_FEATURE", Manifest)
	}
	sum, err := documentSum(doc)
	if err != nil {
		return nil, err
	}
	unchanged := p.jsonSum == sum
	if p.Archive != nil {
		original, e := p.Archive.MaterializeContext(ctx)
		if e != nil {
			return nil, e
		}
		before, e := documentSum(original)
		if e != nil {
			return nil, e
		}
		unchanged = before == sum
		if unchanged {
			switch p.plainSource() {
			case Model:
				return doc, nil
			case "1.0.0":
				if len(array(doc["scenes"])) == 1 && len(array(doc["slides"])) == 1 {
					scene := obj(array(doc["scenes"])[0])
					out := skip(doc, "slides", "scenes", "sections")
					out["schemaVersion"], out["base"], out["steps"] = "1.0.0", scene["base"], scene["steps"]
					return out, nil
				}
			}
		}
	}
	index, _, err := makeIndex(doc, p)
	if err != nil {
		return nil, err
	}
	delete(index, "header")
	// The asset itself lives in the editable assets list, keyed by ID.
	for _, v := range array(index["assets"]) {
		row := obj(v)
		row["record"] = Object{"id": obj(row["record"])["id"]}
		delete(row, "path")
	}
	m := skip(p.Meta, "entries")
	// Digests and sizes are calculated at write time. Preserve vendor fields.
	extras := Object{}
	for name, v := range obj(p.Meta["entries"]) {
		if preview(name) && (!unchanged || p.omitJSONPreviews) {
			continue
		}
		if fields := skip(obj(v), "size", "sha256"); len(fields) > 0 {
			extras[name] = fields
		}
	}
	if len(extras) > 0 {
		m["entries"] = extras
	}
	m["kind"], m["documentId"], m["createdWith"] = p.Kind, p.ID, p.Created
	m["format"], m["documentVersion"], m["entry"] = Format, Model, Document
	if !has(m, "formatVersion") {
		m["formatVersion"] = Version
	}
	if p.Created == "" {
		m["createdWith"] = Writer
	}
	if !unchanged || p.omitJSONPreviews {
		delete(m, "cover")
	}
	if !unchanged {
		delete(m, sourceKey)
		m["modifiedWith"] = Writer
		m["pageCount"] = len(array(doc["slides"]))
		m["assetCount"] = len(array(doc["assets"]))
		if err = updateFeatures(m, doc); err != nil {
			return nil, err
		}
		if title := cleanTitle(str(obj(doc["meta"])["title"])); title != "" {
			m["title"] = title
		} else {
			delete(m, "title")
		}
	}
	binary := Object{}
	if p.Archive != nil {
		for _, name := range slices.Sorted(maps.Keys(p.Archive.Files)) {
			if !strings.HasPrefix(name, "extensions/") && !(unchanged && !p.omitJSONPreviews && preview(name)) {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			raw, e := p.Archive.Bytes(name)
			if e != nil {
				if preview(name) {
					continue
				}
				return nil, e
			}
			binary[name] = base64.StdEncoding.EncodeToString(raw)
		}
	}
	for n, b := range p.Extensions {
		binary[n] = base64.StdEncoding.EncodeToString(b)
	}
	if unchanged && !p.omitJSONPreviews {
		for n, b := range p.Previews {
			binary[n] = base64.StdEncoding.EncodeToString(b)
		}
	}
	data := Object{"version": 1, "manifest": m, "index": index, "documentHash": sum}
	if len(binary) > 0 {
		data["files"] = binary
	}
	if value, ok := doc[packageKey]; ok {
		data["originalValue"] = value
	}
	out := maps.Clone(doc)
	out[packageKey] = data
	return out, nil
}

// SplitJSON removes the transport field before schema validation, editing or
// rendering. The caller owns the freshly decoded map. Paths are archive names
// only: importing a project never reads a sidecar or arbitrary local file.
func SplitJSON(doc Object) (Package, error) {
	data := obj(doc[packageKey])
	if !has(data, "manifest") && !has(data, "index") && !has(data, "documentHash") {
		return Package{}, nil
	}
	if number(data["version"]) != 1 {
		return Package{}, Fail("UNSUPPORTED_VERSION", "/"+packageKey)
	}
	m, idx := obj(data["manifest"]), obj(data["index"])
	if m == nil || idx == nil || obj(idx["entryPoint"]) == nil || doc["schemaVersion"] != Model {
		return Package{}, invalid("/" + packageKey)
	}
	p := Package{
		Kind: str(m["kind"]), ID: str(m["documentId"]), Created: str(m["createdWith"]),
		Meta: m, Index: idx, Entry: obj(idx["entryPoint"]),
		Extensions: map[string][]byte{}, Previews: map[string][]byte{},
	}
	// Derived digests are absent in JSON. Validate the rest of the manifest
	// against the very same rules used by the ZIP reader.
	check := maps.Clone(m)
	entries := skip(obj(m["entries"]))
	entries[Document] = Object{}
	check["entries"] = entries
	a := Archive{Meta: check, Limits: Desktop()}
	if err := a.checkManifest(); err != nil {
		return Package{}, err
	}
	if err := a.compatible(); err != nil {
		return Package{}, err
	}
	if !digestPattern.MatchString(str(data["documentHash"])) {
		return Package{}, invalid("/" + packageKey + "/documentHash")
	}
	if has(idx, "header") || (has(idx, "assets") && array(idx["assets"]) == nil) {
		return Package{}, invalid(Document)
	}
	seenAssets := map[string]bool{}
	for _, v := range array(idx["assets"]) {
		id := str(obj(obj(v)["record"])["id"])
		if id == "" || seenAssets[id] {
			return Package{}, invalid(Document)
		}
		seenAssets[id] = true
	}
	for _, k := range records {
		if has(idx, k) && array(idx[k]) == nil {
			return Package{}, invalid(Document)
		}
		paths, ids := map[string]bool{}, map[string]bool{}
		for _, v := range array(idx[k]) {
			r := obj(v)
			id, path := str(r["id"]), str(r["path"])
			if !strings.HasPrefix(path, k+"/") || !safeName(path) {
				return Package{}, unsafePath()
			}
			if id == "" || paths[path] || ids[id] {
				return Package{}, invalid(Document)
			}
			paths[path], ids[id] = true, true
		}
	}
	if has(data, "files") && obj(data["files"]) == nil {
		return Package{}, invalid("/" + packageKey + "/files")
	}
	delete(doc, packageKey)
	if value, ok := data["originalValue"]; ok {
		doc[packageKey] = value
	}
	sum, err := documentSum(doc)
	if err != nil {
		return Package{}, err
	}
	p.jsonSum = str(data["documentHash"])
	limits := Desktop()
	files := obj(data["files"])
	if len(files) > limits.Entries {
		return Package{}, limit("/" + packageKey)
	}
	for name, v := range files {
		if !safeName(name) || (!extensionName.MatchString(name) && !preview(name)) {
			return Package{}, unsafePath()
		}
		s, ok := v.(string)
		if !ok {
			return Package{}, invalid(name)
		}
		if int64(len(s)) > (limits.size(name)+2)/3*4 {
			return Package{}, limit(name)
		}
		b, e := base64.StdEncoding.Strict().DecodeString(s)
		if e != nil || int64(len(b)) > limits.size(name) {
			return Package{}, invalid(name)
		}
		if preview(name) {
			if sum == p.jsonSum {
				p.Previews[name] = b
			}
		} else {
			ns := strings.Split(name, "/")[1]
			caps := array(m["optionalFeatures"])
			if !slices.Contains(caps, any(ns)) && !slices.Contains(caps, any("x-"+ns)) && !slices.Contains(caps, any("extension:"+ns)) {
				return Package{}, invalid(name)
			}
			p.Extensions[name] = b
		}
	}
	if p.jsonSum != sum {
		p.jsonSum = ""
		delete(m, "cover")
		delete(m, sourceKey)
	}
	return p, nil
}

func (p Package) UnchangedJSON() bool { return p.jsonSum != "" }
