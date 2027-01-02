//go:build js && wasm && !dzs_compiled

package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"runtime/debug"
	"syscall/js"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestLocalReadAt(t *testing.T) {
	raw := make([]byte, 3<<16)
	for i := range raw {
		raw[i] = byte(i ^ (i >> 8) ^ (i >> 14))
	}
	src := js.Global().Get("Uint8Array").New(len(raw))
	js.CopyBytesToJS(src, raw)
	r := &localBuffer{bytes: src, length: int64(len(raw))}
	for _, pos := range []int{15500, 0, 3<<16 - 4, 3 << 16, 1, 90, 1<<16 - 4, 999, 2 << 16} {
		for _, n := range []int{0, 8, 512, 8192, 33011, 76100} {
			buf := make([]byte, n)
			k, e := r.ReadAt(buf, int64(pos))
			if k != min(n, len(raw)-pos) || errors.Is(e, io.EOF) != (k < n) || !bytes.Equal(buf[:k], raw[pos:pos+k]) {
				t.Fatal(pos, n, k, e)
			}
		}
	}
}

func TestOpenLargeFileView(t *testing.T) {
	type O = store.O
	video := append([]byte("\x00\x00\x00\x10ftypisom0000\x00\x00\x00\x10moov00000000\x00\x00\x00\x00mdat"), make([]byte, 4<<20)...)
	poster := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="48" height="32"><rect width="48" height="32" fill="navy"/></svg>`)
	asset := func(k, typ string, b []byte) O {
		return O{"id": k, "mediaType": typ, "digest": dzs.Sum(b), "data": base64.StdEncoding.EncodeToString(b)}
	}
	d := store.NewPresentation()
	d["assets"] = []any{asset("poster", "image/svg+xml", poster), asset("clip", "video/mp4", video)}
	sc := store.Obj(store.List(d["scenes"])[0])
	sc["base"] = O{"elements": []any{O{"id": "demo", "type": "image", "x": 160., "y": 120., "w": 540., "h": 360., "assetId": "poster", "data": O{"videoAssetId": "clip"}}}}
	var w bytes.Buffer
	if e := dzs.New(dzs.Presentation).Write(t.Context(), &w, d); e != nil {
		t.Fatal(e)
	}
	off := bytes.Index(w.Bytes(), video)
	if off < 0 || w.Len() <= 4<<20 {
		t.Fatal("missing stored movie")
	}
	u8 := js.Global().Get("Uint8Array")
	parent := u8.New(w.Len() + 19)
	v := parent.Call("subarray", 9, 9+w.Len())
	js.CopyBytesToJS(v, w.Bytes())
	prior := debug.SetMemoryLimit(-1)
	out, e := run("open", 0, v)
	if debug.SetMemoryLimit(-1) != prior {
		t.Fatal("leaked soft target into playback")
	}
	if e != nil {
		t.Fatal(e)
	}
	p := out.(*opened)
	item := store.Obj(store.Obj(engine.Meta(p.Plan.Plan)["x-assets"])["clip"])
	index, ok := item["data"].(int)
	if !ok {
		t.Fatal("missing public video")
	}
	clip := p.transfer["media"].([]any)[index].(js.Value)
	if clip.Get("byteLength").Int() != len(video) || clip.Get("buffer").Get("byteLength").Int() != len(video) || clip.Get("buffer").Equal(parent.Get("buffer")) {
		t.Fatal("public media retained the input file")
	}
	v.SetIndex(off+16, 73)
	if clip.Index(16).Int() != int(video[16]) {
		t.Fatal("media unexpectedly aliased the file")
	}
	if _, err := run("open", 0, v); err == nil {
		t.Fatal("accepted a modified archive")
	}
	if debug.SetMemoryLimit(-1) != prior {
		t.Fatal("import error did not restore the memory target")
	}
}
