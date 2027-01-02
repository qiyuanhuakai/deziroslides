package dzs

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/image/webp"
)

type Archive struct {
	Meta     Object
	Index    Object
	Files    map[string]*zip.File
	Limits   Limits
	Source   *os.File
	cache    *Cache
	indexMu  sync.Mutex
	indexed  bool
	snapshot *snapshot
}
type Info struct {
	Format          string `json:"format"`
	FormatVersion   string `json:"formatVersion"`
	DocumentVersion string `json:"documentVersion"`
	Kind            string `json:"kind"`
	DocumentID      string `json:"documentId"`
	Title           string `json:"title,omitempty"`
	PageCount       int    `json:"pageCount"`
	Assets          int    `json:"assets"`
	MediaEntries    int    `json:"mediaEntries"`
	Previews        int    `json:"previews"`
	HasCover        bool   `json:"hasCover"`
	Scope           string `json:"scope"`
	ReadOnly        bool   `json:"readOnly"`
	Reason          string `json:"reason,omitempty"`
	Suggested       string `json:"suggested,omitempty"`
}

func Open(name string) (*Archive, error) {
	abs, e := filepath.Abs(name)
	if e != nil {
		return nil, invalid("/file")
	}
	f, e := openSource(abs)
	if e != nil {
		return nil, Fail("OPEN_FAILED", "/file")
	}
	return OpenFile(f, Desktop())
}
func OpenFile(f *os.File, limits Limits) (*Archive, error) {
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, invalid("/file")
	}
	a, e := OpenReader(f, st.Size(), limits)
	if e != nil {
		f.Close()
		return nil, e
	}
	a.Source = f
	return a, nil
}
func OpenReader(r io.ReaderAt, n int64, l Limits) (*Archive, error) {
	if l.Ratio <= 0 || l.Total <= 0 || l.Entries <= 0 || l.Depth <= 0 || l.Manifest <= 0 || l.Structure <= 0 || l.Resource <= 0 {
		return nil, limit("/limits")
	}
	files, e := checkZIP(r, n, l)
	if e != nil {
		return nil, e
	}
	a := &Archive{Files: files, Limits: l, cache: NewCache(l.Cache)}
	a.Meta, e = a.Object(Manifest)
	if e != nil {
		return nil, e
	}
	if err := a.checkManifest(); err != nil {
		return nil, err
	}
	return a, nil
}
func (a *Archive) Close() error {
	if a != nil && a.cache != nil {
		a.cache.discard()
	}
	if a != nil && a.Source != nil {
		return a.Source.Close()
	}
	return nil
}

var versionNumber = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`)

func (a *Archive) checkManifest() error {
	m := a.Meta
	for _, key := range strings.Fields("format formatVersion documentVersion kind documentId createdWith modifiedWith entry") {
		if str(m[key]) == "" {
			return invalid(Manifest)
		}
	}
	id, e := uuid.Parse(str(m["documentId"]))
	if e != nil || len(str(m["documentId"])) != 36 || id == uuid.Nil || m["format"] != Format || Ext(str(m["kind"])) == "" || m["entry"] != Document || !versionNumber.MatchString(str(m["formatVersion"])) || !versionNumber.MatchString(str(m["documentVersion"])) {
		return invalid(Manifest)
	}
	for _, k := range []string{"pageCount", "assetCount"} {
		if k == "assetCount" && !has(m, k) {
			continue
		}
		v := number(m[k])
		if v < 0 || v > float64(a.Limits.Entries) || v != float64(int(v)) {
			return invalid(Manifest)
		}
	}
	if has(m, "cover") && m["cover"] != Cover {
		return invalid(Manifest)
	}
	if _, ok := m["title"].(string); has(m, "title") && !ok {
		return invalid(Manifest)
	}
	caps := make(map[string]bool)
	for _, k := range []string{"requiredFeatures", "optionalFeatures"} {
		list := array(m[k])
		if list == nil {
			return invalid(Manifest)
		}
		for _, v := range list {
			key := str(v)
			if key == "" || caps[key] {
				return invalid(Manifest)
			}
			caps[key] = true
		}
	}
	index := obj(m["entries"])
	if index == nil || has(index, Manifest) || !has(index, Document) {
		return invalid(Manifest)
	}
	if len(index) > a.Limits.Entries {
		return limit(Manifest)
	}
	for name, v := range index {
		if !safeName(name) {
			return unsafePath()
		}
		f := a.Files[name]
		if f == nil && preview(name) {
			continue
		}
		if f == nil {
			continue
		} // Classified when reading the index. Allows explicit salvage.
		item := obj(v)
		if !preview(name) && (number(item["size"]) < 0 || number(item["size"]) > float64(a.Limits.size(name)) || !digestPattern.MatchString(str(item["sha256"]))) {
			return badDigest(name)
		}
		if strings.HasPrefix(name, "extensions/") {
			ns := strings.Split(name, "/")[1]
			if !(caps[ns] || caps["x-"+ns] || caps["extension:"+ns]) {
				return invalid(name)
			}
		}
	}
	for name := range a.Files {
		if name != Manifest && !has(index, name) {
			return invalid(name)
		}
	}
	return nil
}
func (a *Archive) compatible() error {
	if !strings.HasPrefix(str(a.Meta["formatVersion"]), "1.") || str(a.Meta["documentVersion"]) != Model {
		return Fail("UNSUPPORTED_VERSION", Manifest)
	}
	if !Supported(array(a.Meta["requiredFeatures"])) {
		return Fail("UNSUPPORTED_FEATURE", Manifest)
	}
	return nil
}
func (a *Archive) CheckKind(name string) error {
	if err := a.compatible(); err != nil {
		return err
	}
	if k := str(a.Meta["kind"]); Kind(name) != k {
		return Fail("KIND_MISMATCH", Manifest, k, Ext(k))
	}
	return nil
}
func (a *Archive) Info(name string) Info {
	m := a.Meta
	r := Info{Format: Format, FormatVersion: str(m["formatVersion"]), DocumentVersion: str(m["documentVersion"]), Kind: str(m["kind"]), DocumentID: str(m["documentId"]), Title: str(m["title"]), PageCount: int(number(m["pageCount"])), Scope: "manifest"}
	for n := range a.Files {
		if preview(n) {
			r.Previews++
		}
		if strings.HasPrefix(n, "assets/") {
			r.MediaEntries++
		}
	}
	r.Assets = r.MediaEntries
	if has(m, "assetCount") {
		r.Assets = int(number(m["assetCount"]))
	}
	r.HasCover = len(a.Cover()) > 0
	if e := a.CheckKind(name); e != nil {
		r.ReadOnly = true
		r.Reason = e.(*Error).Code
		if Is(e, "KIND_MISMATCH") {
			r.Suggested = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)) + Ext(r.Kind)
		}
	}
	return r
}
func (a *Archive) Cover() []byte {
	if a.Meta["cover"] != Cover {
		return nil
	}
	return a.Preview(Cover)
}
func (a *Archive) Preview(name string) []byte {
	if !preview(name) || a.Files[name] == nil {
		return nil
	}
	p, e := a.Bytes(name)
	if e != nil {
		return nil
	}
	maxSize := 384
	if name == Cover {
		maxSize = 1280
	}
	c, e := webp.DecodeConfig(bytes.NewReader(p))
	if e != nil || c.Width < 1 || c.Height < 1 || max(c.Width, c.Height) > maxSize {
		return nil
	}
	if _, err := webp.Decode(bytes.NewReader(p)); err != nil {
		return nil
	}
	return p
}
func (a *Archive) digest(name string) string { return str(obj(obj(a.Meta["entries"])[name])["sha256"]) }
func (a *Archive) Stream(name string, w io.Writer) error {
	f := a.Files[name]
	if f == nil {
		return Fail("MISSING_DEPENDENCY", name)
	}
	if f.UncompressedSize64 > uint64(a.Limits.size(name)) {
		return limit(name)
	}
	if w == io.Discard && a.snapshot != nil && a.snapshot.has(a, name) {
		return nil
	}
	r, e := f.Open()
	if e != nil {
		return badDigest(name)
	}
	defer r.Close()
	sum := sha256.New()
	n, e := io.Copy(io.MultiWriter(w, sum), io.LimitReader(r, int64(f.UncompressedSize64)+1))
	if n > int64(f.UncompressedSize64) {
		return limit(name)
	}
	if e != nil || n != int64(f.UncompressedSize64) || name != Manifest && (a.digest(name) != hex.EncodeToString(sum.Sum(nil)) || number(obj(obj(a.Meta["entries"])[name])["size"]) != float64(n)) {
		return badDigest(name)
	}
	if a.snapshot != nil && name != Manifest {
		a.snapshot.remember(a, name)
	}
	return nil
}
func (a *Archive) Bytes(name string) ([]byte, error) {
	return a.readInto(name, new(bytes.Buffer))
}

// readInto lends bytes until this buffer is reused. The archive itself
// never retains scratch space or shares it with concurrent readers.
func (a *Archive) readInto(name string, b *bytes.Buffer) ([]byte, error) {
	b.Reset()
	// checkZIP and the per-kind limits already bound the declared size.
	// Cap the eager allocation for corrupt or very large entries.
	if f := a.Files[name]; f != nil {
		b.Grow(int(min(f.UncompressedSize64, 8<<20)))
	}
	if e := a.Stream(name, b); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func (a *Archive) Object(n string) (Object, error) { return a.object(n, ordinary, new(bytes.Buffer)) }
func (a *Archive) object(n string, at recordField, scratch *bytes.Buffer) (Object, error) {
	b, e := a.readInto(n, scratch)
	if e != nil {
		return nil, e
	}
	columns := strings.HasPrefix(n, "scenes/") && numbered.MatchString(n) && slices.Contains(array(a.Meta["requiredFeatures"]), Storage)
	mutable := at != sceneField
	if columns {
		at = sceneField
	}
	x, e := decodeRecord(b, a.Limits.Depth, at, columns, mutable)
	if Is(e, "LIMIT_EXCEEDED") {
		return nil, limit(n)
	}
	if e != nil || obj(x) == nil {
		return nil, invalid(n)
	}
	return obj(x), nil
}
func (a *Archive) Verify() error {
	if e := a.ReadIndex(); e != nil {
		return e
	}
	for _, n := range slices.Sorted(maps.Keys(obj(a.Meta["entries"]))) {
		if !preview(n) {
			if e := a.Stream(n, io.Discard); e != nil {
				return e
			}
		}
	}
	return nil
}
func Sum(b []byte) string          { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func mediaPath(hash string) string { return "assets/sha256/" + hash[:2] + "/" + hash }
