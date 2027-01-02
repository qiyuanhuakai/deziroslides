// Package dzsp opens, verifies and mounts immutable version-1 DeziroSlides
// packages. It contains no application state, installer or Lua VM. Nothing
// is registered or executed by opening or inspecting a package.
package dzsp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/archivecheck"
)

const (
	MaxArchive    = 128 << 20
	MaxExpanded   = 192 << 20
	MaxFiles      = 4096
	ManifestFile  = "manifest.json"
	ChecksumsFile = "checksums.json"
)

// DataOnly is the default, including the zero value. AllowExtensions only
// permits the host to supply a provider later. It never grants any authority.
type Policy struct{ extensions bool }

func DataOnly() Policy        { return Policy{} }
func AllowExtensions() Policy { return Policy{extensions: true} }

func bad(p, s string) error    { return contract.Error("invalid_package", p, s) }
func budget(p, s string) error { return contract.Error("budget_exceeded", p, s) }
func closed() error            { return contract.Error("closed", "package", "package is closed") }

var safePart = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$")
var reserved = regexp.MustCompile("^(con|prn|aux|nul|com[0-9]|lpt[0-9])([.]|$)")

func safe(name string) bool {
	if len(name) > 512 || !fs.ValidPath(name) || strings.Count(name, "/") > 16 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if !safePart.MatchString(part) || reserved.MatchString(strings.ToLower(part)) || strings.HasSuffix(part, ".") || strings.Contains(part, "..") {
			return false
		}
	}
	return true
}

func limit(name string) int64 {
	switch name {
	case ManifestFile, ChecksumsFile:
		return 1 << 20
	}
	switch path.Ext(name) {
	case ".lua":
		return 256 << 10
	case ".md", ".txt":
		return 2 << 20
	case ".json":
		return 16 << 20
	case ".dzs", ".dzss", ".dzst":
		return 64 << 20
	}
	return 32 << 20
}

var limits = archivecheck.Limits{Entries: MaxFiles, Total: MaxExpanded, RatioThreshold: 4 << 20, Ratio: 500, Directory: 4 << 20, SafeName: safe, Size: limit}

type state struct {
	id       core.Identity
	policy   Policy
	manifest Manifest
	files    map[string][]byte
	hashes   map[string]string
	items    []item
}
type Package struct{ current atomic.Pointer[state] }

func (p *Package) Close() error { p.current.Store(nil); return nil }
func (p *Package) Identity() core.Identity {
	if s := p.current.Load(); s != nil {
		return s.id
	}
	return core.Identity{}
}
func (p *Package) Manifest() (Manifest, error) {
	s := p.current.Load()
	if s == nil {
		return Manifest{}, closed()
	}
	return contract.Copy(s.manifest)
}

// Read returns data by manifest path. There is no fallback to the filesystem.
func (p *Package) Read(name string) ([]byte, error) {
	s := p.current.Load()
	if s == nil {
		return nil, closed()
	}
	b, ok := s.files[name]
	if !ok {
		return nil, bad(name, "missing package file")
	}
	return slices.Clone(b), nil
}
func (p *Package) Describe(id string) (core.Descriptor, error) {
	s := p.current.Load()
	if s == nil {
		return core.Descriptor{}, closed()
	}
	for _, it := range s.items {
		if it.desc.ID == id {
			return contract.Copy(it.desc)
		}
	}
	return core.Descriptor{}, bad(id, "no such export")
}

func Open(r io.ReaderAt, n int64, policy Policy) (*Package, error) {
	return OpenContext(context.Background(), r, n, policy)
}

// Freeze the bounded source before any check. Closing the caller's file is
// safe immediately after return, even if a package is later mounted twice.
func OpenContext(ctx context.Context, r io.ReaderAt, n int64, policy Policy) (*Package, error) {
	if n < 22 || n > MaxArchive || r == nil {
		return nil, bad("archive", "invalid archive size")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw := make([]byte, int(n))
	if k, err := r.ReadAt(raw, 0); k != len(raw) || err != nil && err != io.EOF {
		return nil, bad("archive", "truncated archive")
	}
	return open(ctx, raw, policy)
}
func open(ctx context.Context, raw []byte, policy Policy) (*Package, error) {
	files, err := archivecheck.Open(bytes.NewReader(raw), int64(len(raw)), limits)
	if err != nil {
		return nil, bad("archive", err.Error())
	}
	s := &state{policy: policy, files: make(map[string][]byte, len(files))}
	paths := map[string]bool{}
	for _, name := range contract.Sorted(files) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		canonical := strings.ToLower(name)
		if paths[canonical] {
			return nil, bad(name, "case-insensitive duplicate")
		}
		paths[canonical] = true
		f := files[name]
		r, err := f.Open()
		if err != nil {
			return nil, bad(name, "cannot open entry")
		}
		// An extra byte forces CRC and length checks even for a zero-size member.
		b, err := readSize(ctx, r, int64(f.UncompressedSize64))
		_ = r.Close()
		if err != nil {
			return nil, readError(ctx, name)
		}
		s.files[name] = b
	}
	for name := range paths {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if paths[dir] {
				return nil, bad(name, "file/directory collision")
			}
		}
	}
	if err = contract.Decode(s.files[ChecksumsFile], &s.hashes, 1<<20); err != nil || len(s.hashes) != len(files)-1 {
		return nil, bad(ChecksumsFile, "checksum coverage differs from archive")
	}
	for _, name := range contract.Sorted(files) {
		if name == ChecksumsFile {
			continue
		}
		if s.hashes[name] != contract.Digest(s.files[name]) {
			return nil, bad(name, "missing or invalid checksum")
		}
	}
	s.id.SHA256 = contract.Digest(raw)
	if err := s.check(ctx); err != nil {
		return nil, err
	}
	p := &Package{}
	p.current.Store(s)
	return p, nil
}
func readError(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return bad(name, "cannot read entry, invalid length or CRC")
}
func readSize(ctx context.Context, r io.Reader, n int64) ([]byte, error) {
	b := make([]byte, int(n))
	for start := 0; start < len(b); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := min(len(b), start+128<<10)
		if _, err := io.ReadFull(r, b[start:end]); err != nil {
			return nil, err
		}
		start = end
	}
	var last [1]byte
	if n, err := r.Read(last[:]); n != 0 || err != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	return b, nil
}

func OpenFS(dir fs.FS, p Policy) (*Package, error) {
	raw, err := PackFS(context.Background(), dir)
	if err != nil {
		return nil, err
	}
	return open(context.Background(), raw, p)
}

// PackFS accepts an explicit package directory, including an embedded FS.
// Symlinks are rejected at every level. It never includes neighbouring files.
func PackFS(ctx context.Context, dir fs.FS) ([]byte, error) {
	files := map[string][]byte{}
	total := int64(0)
	visited := 0
	err := fs.WalkDir(dir, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return bad(name, "unreadable source path")
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		visited++
		if visited > 2*MaxFiles {
			return budget(name, "too many paths")
		}
		if d.Type()&fs.ModeSymlink != 0 || name != "." && !safe(name) {
			return bad(name, "unsafe name or link")
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return bad(name, "expected regular file")
		}
		n := info.Size()
		if n < 0 || n > limit(name) || len(files) >= MaxFiles || n > MaxExpanded-total {
			return budget(name, "too many or too large files")
		}
		f, err := dir.Open(name)
		if err != nil {
			return bad(name, "unreadable file")
		}
		b, err := readSize(ctx, f, n)
		_ = f.Close()
		if err != nil {
			return readError(ctx, name)
		}
		total += n
		files[name] = b
		return nil
	})
	if err != nil {
		return nil, err
	}
	return Pack(ctx, files)
}

// Pack is deterministic for identical payloads. It creates checksums.json
// only if absent. An existing, stale checksum list is never silently repaired.
func Pack(ctx context.Context, files map[string][]byte) ([]byte, error) {
	if len(files) < 2 || len(files) > MaxFiles {
		return nil, bad("archive", "invalid file count")
	}
	sums := map[string]string{}
	total := 0
	for _, name := range contract.Sorted(files) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data := files[name]
		if !safe(name) {
			return nil, bad(name, "unsafe path")
		}
		if int64(len(data)) > limit(name) || len(data) > MaxExpanded-total {
			return nil, budget(name, "package size limit")
		}
		total += len(data)
		if name != ChecksumsFile {
			sums[name] = contract.Digest(data)
		}
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	write := func(name string, data []byte) error {
		method := uint16(zip.Deflate)
		if name == ManifestFile || len(data) < 256 || len(data) > 4<<20 && storedMedia(name) {
			method = zip.Store
		}
		h := &zip.FileHeader{Name: name, Method: method}
		h.SetMode(0644)
		part, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		for off := 0; off < len(data); {
			if err = ctx.Err(); err != nil {
				return err
			}
			end := min(len(data), off+128<<10)
			if _, err = part.Write(data[off:end]); err != nil {
				return err
			}
			if out.Len() > MaxArchive {
				return budget(name, "archive limit")
			}
			off = end
		}
		return nil
	}
	if err := write(ManifestFile, files[ManifestFile]); err != nil {
		return nil, err
	}
	for _, name := range contract.Sorted(files) {
		if name != ManifestFile {
			if err := write(name, files[name]); err != nil {
				return nil, err
			}
		}
	}
	if _, ok := files[ChecksumsFile]; !ok {
		raw, _ := json.Marshal(sums)
		if err := write(ChecksumsFile, raw); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	if out.Len() > MaxArchive {
		return nil, budget("archive", "archive size limit")
	}
	p, err := open(ctx, out.Bytes(), DataOnly())
	if err != nil {
		return nil, err
	}
	_ = p.Close()
	return out.Bytes(), nil
}
func storedMedia(name string) bool {
	switch path.Ext(name) {
	case ".webp", ".png", ".jpg", ".jpeg", ".gif", ".dzs", ".dzst", ".dzss":
		return true
	}
	return false
}
