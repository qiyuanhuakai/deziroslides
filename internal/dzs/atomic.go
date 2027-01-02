package dzs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/google/uuid"
)

// Fingerprint binds a checked revision to a specific on-disk object. A save
// must compare against the opened baseline, not merely the last stat call.
type Fingerprint struct {
	Size   int64
	Time   int64
	Digest string
	info   os.FileInfo
}

func (p Fingerprint) Exists() bool { return p.info != nil }
func (p Fingerprint) Equal(q Fingerprint) bool {
	if p.Size != q.Size || p.Time != q.Time || p.Digest != q.Digest || p.Exists() != q.Exists() {
		return false
	}
	return !p.Exists() || os.SameFile(p.info, q.info)
}
func Stamp(f *os.File) (Fingerprint, error) {
	before, e := f.Stat()
	if e != nil || !before.Mode().IsRegular() {
		return Fingerprint{}, unsafePath()
	}
	h := sha256.New()
	if n, e := io.Copy(h, io.NewSectionReader(f, 0, before.Size())); e != nil || n != before.Size() {
		return Fingerprint{}, Fail("CONFLICT", "/file")
	}
	st, e := f.Stat()
	if e != nil || st.Size() != before.Size() || !st.ModTime().Equal(before.ModTime()) {
		return Fingerprint{}, Fail("CONFLICT", "/file")
	}
	return Fingerprint{st.Size(), st.ModTime().UnixNano(), hex.EncodeToString(h.Sum(nil)), st}, nil
}
func fingerprint(root *os.Root, base string) (Fingerprint, error) {
	st, e := root.Lstat(base)
	if os.IsNotExist(e) {
		return Fingerprint{}, nil
	}
	if e != nil || !st.Mode().IsRegular() {
		return Fingerprint{}, unsafePath()
	}
	f, e := root.Open(base)
	if e != nil {
		if inUse(e) {
			return Fingerprint{}, Fail("CONFLICT", "/file/busy")
		}
		return Fingerprint{}, Fail("CONFLICT", "/file")
	}
	defer f.Close()
	return Stamp(f)
}
func Baseline(path string) (Fingerprint, error) {
	root, e := os.OpenRoot(filepath.Dir(path))
	if e != nil {
		return Fingerprint{}, Fail("OPEN_FAILED", "/directory")
	}
	defer root.Close()
	return fingerprint(root, filepath.Base(path))
}
func SamePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	x, _ := filepath.Abs(a)
	y, _ := filepath.Abs(b)
	if x == y {
		return true
	}
	u, e := os.Stat(x)
	if e != nil {
		return false
	}
	v, e := os.Stat(y)
	return e == nil && os.SameFile(u, v)
}

type Commit func(swap func() (Fingerprint, error)) error
type Transaction struct {
	Path      string
	Directory os.FileInfo
	Overwrite bool
	Expected  *Fingerprint
	Protect   []string
	Write     func(io.Writer) error
	Validate  func(f *os.File) error
	Commit    Commit
}

// TryExclusive acquires a process-scoped write lock released on Close.
// Index writers use a separate stable file because the index is replaced.
func TryExclusive(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode().IsRegular() && uniqueFile(f, st) && lockExisting(f)
}

var publishMu sync.Mutex

func (t Transaction) Run(ctx context.Context) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	base := filepath.Base(t.Path)
	if !filepath.IsLocal(base) || base == "." || strings.ContainsAny(base, "\\/:") || t.Write == nil {
		return unsafePath()
	}
	for _, p := range t.Protect {
		if SamePath(p, t.Path) {
			return Fail("CONFLICT", "/source")
		}
	}
	root, e := os.OpenRoot(filepath.Dir(t.Path))
	if e != nil {
		return writeFailed(e)
	}
	defer root.Close()
	if t.Directory != nil {
		st, err := root.Stat(".")
		if err != nil || !os.SameFile(st, t.Directory) {
			return unsafePath()
		}
	}
	initial, e := fingerprint(root, base)
	if e != nil {
		return e
	}
	if t.Expected != nil && !initial.Equal(*t.Expected) {
		return Fail("CONFLICT", "/file")
	}
	if initial.Exists() && !t.Overwrite {
		return Fail("CONFLICT", "/destination")
	}
	temp := ".dzs-" + uuid.NewString() + ".tmp"
	f, e := root.OpenFile(temp, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return writeFailed(e)
	}
	defer root.Remove(temp)
	defer f.Close()
	if e = t.Write(stream{ctx, f}); e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var formatError *Error
		if errors.As(e, &formatError) {
			return e
		}
		return writeFailed(e)
	}
	if e = f.Sync(); e != nil {
		return writeFailed(e)
	}
	if e = f.Close(); e != nil {
		return writeFailed(e)
	}
	check, e := root.Open(temp)
	if e != nil {
		return writeFailed(e)
	}
	if t.Validate != nil {
		if e = t.Validate(check); e != nil {
			check.Close()
			return e
		}
	}
	stamp, e := Stamp(check)
	check.Close()
	if e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	commit := t.Commit
	if commit == nil {
		commit = func(swap func() (Fingerprint, error)) error { _, e := swap(); return e }
	}
	return commit(func() (Fingerprint, error) {
		publishMu.Lock()
		defer publishMu.Unlock()
		conflict := func() (Fingerprint, error) { return Fingerprint{}, Fail("CONFLICT", "/file") }
		// A short-lived OS lock serializes independent editor processes across
		// the final check and rename. It is released by the OS even on a crash.
		if initial.Exists() {
			lock, err := openSource(t.Path)
			if err != nil {
				return conflict()
			}
			defer lock.Close()
			if !lockExisting(lock) {
				return Fingerprint{}, Fail("CONFLICT", "/file/busy")
			}
		}
		current, err := fingerprint(root, base)
		if err != nil || !initial.Equal(current) {
			return conflict()
		}
		if err = ctx.Err(); err != nil {
			return Fingerprint{}, err
		}
		staged, err := root.Lstat(temp)
		if err != nil || !os.SameFile(stamp.info, staged) || stamp.Time != staged.ModTime().UnixNano() || stamp.Size != staged.Size() {
			return conflict()
		}
		if !current.Exists() {
			err = root.Link(temp, base)
			if os.IsExist(err) {
				return conflict()
			}
		} else {
			err = root.Rename(temp, base)
		}
		if err != nil {
			return Fingerprint{}, writeFailed(err)
		}
		if dir, err := root.Open("."); err == nil {
			_ = dir.Sync()
			_ = dir.Close()
		}
		return stamp, nil
	})
}
