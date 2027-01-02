package pkgmanager

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func (m Manager) blob(id core.Identity) string {
	return filepath.Join(m.Dir, "payload-"+id.SHA256+".dzsp")
}

func (m Manager) Verify(ctx context.Context, data []byte) (Record, error) {
	p, err := dzsp.OpenContext(ctx, bytes.NewReader(data), int64(len(data)), dzsp.DataOnly())
	if err != nil {
		return Record{}, err
	}
	defer p.Close()
	return describe(p, len(data), Local)
}

// A Session is a frozen, verified set of package bytes. No directory handle
// or mutable path is used while building. In-flight work can complete even
// if another process removes the package from the catalogue.
type Session struct {
	Package  *dzsp.Package
	Options  dzsp.Options
	Record   Record
	Revision string
}

func (s *Session) Close() error {
	if s.Package != nil {
		_ = s.Package.Close()
	}
	for _, p := range s.Options.Dependencies {
		_ = p.Close()
	}
	return nil
}
func (s *Session) Mount(ctx context.Context, e *core.Engine, executor dzsp.Executor, scope string, g []dzsp.Grant) (*core.Mount, error) {
	opts := s.Options
	opts.Scope = scope
	opts.Grants = g
	opts.Executor = executor
	if !Enabled("generator") {
		opts.Executor = nil
	}
	return dzsp.Mount(ctx, e, s.Package, opts)
}

func (m Manager) checked(ctx context.Context, idx Index, id core.Identity, policy dzsp.Policy) (*dzsp.Package, error) {
	expected, ok := idx.find(id.ID, id.Version)
	if !ok || expected.Package != id {
		return nil, missing(id.ID)
	}
	if miss := core.Missing(expected.Requires, m.Capabilities); len(miss) > 0 {
		return nil, core.NotSupported(id.ID, miss)
	}
	path := m.blob(id)
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() != int64(expected.Bytes) {
		return nil, missing(id.ID)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, missing(id.ID)
	}
	defer f.Close()
	p, err := dzsp.OpenContext(ctx, f, st.Size(), policy)
	if err != nil {
		return nil, err
	}
	actual, err := describe(p, expected.Bytes, expected.Source)
	if err != nil {
		p.Close()
		return nil, err
	}
	a, _ := contract.Hash(actual)
	b, _ := contract.Hash(expected)
	if a != b || p.Identity() != id {
		p.Close()
		return nil, contract.Error("source_changed", id.ID, "installed payload differs from the locked manifest")
	}
	return p, nil
}
func (m Manager) dependencies(ctx context.Context, idx Index, r Record, lock []core.Identity, s *Session) error {
	pinned, err := dzsp.Select(ctx, r.meta(), idx.candidates(), lock)
	if err != nil {
		return err
	}
	s.Options.Locked = pinned
	size := r.Bytes
	for _, id := range pinned {
		rec, _ := idx.find(id.ID, id.Version)
		size += rec.Bytes
		if size > 256<<20 {
			return contract.Error("budget_exceeded", r.Package.ID, "dependency closure too large")
		}
		p, err := m.checked(ctx, idx, id, dzsp.DataOnly())
		if err != nil {
			return err
		}
		s.Options.Dependencies = append(s.Options.Dependencies, p)
	}
	return nil
}

func Split(ref string) (string, string, error) {
	pkg, id, ok := strings.Cut(ref, "/")
	if !ok || !contract.Key(id) {
		return "", "", contract.Error("invalid_input", "ref", "expected package/export")
	}
	return pkg, id, nil
}

func (m Manager) Open(ctx context.Context, key string, lock []core.Identity, policy dzsp.Policy) (*Session, error) {
	idx, err := m.List()
	if err != nil {
		return nil, err
	}
	r, err := idx.Find(key)
	if err != nil {
		return nil, err
	}
	p, err := m.checked(ctx, idx, r.Package, policy)
	if err != nil {
		return nil, err
	}
	s := &Session{Package: p, Record: r, Revision: idx.Revision()}
	if err = m.dependencies(ctx, idx, r, lock, s); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}
func (m Manager) OpenLocked(ctx context.Context, origin core.Origin, policy dzsp.Policy) (*Session, error) {
	if !origin.Package.Valid() {
		return nil, missing(origin.Package.ID)
	}
	s, err := m.Open(ctx, origin.Package.ID+"@"+origin.Package.Version, append([]core.Identity{}, origin.Dependencies...), policy)
	if err != nil {
		return nil, err
	}
	if s.Package.Identity() != origin.Package {
		s.Close()
		return nil, contract.Error("source_changed", origin.Package.ID, "package digest differs from the saved reference")
	}
	return s, nil
}

type Detail struct {
	Descriptor core.Descriptor `json:"descriptor"`
	Source     string          `json:"source"`
	Revision   string          `json:"revision"`
	Guide      string          `json:"untrusted_guide,omitempty"`
	State      string          `json:"state"`
}

func (m Manager) Inspect(ctx context.Context, ref string, guide bool) (Detail, error) {
	id, x, err := Split(ref)
	if err != nil {
		return Detail{}, err
	}
	s, err := m.Open(ctx, id, nil, dzsp.DataOnly())
	if err != nil {
		return Detail{}, err
	}
	defer s.Close()
	d, err := s.Package.Describe(x)
	if err != nil {
		return Detail{}, missing(ref)
	}
	d.Dependencies = s.Options.Locked
	info := Detail{Descriptor: d, Source: s.Record.Source, Revision: s.Revision, State: "available"}
	if miss := core.Missing(d.Requires, m.Capabilities); len(miss) > 0 {
		info.State = "unsupported_capability"
		info.Descriptor.Unavailable = core.NotSupported(ref, miss)
	} else if d.Kind == "generator" || d.Kind == "handler" {
		info.State = "authorization_required"
	}
	if guide {
		manifest, _ := s.Package.Manifest()
		for _, meta := range manifest.Exports {
			if meta.ID == x && meta.Guide != "" {
				b, err := s.Package.Read(meta.Guide)
				if err != nil {
					return Detail{}, err
				}
				if len(b) > 128<<10 {
					return Detail{}, contract.Error("budget_exceeded", x, "guide is too large")
				}
				info.Guide = string(b)
			}
		}
	}
	return info, nil
}

func (m Manager) writer() (*os.File, error) {
	if _, err := m.location(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(m.Dir, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(m.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	lock, err := root.OpenFile("packages.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if !dzs.TryExclusive(lock) {
		lock.Close()
		d := contract.Error("conflict", "packages", "another installation is in progress")
		d.Hint = "refresh the local package list, then retry"
		return nil, d
	}
	return lock, nil
}
func writeBytes(ctx context.Context, dst string, data []byte, replace bool) error {
	t := dzs.Transaction{Path: dst, Overwrite: replace, Write: func(w io.Writer) error { _, err := w.Write(data); return err }}
	return t.Run(ctx)
}
func (m Manager) save(ctx context.Context, i Index) error {
	slices.SortFunc(i.Packages, less)
	b, err := compactIndex(i)
	if err != nil {
		return err
	}
	return writeBytes(ctx, filepath.Join(m.Dir, indexFile), b, true)
}
func conflict(id string) error {
	d := contract.Error("export_conflict", id, "another payload already has this version")
	d.Hint = "keep the current package or publish a different version"
	return d
}

// Install verifies before acquiring the short write lock. Only a completely
// published index makes the new archive visible. No code runs on install.
func (m Manager) Install(ctx context.Context, data []byte) (Record, error) {
	return m.install(ctx, data, Local, nil)
}
func (m Manager) install(ctx context.Context, data []byte, source string, trusted *core.Identity) (Record, error) {
	if len(data) > dzsp.MaxArchive {
		return Record{}, contract.Error("budget_exceeded", "package", "archive too large")
	}
	data = slices.Clone(data)
	r, err := m.Verify(ctx, data)
	if err != nil {
		return Record{}, err
	}
	if trusted != nil && *trusted != r.Package {
		return Record{}, contract.Error("invalid_package", "catalog", "package differs from signed entry")
	}
	r.Source = source
	id := r.Package
	if miss := core.Missing(r.Requires, m.Capabilities); len(miss) > 0 {
		return Record{}, core.NotSupported(id.ID, miss)
	}
	lock, err := m.writer()
	if err != nil {
		return Record{}, err
	}
	defer lock.Close()
	idx, err := m.List()
	if err != nil {
		return Record{}, err
	}
	if previous, ok := idx.find(id.ID, id.Version); ok {
		if previous.Package != id {
			return Record{}, conflict(id.ID)
		}
		if previous.Source == Verified {
			r.Source = Verified
		}
		idx.Packages = slices.DeleteFunc(idx.Packages, func(a Record) bool { return a.Package == id })
	}
	s := &Session{}
	defer s.Close()
	if err = m.dependencies(ctx, idx, r, nil, s); err != nil {
		return Record{}, err
	}
	idx.Packages = append(idx.Packages, r)
	path := m.blob(id)
	fresh := false
	if _, err = os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err = writeBytes(ctx, path, data, false); err != nil {
			return Record{}, err
		}
		fresh = true
	} else if err != nil {
		return Record{}, err
	}
	keep := false
	defer func() {
		// This file was created under our directory lock and is not referenced
		// by the old index. Never remove another installation's preexisting file.
		if fresh && !keep {
			_ = os.Remove(path)
		}
	}()
	if p, err := m.checked(ctx, idx, id, dzsp.DataOnly()); err != nil {
		return Record{}, err
	} else {
		p.Close()
	}
	if err = m.save(ctx, idx); err != nil {
		return Record{}, err
	}
	keep = true
	return r, nil
}

// Remove accepts ID or ID@version. It removes just the selected version.
// It will not break another installed package or touch a user's documents.
func (m Manager) Remove(ctx context.Context, key string) (Record, error) {
	return m.remove(ctx, key, nil)
}
func (m Manager) RemoveExact(ctx context.Context, id core.Identity) (Record, error) {
	return m.remove(ctx, id.ID+"@"+id.Version, &id)
}
func (m Manager) remove(ctx context.Context, key string, expected *core.Identity) (Record, error) {
	lock, err := m.writer()
	if err != nil {
		return Record{}, err
	}
	defer lock.Close()
	idx, err := m.List()
	if err != nil {
		return Record{}, err
	}
	target, err := idx.Find(key)
	if err != nil {
		return Record{}, err
	}
	if expected != nil && target.Package != *expected {
		return Record{}, contract.Error("source_changed", key, "package changed after selection")
	}
	idx.Packages = slices.DeleteFunc(idx.Packages, func(r Record) bool { return r.Package == target.Package })
	candidates := idx.candidates()
	var blocked []string
	for _, r := range idx.Packages {
		if len(r.Dependencies) == 0 {
			continue
		}
		if _, err := dzsp.Select(ctx, r.meta(), candidates, nil); err != nil {
			if ctx.Err() != nil {
				return Record{}, ctx.Err()
			}
			blocked = append(blocked, r.Package.ID+"@"+r.Package.Version)
		}
	}
	if len(blocked) > 0 {
		d := contract.Error("dependency_in_use", key, "cannot remove a required version")
		d.Chain = blocked
		d.Hint = "install another compatible version or explicitly remove the listed dependents first"
		return Record{}, d
	}
	if err = m.save(ctx, idx); err != nil {
		return Record{}, err
	}
	// The contents of open sessions are already frozen. A busy OS file can
	// be retried by the orphan sweep without changing a successful removal.
	m.removePayload(target.Package)
	return target, nil
}

func (m Manager) removePayload(id core.Identity) {
	dst := m.blob(id)
	raw, err := ReadFile(dst)
	if err == nil && contract.Digest(raw) == id.SHA256 {
		_ = os.Remove(dst)
	}
}
