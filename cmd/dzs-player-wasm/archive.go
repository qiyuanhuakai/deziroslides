//go:build js && wasm

package main

import (
	"errors"
	"io"
	"sync"
	"syscall/js"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/webplayer"
)

// The local File is read into a private Uint8Array. Opening it is synchronous:
// until the public projection is detached, no JS file handler runs and no
// other agent can write this ArrayBuffer. Shared buffers take the copy path.
// Rebuild the view to respect byteOffset and avoid overridable subarray methods.
type localBuffer struct {
	bytes  js.Value
	length int64

	// ZIP and media headers can make many very small adjacent reads. Keep
	// those in one bounded window instead of allocating a JS view per field.
	mu         sync.Mutex
	start, end int64
	window     [64 << 10]byte
}

func (r *localBuffer) ReadAt(dst []byte, off int64) (int, error) {
	if off < 0 || off > r.length {
		return 0, io.EOF
	}
	if len(dst) == 0 {
		return 0, nil
	}
	end := min(r.length, off+int64(len(dst)))
	if end <= off {
		return 0, io.EOF
	}
	var n int
	if len(dst) <= len(r.window)/2 {
		r.mu.Lock()
		defer r.mu.Unlock()
		if off < r.start || end > r.end {
			hi := min(r.length, off+int64(len(r.window)))
			r.start = off
			r.end = off + int64(js.CopyBytesToGo(r.window[:], r.bytes.Call("subarray", off, hi)))
		}
		n = copy(dst, r.window[off-r.start:r.end-r.start])
	} else {
		n = js.CopyBytesToGo(dst, r.bytes.Call("subarray", off, end))
	}
	if n != len(dst) {
		return n, io.EOF
	}
	return n, nil
}

func openLocal(data js.Value, size int) (*store.Plan, error) {
	if size > 4<<20 && data.Index(0).Int() == 'P' && data.Index(1).Int() == 'K' {
		b := data.Get("buffer")
		if b.InstanceOf(js.Global().Get("ArrayBuffer")) {
			view := js.Global().Get("Uint8Array").New(b, data.Get("byteOffset"), size)
			return webplayer.OpenSnapshot(&localBuffer{bytes: view, length: int64(size)}, int64(size))
		}
	}
	raw := make([]byte, size)
	if js.CopyBytesToGo(raw, data) != len(raw) {
		return nil, errors.New("TRUNCATED_FILE")
	}
	return webplayer.Open(raw)
}

func copyMovie(asset store.O) (js.Value, error) {
	part, err := store.VerifiedMovie(asset)
	if err != nil || part == nil {
		return js.Undefined(), err
	}
	source, off, n := part.Outer()
	buf, ok := source.(*localBuffer)
	if !ok {
		return js.Undefined(), nil
	}
	// slice allocates an independent array. A subarray would leak the
	// rest of the author archive through its .buffer to a public view.
	clip := buf.bytes.Call("slice", off, off+n)
	if clip.Get("byteLength").Int() != int(n) || clip.Get("buffer").Get("byteLength").Int() != int(n) {
		return js.Undefined(), errors.New("TRUNCATED_FILE")
	}
	return clip, nil
}
