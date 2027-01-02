// Package pkgmanager is the local, application-owned DZSP catalogue.
// Reading it does not create files, inspect the network or start Lua.
package pkgmanager

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"golang.org/x/mod/semver"
)

const (
	indexFile   = "index.json"
	MaxIndex    = 16 << 20
	MaxPackages = 512
	Local       = "local"
	Verified    = "signed-index"
)

type Manager struct {
	Dir          string
	Capabilities []string
}

func User() Manager {
	dir := os.Getenv("DZS_PACKAGE_DIR")
	if dir == "" {
		if base, err := os.UserConfigDir(); err == nil {
			dir = filepath.Join(base, "DeziroSlides", "packages")
		}
	}
	return Manager{Dir: dir, Capabilities: HostCapabilities()}
}
func HostCapabilities() []string {
	a := core.Capabilities()
	if Enabled("generator") {
		a = append(a, dzsp.GeneratorAPI)
	}
	if Enabled("playback") {
		a = append(a, reaction.Capability)
	}
	return a
}
func Enabled(role string) bool {
	off := func(k string) bool {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(k))) {
		case "1", "true", "yes", "on":
			return true
		}
		return false
	}
	if off("DZS_DISABLE_LUA") {
		return false
	}
	switch role {
	case "generator":
		return !off("DZS_DISABLE_GENERATORS")
	case "authoring":
		return !off("DZS_DISABLE_AUTHORING")
	case "playback":
		return !off("DZS_DISABLE_PLAYBACK_LUA")
	}
	return false
}

type Entry struct {
	Playback    string            `json:"playback,omitempty"`
	ID          string            `json:"id"`
	Kind        string            `json:"kind"`
	Name        map[string]string `json:"name"`
	Description string            `json:"description,omitempty"`
	Keywords    []string          `json:"keywords,omitempty"`
	Requires    []string          `json:"requires,omitempty"`
	Fields      []string          `json:"inputs,omitempty"`
	Output      string            `json:"output"`
	Portability string            `json:"portability"`
	Preview     bool              `json:"preview"`
	Sample      bool              `json:"sample,omitempty"`
	Guide       bool              `json:"guide"`
}
type Record struct {
	Package      core.Identity     `json:"package"`
	Name         map[string]string `json:"display_name"`
	Source       string            `json:"source"`
	Requires     []string          `json:"requires,omitempty"`
	Dependencies []dzsp.Dependency `json:"dependencies,omitempty"`
	Exports      []Entry           `json:"exports"`
	Bytes        int               `json:"bytes"`
}
type Index struct {
	Format   string   `json:"format"`
	Packages []Record `json:"packages"`
}

func (i Index) Revision() string { s, _ := contract.Hash(i); return s }
func (r Record) meta() dzsp.IndexEntry {
	return dzsp.IndexEntry{Package: r.Package, Dependencies: r.Dependencies}
}
func (i Index) candidates() []dzsp.IndexEntry {
	c := make([]dzsp.IndexEntry, len(i.Packages))
	for n, r := range i.Packages {
		c[n] = r.meta()
	}
	return c
}
func (i Index) find(id string, version string) (Record, bool) {
	for _, r := range i.Packages {
		if id == r.Package.ID && (version == "" || version == r.Package.Version) {
			return r, true
		}
	}
	return Record{}, false
}
func (i Index) Find(id string) (Record, error) {
	key, ver, at := strings.Cut(id, "@")
	if !core.PackageID(key) || at && !core.Version(ver) {
		return Record{}, contract.Error("invalid_input", id, "expected package ID or ID@version")
	}
	r, ok := i.find(key, ver)
	if !ok {
		return Record{}, missing(id)
	}
	return r, nil
}
func missing(id string) error {
	e := contract.Error("missing_dependency", id, "package or export unavailable")
	e.Hint = "install the matching package to rebuild, or keep using the saved result"
	return e
}
func less(a, b Record) int {
	if c := strings.Compare(a.Package.ID, b.Package.ID); c != 0 {
		return c
	}
	av, bv := "v"+a.Package.Version, "v"+b.Package.Version
	ap, bp := semver.Prerelease(av), semver.Prerelease(bv)
	if (ap == "") != (bp == "") {
		if ap == "" {
			return -1
		}
		return 1
	}
	if c := semver.Compare(bv, av); c != 0 {
		return c
	}
	return strings.Compare(av, bv)
}

func checkedFile(path string, limit int) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() < 0 || st.Size() > int64(limit) {
		return nil, contract.Error("invalid_package", "file", "invalid package file or size")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !os.SameFile(st, info) {
		return nil, contract.Error("source_changed", "file", "source changed during opening")
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || int64(len(b)) != st.Size() {
		return nil, contract.Error("source_changed", "file", "incomplete read or changed source")
	}
	return b, nil
}
func ReadFile(path string) ([]byte, error) { return checkedFile(path, dzsp.MaxArchive) }

func (m Manager) location() (string, error) {
	if m.Dir == "" || !filepath.IsAbs(m.Dir) {
		return "", contract.Error("invalid_input", "packages", "expected absolute package directory")
	}
	if st, err := os.Lstat(m.Dir); err != nil {
		if !os.IsNotExist(err) {
			return "", err
		}
	} else if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", contract.Error("invalid_input", "packages", "invalid package directory")
	}
	return filepath.Join(m.Dir, indexFile), nil
}
func (m Manager) List() (Index, error) {
	idx := Index{Format: "dzsp.index.v1", Packages: []Record{}}
	p, err := m.location()
	if err != nil {
		return Index{}, err
	}
	raw, err := checkedFile(p, MaxIndex)
	if errors.Is(err, os.ErrNotExist) {
		return idx, nil
	}
	if err != nil {
		return Index{}, err
	}
	var in Index
	if contract.Decode(raw, &in, MaxIndex) != nil || in.Format != idx.Format || len(in.Packages) > MaxPackages || !slices.IsSortedFunc(in.Packages, less) {
		return Index{}, contract.Error("invalid_package", "index", "invalid package catalogue")
	}
	for i, r := range in.Packages {
		if !r.Package.Valid() || r.Source != Local && r.Source != Verified || r.Bytes <= 0 || r.Bytes > dzsp.MaxArchive || i > 0 && less(r, in.Packages[i-1]) == 0 || len(r.Exports) == 0 || len(r.Exports) > 1024 {
			return Index{}, contract.Error("invalid_package", "index", "invalid package record")
		}
		for _, x := range r.Exports {
			if !contract.Key(x.ID) || !core.Kind(x.Kind) {
				return Index{}, contract.Error("invalid_package", "index", "invalid export record")
			}
		}
	}
	return in, nil
}

type Summary struct {
	Ref     string        `json:"ref"`
	Package core.Identity `json:"package"`
	Source  string        `json:"source"`
	Export  Entry         `json:"export"`
	State   string        `json:"state"`
	Missing []string      `json:"missing,omitempty"`
}
type Filter struct {
	Query      string
	Kind       string
	Input      string
	Capability string
	Limit      int
	Versions   bool
}

func (m Manager) Search(ctx context.Context, f Filter) ([]Summary, error) {
	i, err := m.List()
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	terms := strings.Fields(strings.ToLower(f.Query))
	if len(terms) > 32 || len(f.Query) > 2048 {
		return nil, contract.Error("invalid_input", "query", "query too long")
	}
	result := []Summary{}
	previous := ""
	for _, r := range i.Packages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !f.Versions && r.Package.ID == previous {
			continue
		}
		previous = r.Package.ID
		for _, x := range r.Exports {
			if f.Kind != "" && x.Kind != f.Kind || f.Input != "" && !slices.Contains(x.Fields, f.Input) || f.Capability != "" && !slices.Contains(x.Requires, f.Capability) && !slices.Contains(r.Requires, f.Capability) {
				continue
			}
			if !r.Matches(x, terms) {
				continue
			}
			h := Summary{Ref: r.Package.ID + "/" + x.ID, Package: r.Package, Source: r.Source, Export: x, State: "available"}
			if f.Versions {
				h.Ref = r.Package.ID + "@" + r.Package.Version + "/" + x.ID
			}
			if h.Missing = core.Missing(append(slices.Clone(r.Requires), x.Requires...), m.Capabilities); len(h.Missing) > 0 {
				h.State = "unsupported_capability"
			} else if x.Kind == "generator" || x.Kind == "handler" {
				h.State = "authorization_required"
			}
			result = append(result, h)
			if len(result) == limit {
				return result, nil
			}
		}
	}
	return result, nil
}
func describe(p *dzsp.Package, bytes int, src string) (Record, error) {
	v, err := p.Manifest()
	if err != nil {
		return Record{}, err
	}
	r := Record{Package: p.Identity(), Source: src, Name: v.Name, Dependencies: v.Dependencies, Requires: v.Requires.Capabilities, Bytes: bytes}
	for _, meta := range v.Exports {
		d, err := p.Describe(meta.ID)
		if err != nil {
			return Record{}, err
		}
		r.Exports = append(r.Exports, Entry{ID: d.ID, Kind: d.Kind, Playback: meta.Playback, Name: d.Name, Description: d.Description, Keywords: d.Keywords, Requires: d.Requires, Fields: contract.Sorted(d.Input.Properties), Output: d.Output, Portability: d.Portability, Preview: meta.Preview != "", Sample: meta.Sample != "", Guide: meta.Guide != ""})
	}
	return r, nil
}
func compactIndex(i Index) ([]byte, error) {
	if len(i.Packages) <= MaxPackages {
		b, err := json.Marshal(i)
		if err == nil && len(b) <= MaxIndex {
			return b, nil
		}
	}
	return nil, contract.Error("budget_exceeded", "index", "local package catalogue size limit")
}

// Matches compares the same localized names, capabilities and fields for
// both incremental UI filtering and CLI search. Terms must be lower-case.
func (r Record) Matches(x Entry, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	words := []string{r.Package.ID, x.ID, x.Description, x.Kind, x.Output}
	for _, n := range r.Name {
		words = append(words, n)
	}
	for _, n := range x.Name {
		words = append(words, n)
	}
	for _, arr := range [][]string{x.Keywords, x.Requires, r.Requires, x.Fields} {
		words = append(words, arr...)
	}
	hay := strings.ToLower(strings.Join(words, " "))
	return !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(hay, term) })
}
