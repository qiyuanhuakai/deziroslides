package dzs

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func sample() Object {
	return Object{"schemaVersion": Model, "meta": Object{"title": "稿 / ✦", "x-project": true}, "sections": []any{Object{"id": "1", "slideIds": []any{"a/甲", "b"}}}, "slides": []any{Object{"id": "a/甲", "sceneId": "s一"}, Object{"id": "b", "sceneId": "s二"}}, "scenes": []any{Object{"id": "s一", "base": Object{"elements": []any{}}, "steps": []any{}}, Object{"id": "s二", "base": Object{"elements": []any{}}, "steps": []any{}}}, "datasets": []any{}}
}
func makeZIP(t *testing.T, p Package, d Object) []byte {
	t.Helper()
	var w bytes.Buffer
	if e := p.Write(t.Context(), &w, d); e != nil {
		t.Fatal(e)
	}
	return w.Bytes()
}
func openZip(t *testing.T, b []byte) *Archive {
	t.Helper()
	a, e := OpenReader(bytes.NewReader(b), int64(len(b)), Desktop())
	if e != nil {
		t.Fatal(e)
	}
	return a
}
func TestWireVectors(t *testing.T) {
	for raw, value := range map[string]any{"80": Object{}, "90": []any{}, "c0": nil, "c2": false, "c3": true, "cdbabe": float64(0xbabe), "a3e69687": "文", "d1ff7f": float64(-129), "e0": float64(-32), "cc80": float64(128), "cb3ff8000000000000": 1.5, "82a16101a162c0": Object{"b": nil, "a": 1.0}, "cf001fffffffffffff": float64(safeInteger), "d3ffe0000000000001": float64(-safeInteger)} {
		b, e := Marshal(value)
		if e != nil || hex.EncodeToString(b) != raw {
			t.Errorf("%s %x %v", raw, b, e)
		}
		result, e := Unmarshal(b, 128)
		if e != nil || !reflect.DeepEqual(result, value) {
			t.Errorf("%v %v", result, e)
		}
	}
	for _, bad := range []string{"80c0", "c1", "d4ff01", "a1ff", "ca7f800000", "cb7ff8000000000000", "81c0c0", "82a16101a16102", "cf0020000000000000", "d3ffdfffffffffffff", "dfdddddddd", "c401ff", strings.Repeat("91", 130) + "c0"} {
		b, _ := hex.DecodeString(bad)
		if _, e := Unmarshal(b, 128); e == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, v := range []any{math.NaN(), math.Inf(1), float64(1 << 53), string([]byte{0xff}), []byte{3}} {
		if _, e := Marshal(v); e == nil {
			t.Error("invalid writer input")
		}
	}
	for _, s := range []string{`{"a":1,"a":1}`, `{} []`, `{"n":9007199254740992}`} {
		if _, e := ReadJSON([]byte(s)); e == nil {
			t.Error(s)
		}
	}
}
func TestIndexAndOpaqueExtensions(t *testing.T) {
	d := sample()
	p := New(Presentation)
	p.Meta = Object{"optionalFeatures": []any{"lab"}, "x-owner": Object{"flags": true}}
	p.Extensions = map[string][]byte{"extensions/lab/payload.bin": {1, 2, 3}}
	p.Index = Object{"x-keep": "yes"}
	encoded := makeZIP(t, p, d)
	a := openZip(t, encoded)
	if e := a.Verify(); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(encoded, makeZIP(t, p, d)) {
		t.Error("unstable")
	}
	if a.Index["x-keep"] != "yes" || a.Files[Manifest].Method != zip.Store || len(a.Files) != 7 || !Is(a.CheckKind("x.dzss"), "KIND_MISMATCH") {
		t.Fatal(a.Info("x.dzss"))
	}
	doc, e := a.Materialize()
	if e != nil || !reflect.DeepEqual(doc, d) {
		t.Fatal(e, doc)
	}
	slices.Reverse(array(doc["slides"]))
	b := openZip(t, makeZIP(t, a.Package(), doc))
	if e = b.Verify(); e != nil {
		t.Fatal(e)
	}
	if b.Meta["documentId"] != p.ID || b.Meta["x-owner"] == nil || b.Index["x-keep"] != "yes" || obj(array(b.Index["slides"])[0])["path"] != "slides/00000002.msgpack" {
		t.Fatal("index mismatch")
	}
	for n := range a.Files {
		if n != Manifest && n != Document && a.digest(n) != b.digest(n) {
			t.Error(n)
		}
	}
}
func TestMediaDedupCache(t *testing.T) {
	d := sample()
	assets := []any{}
	buf := bytes.Repeat([]byte{9}, 5<<20)
	text := base64.StdEncoding.EncodeToString(buf)
	digest := Sum(buf)
	for i := range 30 {
		assets = append(assets, Object{"id": fmt.Sprint(i), "data": text, "mediaType": "image/png", "digest": digest})
	}
	d["assets"] = assets
	a := openZip(t, makeZIP(t, New(Presentation), d))
	a.cache = NewCache(1 << 20)
	doc, e := a.Materialize()
	if e != nil {
		t.Fatal(e)
	}
	if a.cache.Size() != 0 || a.Info("a.dzs").MediaEntries != 1 || len(array(doc["assets"])) != 30 {
		t.Fatal("not lazy or not deduplicated")
	}
	first, release, e := AssetBytes(obj(array(doc["assets"])[0]))
	if e != nil || !bytes.Equal(first, buf) {
		t.Fatal(e)
	}
	_, other, e := AssetBytes(obj(array(doc["assets"])[1]))
	if e != nil {
		t.Fatal(e)
	}
	release()
	if a.cache.Size() != int64(len(buf)) {
		t.Fatal("pinned bytes")
	}
	other()
	if a.cache.Size() != 0 {
		t.Fatal("eviction")
	}
	if e = openZip(t, makeZIP(t, a.Package(), doc)).Verify(); e != nil {
		t.Fatal(e)
	}
}
func TestZipBudgetAndPaths(t *testing.T) {
	raw := makeZIP(t, New(Presentation), sample())
	for _, k := range []string{"../file", "/scenes/a", "c:/manifest.msgpack", "scenes\\..\\file", "scenes/00000000.msgpack", "Extensions/abc/f", "extensions/a//b", "extensions/a/con.txt", "extensions/x/../a", "extensions/x/a.", "extensions/x/a:b", "assets/sha256/ff/" + strings.Repeat("0", 64)} {
		if safeName(k) {
			t.Error(k)
		}
	}
	for _, modify := range []func(*Limits){func(l *Limits) { l.Total = 15 }, func(l *Limits) { l.Entries = 1 }, func(l *Limits) { l.Manifest = 1 }, func(l *Limits) { l.Structure = 1 }, func(l *Limits) { l.Ratio = 1; l.RatioThreshold = 1 }} {
		l := Desktop()
		modify(&l)
		if _, e := OpenReader(bytes.NewReader(raw), int64(len(raw)), l); !Is(e, "LIMIT_EXCEEDED") {
			t.Error(e)
		}
	}
	for _, change := range []func([]byte){func(b []byte) { b[30] = 'a' }, func(b []byte) { b[6] = 1 }, func(b []byte) { b[8] = 9 }, func(b []byte) { b[len(b)-18] = 1 }, func(b []byte) { b[4] = 43; b[18] = 1 }, func(b []byte) {
		offset := bytes.Index(b, []byte("PK\x01\x02"))
		binary.LittleEndian.PutUint32(b[offset+42:], 5)
	}} {
		c := slices.Clone(raw)
		change(c)
		if _, e := OpenReader(bytes.NewReader(c), int64(len(c)), Desktop()); e == nil {
			t.Error("corrupt header accepted")
		}
	}
	for _, kind := range []string{"duplicate", "link", "directory", "badPath", "badMethod"} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		en, _ := w.CreateHeader(&zip.FileHeader{Name: Manifest, Method: zip.Store})
		en.Write([]byte{0x80})
		h := &zip.FileHeader{Name: Document, Method: zip.Deflate}
		switch kind {
		case "duplicate":
			h.Name = Manifest
		case "link":
			h.SetMode(os.ModeSymlink | 0777)
		case "directory":
			h.SetMode(os.ModeDir | 0755)
		case "badPath":
			h.Name = "extensions/out/../../outside"
		case "badMethod":
			h.Flags = 1
		}
		w.CreateHeader(h)
		w.Close()
		if _, e := checkZIP(bytes.NewReader(buf.Bytes()), int64(buf.Len()), Desktop()); e == nil {
			t.Error(kind)
		}
	}
}
func TestPreviewIsExpendable(t *testing.T) {
	p := New(Presentation)
	p.Previews = map[string][]byte{Cover: []byte("broken")}
	raw := makeZIP(t, p, sample())
	a := openZip(t, raw)
	pos, _ := a.Files[Cover].DataOffset()
	raw[pos] ^= 127
	b := openZip(t, raw)
	if b.Cover() != nil {
		t.Fatal("broken preview")
	}
	if e := b.Verify(); e != nil {
		t.Fatal(e)
	}
	if b.Info("a.dzs").Scope != "manifest" {
		t.Fatal()
	}
	pos, _ = a.Files["scenes/00000001.msgpack"].DataOffset()
	raw[pos+2] ^= 127
	c := openZip(t, raw)
	if !Is(c.Verify(), "BAD_DIGEST") {
		t.Error("accepted corrupted content")
	}
}
func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if e := New(Presentation).Write(ctx, io.Discard, sample()); e == nil {
		t.Fatal()
	}
}
