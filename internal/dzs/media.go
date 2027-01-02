package dzs

import (
	"bytes"
	"encoding/base64"
	"io"
	"runtime"

	"github.com/qiyuanhuakai/deziroslides/internal/resource"
)

// Cache owns only raw, verified bytes. Leases pin visible entries until the
// last consumer releases them. Large movies can bypass it through Stream.
type Cache struct {
	owner resource.Scope
	limit int64
}

func NewCache(n int64) *Cache {
	c := &Cache{owner: resource.NewScope(), limit: n}
	runtime.AddCleanup(c, resource.Shared.Forget, c.owner)
	return c
}
func (c *Cache) Size() int64 {
	_, size := resource.Shared.Measure(c.owner, resource.Encoded)
	runtime.KeepAlive(c)
	return size
}
func (c *Cache) take(k string, read func() ([]byte, error)) ([]byte, func(), error) {
	lease, err := resource.Shared.Acquire(resource.Key{Owner: c.owner, Kind: resource.Encoded, ID: k}, 0, func() (any, int64, error) {
		data, err := read()
		return data, int64(len(data)), err
	})
	if err != nil {
		return nil, nil, err
	}
	return lease.Value().([]byte), func() {
		lease.Release()
		if c.limit < resource.Shared.Limit() {
			resource.Shared.TrimScope(c.owner, c.limit)
		}
	}, nil
}

type Blob struct {
	archive *Archive
	name    string
}

// CacheScope separates archive trust boundaries. A matching manifest
// digest alone cannot authorize borrowing pixels from another document.
func (b *Blob) CacheScope() uint64 { return uint64(b.archive.cache.owner) }
func (b *Blob) Path() string       { return b.name }
func (b *Blob) Digest() string     { return b.archive.digest(b.name) }
func (b *Blob) Size() int64 {
	if f := b.archive.Files[b.name]; f != nil {
		return int64(f.UncompressedSize64)
	}
	return 0
}

// Acquire returns read-only bytes until release. A stored entry in an
// immutable snapshot is pinned by the archive and needs no cache copy.
func (b *Blob) Acquire() ([]byte, func(), error) {
	if data, ok := b.snapshotBytes(); ok {
		return data, func() {}, nil
	}
	return b.archive.cache.take(b.name, func() ([]byte, error) {
		if r := b.VerifiedReader(); r != nil {
			data := make([]byte, r.Size())
			if _, err := io.ReadFull(r, data); err != nil {
				return nil, badDigest(b.name)
			}
			return data, nil
		}
		return b.archive.Bytes(b.name)
	})
}
func (b *Blob) Stream(w io.Writer) error {
	if data, ok := b.snapshotBytes(); ok {
		_, err := bytes.NewReader(data).WriteTo(w)
		return err
	}
	if r := b.VerifiedReader(); r != nil {
		_, err := io.CopyN(w, r, r.Size())
		return err
	}
	return b.archive.Stream(b.name, w)
}

// JSON is only materialized at legacy JSON or renderer transport boundaries.
func (b *Blob) MarshalJSON() ([]byte, error) {
	raw, done, e := b.Acquire()
	if e != nil {
		return nil, e
	}
	defer done()
	dst := make([]byte, base64.StdEncoding.EncodedLen(len(raw))+2)
	dst[0] = '"'
	dst[len(dst)-1] = '"'
	base64.StdEncoding.Encode(dst[1:], raw)
	return dst, nil
}
func AssetBytes(record Object) ([]byte, func(), error) {
	if b, ok := record["data"].(*Blob); ok {
		return b.Acquire()
	}
	text, ok := record["data"].(string)
	if !ok || len(text) == 0 {
		return nil, nil, invalid("/assets/data")
	}
	raw, e := base64.StdEncoding.DecodeString(text)
	if e != nil {
		return nil, nil, invalid("/assets/data")
	}
	return raw, func() {}, nil
}

func (c *Cache) discard() { resource.Shared.Forget(c.owner) }
