package dzs

import (
	"archive/zip"
	"bytes"
	"io"
	"sync"
)

// OpenSnapshot borrows one immutable, caller-owned buffer for playback.
// The caller must not modify it while any lazy resources exist. Unlike a
// file or a general ReaderAt, this archive cannot change between decoding
// a record and checking every remaining entry. Never share this information
// with another archive, even one claiming the same checksums.
func OpenSnapshot(data []byte, limits Limits) (*Archive, error) {
	a, err := OpenSnapshotReader(bytes.NewReader(data), int64(len(data)), limits)
	if err == nil {
		a.snapshot.data = data
	}
	return a, err
}

// OpenSnapshotReader is for an immutable backing store outside the Go heap.
// All reads through the last lazy resource must observe the same bytes. Use
// OpenReader for an ordinary file, a shared buffer or any mutable source.
func OpenSnapshotReader(r io.ReaderAt, n int64, limits Limits) (*Archive, error) {
	a, err := OpenReader(r, n, limits)
	if err == nil {
		a.snapshot = &snapshot{source: r, length: n}
	}
	return a, err
}

type snapshot struct {
	source  io.ReaderAt
	length  int64
	data    []byte
	checked sync.Map // entry name -> checkedEntry, only after a full successful Stream
}

type checkedEntry struct {
	file   *zip.File
	size   uint64
	digest string
}

func (s *snapshot) remember(a *Archive, name string) {
	f := a.Files[name]
	s.checked.Store(name, checkedEntry{f, f.UncompressedSize64, a.digest(name)})
}

func (s *snapshot) has(a *Archive, name string) bool {
	value, ok := s.checked.Load(name)
	if !ok {
		return false
	}
	e := value.(checkedEntry)
	return a.Files[name] == e.file && e.file.UncompressedSize64 == e.size &&
		a.digest(name) == e.digest && number(obj(obj(a.Meta["entries"])[name])["size"]) == float64(e.size)
}

// Only stored, already checked media has a direct representation in the
// source. Use the ZIP reader's own offset and bound both length and capacity.
// Compressed media keeps the normal bounded reader and cache path.
func (b *Blob) storedSpan() (int64, int64, bool) {
	a := b.archive
	s := a.snapshot
	if s == nil || !s.has(a, b.name) {
		return 0, 0, false
	}
	f := a.Files[b.name]
	if f.Method != zip.Store || f.CompressedSize64 != f.UncompressedSize64 {
		return 0, 0, false
	}
	off, err := f.DataOffset()
	if err != nil || off < 0 || off > s.length || f.UncompressedSize64 > uint64(s.length-off) {
		return 0, 0, false
	}
	return off, int64(f.UncompressedSize64), true
}

func (b *Blob) snapshotBytes() ([]byte, bool) {
	if s := b.archive.snapshot; s != nil && s.data != nil {
		if off, n, ok := b.storedSpan(); ok {
			end := off + n
			return s.data[off:end:end], true
		}
	}
	return nil, false
}

// VerifiedReader permits bounded seeks in a stored payload only after
// the full ZIP entry and manifest digest were checked on this snapshot.
func (b *Blob) VerifiedReader() *io.SectionReader {
	if off, n, ok := b.storedSpan(); ok {
		return io.NewSectionReader(b.archive.snapshot.source, off, n)
	}
	return nil
}
