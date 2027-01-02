package dzs

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
)

func LocalPath(v string) bool { return localPath.MatchString(strings.TrimSpace(v)) }

var localPath = regexp.MustCompile("(?i)^(?:file:/{1,3}|[a-z]:[\\\\/]|[/\\\\]{2}|/(?:home|users|tmp|var|mnt|opt|media)/)")

func cleanTitle(v string) string {
	if localPath.MatchString(strings.TrimSpace(v)) || len(v) > 2048 {
		return ""
	}
	return v
}

type item struct {
	name   string
	size   int64
	hash   string
	raw    []byte
	source *Archive
	blob   *Blob
	method uint16
}
type stream struct {
	ctx context.Context
	io.Writer
}

func (s stream) Write(p []byte) (int, error) {
	if e := s.ctx.Err(); e != nil {
		return 0, e
	}
	return s.Writer.Write(p)
}
func (p Package) plan(ctx context.Context, d Object) ([]item, []byte, error) {
	index, objects, err := makeIndex(d, p)
	if err != nil {
		return nil, nil, err
	}
	if p.ID == "" || Ext(p.Kind) == "" {
		return nil, nil, invalid(Manifest)
	}
	var list []item
	sizes := Object{}
	l := Desktop()
	remaining := l.Total
	push := func(i item) error {
		if !safeName(i.name) || i.name == Manifest || has(sizes, i.name) {
			return unsafePath()
		}
		if len(list)+2 > l.Entries || i.size > l.size(i.name) || i.size > remaining {
			return limit(i.name)
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		remaining -= i.size
		if old := p.Archive; !preview(i.name) && old != nil && old.Files[i.name] != nil && old.digest(i.name) == i.hash && old.Files[i.name].UncompressedSize64 == uint64(i.size) {
			i.source = old
			i.raw = nil
		}
		list = append(list, i)
		info := skip(obj(obj(p.Meta["entries"])[i.name]))
		info["size"] = i.size
		info["sha256"] = i.hash
		sizes[i.name] = info
		return nil
	}
	packed := false
	structure := func(n string, v Object) error {
		var b []byte
		var err error
		if strings.HasPrefix(n, "scenes/") && !p.LegacyStorage {
			var changed bool
			b, changed, err = marshalScene(v)
			packed = packed || changed
		} else {
			b, err = Marshal(v)
		}
		if err != nil {
			return err
		}
		method := uint16(zip.Deflate)
		// Do not produce an archive rejected by our own compression ratio budget.
		if int64(len(b)) > l.RatioThreshold {
			method = zip.Store
		}
		return push(item{name: n, raw: b, hash: Sum(b), size: int64(len(b)), method: method})
	}
	if err = structure(Document, index); err != nil {
		return nil, nil, err
	}
	for _, n := range slices.Sorted(maps.Keys(objects)) {
		if err = structure(n, objects[n]); err != nil {
			return nil, nil, err
		}
	}
	media := map[string]string{}
	for _, v := range array(d["assets"]) {
		asset := obj(v)
		hash := strings.ToLower(strings.TrimPrefix(str(asset["digest"]), "sha256:"))
		name := mediaPath(hash)
		var it item
		if b, ok := asset["data"].(*Blob); ok {
			if b.Digest() != hash || b.name != name {
				return nil, nil, badDigest(name)
			}
			it = item{name: name, hash: hash, size: b.Size(), blob: b, source: b.archive}
		} else {
			text := str(asset["data"])
			if text != "" && media[hash] == text {
				continue
			}
			data, e := base64.StdEncoding.DecodeString(text)
			if e != nil || len(data) == 0 || Sum(data) != hash {
				return nil, nil, badDigest(name)
			}
			media[hash] = text
			it = item{name: name, size: int64(len(data)), hash: hash, raw: data}
		}
		if !has(sizes, name) {
			if err = push(it); err != nil {
				return nil, nil, err
			}
		}
	}
	for _, n := range p.extensionNames() {
		if !extensionName.MatchString(n) {
			return nil, nil, unsafePath()
		}
		var it item
		if raw, ok := p.Extensions[n]; ok {
			it = item{name: n, size: int64(len(raw)), hash: Sum(raw), raw: raw}
		} else {
			f := p.Archive.Files[n]
			it = item{name: n, source: p.Archive, size: int64(f.UncompressedSize64), hash: p.Archive.digest(n)}
		}
		if err = push(it); err != nil {
			return nil, nil, err
		}
	}
	for _, n := range slices.Sorted(maps.Keys(p.Previews)) {
		b := p.Previews[n]
		if !preview(n) {
			return nil, nil, unsafePath()
		}
		if err = push(item{name: n, raw: b, size: int64(len(b)), hash: Sum(b)}); err != nil {
			return nil, nil, err
		}
	}
	m := skip(p.Meta, "cover", "title", "entries")
	m["format"] = Format
	if v := str(m["formatVersion"]); v == "" {
		m["formatVersion"] = Version
	} else if !strings.HasPrefix(v, "1.") || !versionNumber.MatchString(v) {
		return nil, nil, Fail("UNSUPPORTED_VERSION", Manifest)
	}
	if has(m, "documentVersion") && m["documentVersion"] != Model {
		return nil, nil, Fail("UNSUPPORTED_VERSION", Manifest)
	}
	m["kind"] = p.Kind
	m["documentVersion"] = Model
	m["documentId"] = p.ID
	m["createdWith"] = p.Created
	if p.Created == "" {
		m["createdWith"] = Writer
	}
	m["modifiedWith"] = Writer
	m["entry"] = Document
	m["entries"] = sizes
	for _, k := range []string{"requiredFeatures", "optionalFeatures"} {
		if !has(m, k) {
			m[k] = []any{}
		}
	}
	if err = updateFeatures(m, d); err != nil {
		return nil, nil, err
	}
	if packed {
		m["requiredFeatures"] = append(array(m["requiredFeatures"]), Storage)
	}
	if title := cleanTitle(str(obj(d["meta"])["title"])); title != "" {
		m["title"] = title
	}
	m["pageCount"] = len(array(d["slides"]))
	m["assetCount"] = len(array(d["assets"]))
	if has(sizes, Cover) {
		m["cover"] = Cover
	}
	// Only an unchanged source may keep the original writer and optional
	// manifest fields. Always derive sizes, digests and paths from the output.
	if p.UnchangedJSON() {
		sum, e := documentSum(d)
		if e != nil {
			return nil, nil, e
		}
		if p.jsonSum == sum && p.Meta["documentId"] == p.ID && p.Meta["kind"] == p.Kind && str(p.Meta["modifiedWith"]) != "" {
			m["modifiedWith"] = p.Meta["modifiedWith"]
			// Preserve the original ordering and optional declarations, but
			// never let an imported manifest suppress required capabilities.
			for _, key := range []string{"requiredFeatures", "optionalFeatures"} {
				original := array(p.Meta[key])
				covers := true
				for _, feature := range array(m[key]) {
					if !slices.Contains(original, feature) {
						covers = false
						break
					}
				}
				if key == "requiredFeatures" && slices.Contains(original, Storage) != packed {
					covers = false
				}
				if covers && original != nil {
					m[key] = original
				}
			}
			if !has(p.Meta, "assetCount") {
				delete(m, "assetCount")
			}
			if !has(p.Meta, "title") {
				delete(m, "title")
			} else {
				m["title"] = p.Meta["title"]
			}
		}
	}
	if p.jsonSource != "" {
		base, e := Marshal(m)
		if e != nil {
			return nil, nil, e
		}
		m[sourceKey] = Object{"schemaVersion": p.jsonSource, "manifest": Sum(base)}
	}
	b, err := Marshal(m)
	if err != nil {
		return nil, nil, err
	}
	if int64(len(b)) > l.Manifest || int64(len(b)) > remaining {
		return nil, nil, limit(Manifest)
	}
	return list, b, nil
}

// Write emits one complete archive. The save transaction reopens it and
// validates even the copied compressed entries before publication.
func (p Package) Write(ctx context.Context, w io.Writer, d Object) error {
	items, m, err := p.plan(ctx, d)
	if err != nil {
		return err
	}
	z := zip.NewWriter(stream{ctx, w})
	put := func(i item) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if i.source != nil {
			f := i.source.Files[i.name]
			if f == nil {
				return Fail("MISSING_DEPENDENCY", i.name)
			}
			// Copy raw deflate/store streams only. Do not propagate filenames,
			// extra fields, attributes or comments from an untrusted directory.
			in, e := f.OpenRaw()
			if e != nil {
				return badDigest(i.name)
			}
			out, e := z.CreateRaw(&zip.FileHeader{Name: i.name, CRC32: f.CRC32, Method: f.Method, ReaderVersion: 20, CreatorVersion: 20, CompressedSize64: f.CompressedSize64, UncompressedSize64: f.UncompressedSize64, Flags: f.Flags & 6})
			if e != nil {
				return writeFailed(e)
			}
			if n, e := io.Copy(out, in); e != nil || uint64(n) != f.CompressedSize64 {
				return writeFailed(e)
			}
			return nil
		}
		h := &zip.FileHeader{Name: i.name, Method: i.method}
		out, e := z.CreateHeader(h)
		if e != nil {
			return writeFailed(e)
		}
		if _, e = io.Copy(out, bytes.NewReader(i.raw)); e != nil {
			return writeFailed(e)
		}
		return nil
	}
	if err = put(item{name: Manifest, raw: m}); err != nil {
		return err
	}
	for _, it := range items {
		if err = put(it); err != nil {
			return err
		}
	}
	if e := z.Close(); e != nil {
		return writeFailed(e)
	}
	return ctx.Err()
}
