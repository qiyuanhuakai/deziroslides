package dzs

import (
	"container/list"
	"encoding/base64"
	"io"
	"sync"
)

// Cache owns only raw, verified bytes. Leases pin visible entries until the
// last consumer releases them. Large movies can bypass it through Stream.
type Cache struct {
	mu           sync.Mutex
	lru          list.List
	index        map[string]*list.Element
	bytes, limit int64
}
type cached struct {
	key  string
	data []byte
	refs int
}

func NewCache(n int64) *Cache { return &Cache{limit: n, index: map[string]*list.Element{}} }
func (c *Cache) Size() int64  { c.mu.Lock(); defer c.mu.Unlock(); return c.bytes }
func (c *Cache) trim() {
	for el := c.lru.Back(); c.bytes > c.limit && el != nil; {
		prev := el.Prev()
		x := el.Value.(*cached)
		if x.refs == 0 {
			c.bytes -= int64(len(x.data))
			delete(c.index, x.key)
			c.lru.Remove(el)
		}
		el = prev
	}
}
func (c *Cache) take(k string, read func() ([]byte, error)) ([]byte, func(), error) {
	c.mu.Lock()
	el := c.index[k]
	if el == nil {
		c.mu.Unlock()
		data, e := read()
		if e != nil {
			return nil, nil, e
		}
		c.mu.Lock()
		if el = c.index[k]; el == nil {
			el = c.lru.PushFront(&cached{key: k, data: data})
			c.index[k] = el
			c.bytes += int64(len(data))
		}
	}
	x := el.Value.(*cached)
	x.refs++
	c.lru.MoveToFront(el)
	c.trim()
	c.mu.Unlock()
	return x.data, sync.OnceFunc(func() { c.mu.Lock(); defer c.mu.Unlock(); x.refs--; c.trim() }), nil
}

type Blob struct {
	archive *Archive
	name    string
}

func (b *Blob) Path() string   { return b.name }
func (b *Blob) Digest() string { return b.archive.digest(b.name) }
func (b *Blob) Size() int64 {
	if f := b.archive.Files[b.name]; f != nil {
		return int64(f.UncompressedSize64)
	}
	return 0
}
func (b *Blob) Acquire() ([]byte, func(), error) {
	return b.archive.cache.take(b.name, func() ([]byte, error) { return b.archive.Bytes(b.name) })
}
func (b *Blob) Stream(w io.Writer) error { return b.archive.Stream(b.name, w) }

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
