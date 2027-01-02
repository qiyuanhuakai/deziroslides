package dzs

import (
	"bytes"
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// Keep byte digests for conflict detection and normalized JSON digests for
// change detection. Even hand-formatted files survive an unrelated edit.
type gitBaseline struct {
	dir            os.FileInfo
	raw, canonical map[string]string
}

func gitDigest(v Object) (string, error) {
	var buf bytes.Buffer
	if err := pretty(&buf, v); err != nil {
		return "", err
	}
	return Sum(buf.Bytes()), nil
}

// SaveGit prepares a delta without an intermediate archive or preview cache.
// The returned baseline belongs to the snapshot being committed, never to
// the active editor's previous Package.
func (p *Package) SaveGit(ctx context.Context, t Transaction, d Object) error {
	old := p.git
	if old == nil || t.Expected == nil || !t.Expected.Exists() || t.Commit == nil {
		return invalid("/source")
	}
	dir, err := gitDirectory(t.Path)
	if err != nil {
		return err
	}
	items, b, err := p.plan(ctx, d)
	if err != nil {
		return err
	}
	m, err := Unmarshal(b, Desktop().Depth)
	if err != nil {
		return err
	}
	index, records, err := makeIndex(d, *p)
	if err != nil {
		return err
	}
	next := &gitBaseline{dir: old.dir, raw: map[string]string{}, canonical: map[string]string{}}
	changes := map[string][]byte{}
	budget := Desktop().Total
	add := func(n string, data []byte, hash string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if n == "" {
			if int64(len(data)) > Desktop().Structure*4 {
				return limit("/source")
			}
		} else {
			if !treeName(n, true) || next.raw[n] != "" {
				return unsafePath()
			}
			budget -= int64(len(data))
			if int64(len(data)) > Desktop().size(n) || budget < 0 || len(next.raw) >= Desktop().Entries {
				return limit(n)
			}
			next.raw[n] = hash
		}
		if old.raw[n] != hash {
			changes[n] = data
		}
		return nil
	}
	emit := func(n string, v Object) error {
		var buf bytes.Buffer
		if e := pretty(&buf, v); e != nil {
			return e
		}
		hash := Sum(buf.Bytes())
		next.canonical[n] = hash
		if hash == old.canonical[n] {
			if n == "" {
				return nil
			}
			hash = old.raw[n]
		} else if _, e := ReadJSON(buf.Bytes()); e != nil {
			return e
		}
		return add(n, buf.Bytes(), hash)
	}
	source, err := splitGit(obj(m), index, func(row Object) (Object, error) { return records[str(row["path"])], nil }, emit, func(n string, data []byte) error { return add(n, data, Sum(data)) })
	if err != nil {
		return err
	}
	if err = emit("", source); err != nil {
		return err
	}
	for _, it := range items {
		if !mediaName.MatchString(it.name) && !extensionName.MatchString(it.name) {
			continue
		}
		data := it.raw
		if it.blob != nil {
			var buf bytes.Buffer
			if err := it.blob.Stream(stream{ctx, &buf}); err != nil {
				return err
			}
			data = buf.Bytes()
		}
		if data == nil {
			data = []byte{}
		}
		if Sum(data) != it.hash {
			return badDigest(it.name)
		}
		if err = add(it.name, data, it.hash); err != nil {
			return err
		}
	}
	for n := range old.raw {
		if next.raw[n] == "" {
			changes[n] = nil
		}
	}
	p.git, p.Meta, p.Index, p.Entry = next, obj(m), index, obj(index["entryPoint"])
	return old.commit(ctx, t, dir, changes)
}

// CheckGitSource compares every tracked input with the tree read at open.
// The entry point alone does not change on most page and asset edits.
func (p Package) CheckGitSource(ctx context.Context, entry string) error {
	if p.git == nil {
		return Fail("CONFLICT", "/tree")
	}
	dir, err := gitDirectory(entry)
	if err != nil {
		return err
	}
	root, err := treeRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return p.git.verify(ctx, root)
}

func (g *gitBaseline) verify(ctx context.Context, root *os.Root) error {
	info, e := root.Stat(".")
	if e != nil || !os.SameFile(info, g.dir) {
		return Fail("CONFLICT", "/directory")
	}
	count := 0
	err := fs.WalkDir(root.FS(), ".", func(n string, d fs.DirEntry, e error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e != nil || d.Type()&os.ModeSymlink != 0 || strings.Count(n, "/") > 60 {
			return unsafePath()
		}
		if d.IsDir() {
			return nil
		}
		if g.raw[n] == "" || !d.Type().IsRegular() {
			return Fail("CONFLICT", "/tree")
		}
		f, err := root.Open(filepath.FromSlash(n))
		if err != nil {
			return Fail("CONFLICT", n)
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || !uniqueFile(f, st) || st.Size() > Desktop().size(n) {
			return unsafePath()
		}
		stamp, err := Stamp(f)
		if err != nil || stamp.Digest != g.raw[n] {
			return Fail("CONFLICT", n)
		}
		count++
		return nil
	})
	if err != nil {
		return err
	}
	if count != len(g.raw) {
		return Fail("CONFLICT", "/tree")
	}
	return nil
}

type gitChange struct {
	name, path, temp, backup string
	before                   Fingerprint
}

func (g *gitBaseline) commit(ctx context.Context, t Transaction, dir string, changes map[string][]byte) error {
	parent, e := os.OpenRoot(filepath.Dir(t.Path))
	if e != nil {
		return unsafePath()
	}
	defer parent.Close()
	root, e := treeRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	entry, folder := filepath.Base(t.Path), filepath.Base(dir)
	stage := ".dzs-save-" + uuid.NewString()
	if e = parent.Mkdir(stage, 0700); e != nil {
		return writeFailed(e)
	}
	var batch []gitChange
	// A failed rollback must leave the original bytes available for recovery.
	keep := false
	cleanup := func() {
		if keep {
			return
		}
		for _, c := range batch {
			if c.temp != "" {
				_ = parent.Remove(c.temp)
			}
			_ = parent.Remove(c.backup)
		}
		_ = parent.Remove(stage)
		keep = true
	}
	defer cleanup()
	names := slices.Sorted(maps.Keys(changes))
	if len(names) > 0 && names[0] == "" {
		names = append(names[1:], "")
	} // entry last
	for i, n := range names {
		if e = ctx.Err(); e != nil {
			return e
		}
		path := entry
		if n != "" {
			path = filepath.Join(folder, filepath.FromSlash(n))
		}
		base := filepath.Join(stage, strconv.Itoa(i))
		c := gitChange{name: n, path: path, backup: base + ".old"}
		data := changes[n]
		if data != nil {
			c.temp = base + ".new"
		}
		batch = append(batch, c)
		if data == nil {
			continue
		}
		f, err := parent.OpenFile(c.temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return writeFailed(err)
		}
		_, err = f.Write(data)
		if err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return writeFailed(err)
		}
	}
	return t.Commit(func() (Fingerprint, error) {
		publishMu.Lock()
		defer publishMu.Unlock()
		var zero Fingerprint
		lock, err := openSource(t.Path)
		if err != nil {
			return zero, Fail("CONFLICT", "/source")
		}
		defer lock.Close()
		defer cleanup()
		if !lockExisting(lock) {
			return zero, Fail("CONFLICT", "/file/busy")
		}
		info, err := lock.Stat()
		if err != nil || !uniqueFile(lock, info) {
			return zero, unsafePath()
		}
		current, err := fingerprint(parent, entry)
		if err != nil || !current.Equal(*t.Expected) {
			return zero, Fail("CONFLICT", "/source")
		}
		attached, err := parent.Lstat(folder)
		if err != nil || !attached.IsDir() || !os.SameFile(attached, g.dir) {
			return zero, unsafePath()
		}
		if err = g.verify(ctx, root); err != nil {
			return zero, err
		}
		// Back up only files we will replace or delete. New files are published
		// with create-exclusive links, never by overwriting an unexpected file.
		for i := range batch {
			c := &batch[i]
			if c.name != "" {
				if err = checkTreePath(root, c.name, true, true); err != nil {
					return zero, err
				}
			}
			c.before, err = fingerprint(parent, c.path)
			if err != nil || c.name == "" && !c.before.Equal(current) || c.name != "" && c.before.Digest != g.raw[c.name] {
				return zero, Fail("CONFLICT", "/tree")
			}
			if c.before.Exists() {
				if err = parent.Link(c.path, c.backup); err != nil {
					return zero, writeFailed(err)
				}
			}
		}
		done := 0
		rollback := func(cause error) (Fingerprint, error) {
			for _, c := range slices.Backward(batch[:done]) {
				var e error
				if c.before.Exists() {
					e = parent.Rename(c.backup, c.path)
				} else {
					e = parent.Remove(c.path)
				}
				if e != nil {
					keep = true
				}
			}
			if keep {
				return zero, Fail("WRITE_FAILED", "/rollback")
			}
			return zero, cause
		}
		for _, c := range batch {
			if err = ctx.Err(); err != nil {
				return rollback(err)
			}
			actual, err := fingerprint(parent, c.path)
			if err != nil || !actual.Equal(c.before) {
				return rollback(Fail("CONFLICT", "/tree"))
			}
			switch {
			case c.temp == "":
				err = parent.Remove(c.path)
			case c.before.Exists():
				err = parent.Rename(c.temp, c.path)
			default:
				err = parent.Link(c.temp, c.path)
			}
			if err != nil {
				return rollback(writeFailed(err))
			}
			done++
		}
		stamp, err := fingerprint(parent, entry)
		want := current.Digest
		if data, ok := changes[""]; ok {
			want = Sum(data)
		}
		if err != nil || !stamp.Exists() || stamp.Digest != want {
			return rollback(Fail("CONFLICT", "/source"))
		}
		return stamp, nil
	})
}
