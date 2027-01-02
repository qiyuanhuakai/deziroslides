package dzs

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"io"
	"strings"
	"testing"
)

func TestSnapshotOnlyReusesItsOwnVerifiedEntries(t *testing.T) {
	payload := bytes.Repeat([]byte("local-media"), 64)
	d := sample()
	sum := Sum(payload)
	name := mediaPath(sum)
	d["assets"] = []any{Object{"id": "cover", "mediaType": "image/png", "digest": sum, "data": base64.StdEncoding.EncodeToString(payload)}}
	raw := makeZIP(t, New(Presentation), d)
	a, err := OpenSnapshot(raw, Desktop())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	doc, err := a.MaterializeEditor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	b := obj(array(doc["assets"])[0])["data"].(*Blob)
	if _, ok := b.snapshotBytes(); ok || b.VerifiedReader() != nil || a.snapshot.has(a, name) {
		t.Fatal("unverified media was served")
	}
	scene := "scenes/00000001.msgpack"
	if !a.snapshot.has(a, Document) || !a.snapshot.has(a, scene) {
		t.Fatal("did not record verified structures")
	}
	if err = a.Verify(); err != nil {
		t.Fatal(err)
	}
	got, release, err := b.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	offset, err := a.Files[name].DataOffset()
	if err != nil || !bytes.Equal(got, payload) || cap(got) != len(got) || &got[0] != &raw[offset] || a.cache.Size() != 0 {
		t.Fatal("expected one bounded stored slice", err)
	}
	var out bytes.Buffer
	if err = b.Stream(&out); err != nil || !bytes.Equal(out.Bytes(), payload) {
		t.Fatal("stream mismatch", err)
	}
	for _, member := range []string{name, scene, Document} {
		corrupted := bytes.Clone(raw)
		off, _ := a.Files[member].DataOffset()
		corrupted[off+1] ^= 17
		other, err := OpenSnapshot(corrupted, Desktop())
		if err != nil {
			t.Fatal(err)
		}
		if err = other.Verify(); err == nil || other.snapshot.has(other, member) {
			t.Fatalf("reused checked bytes from another archive %s", member)
		}
		other.Close()
	}
	// Even an in-memory general ReaderAt can change. Only snapshots opt in.
	changeable := bytes.Clone(raw)
	plain := openZip(t, changeable)
	defer plain.Close()
	if err = plain.Verify(); err != nil {
		t.Fatal(err)
	}
	changeable[offset] ^= 2
	if err = plain.Verify(); !Is(err, "BAD_DIGEST") {
		t.Fatalf("stale mutable source: %v", err)
	}
	obj(obj(a.Meta["entries"])[name])["sha256"] = strings.Repeat("0", 64)
	if _, ok := b.snapshotBytes(); ok || b.VerifiedReader() != nil {
		t.Fatal("modified manifest cannot reuse a checked entry")
	}
	if err = a.Verify(); !Is(err, "BAD_DIGEST") {
		t.Fatalf("new digest not verified: %v", err)
	}
}

func TestSnapshotDeflatedAssetsUseDecoder(t *testing.T) {
	data := bytes.Repeat([]byte("deflated"), 8)
	d := sample()
	sum := Sum(data)
	path := mediaPath(sum)
	d["assets"] = []any{Object{"id": "file", "mediaType": "image/png", "digest": sum, "data": base64.StdEncoding.EncodeToString(data)}}
	a := openZip(t, makeZIP(t, New(Presentation), d))
	defer a.Close()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, name := range []string{Manifest, Document, "scenes/00000001.msgpack", "scenes/00000002.msgpack", "slides/00000001.msgpack", "slides/00000002.msgpack", path} {
		method := uint16(zip.Deflate)
		if name == Manifest {
			method = zip.Store
		}
		dst, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if err = a.Stream(name, dst); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	snap, err := OpenSnapshot(out.Bytes(), Desktop())
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	if err = snap.Verify(); err != nil {
		t.Fatal(err)
	}
	b := &Blob{snap, path}
	if _, ok := b.snapshotBytes(); ok || b.VerifiedReader() != nil {
		t.Fatal("gave decoder compressed bytes")
	}
	v, release, err := b.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if !bytes.Equal(v, data) {
		t.Fatal("invalid payload")
	}
	if err = b.Stream(io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestBoundedSnapshotMedia(t *testing.T) {
	payload := bytes.Repeat([]byte("media segment"), 13107)
	d := sample()
	sum := Sum(payload)
	d["assets"] = []any{Object{"id": "movie", "mediaType": "video/mp4", "digest": sum, "data": base64.StdEncoding.EncodeToString(payload)}}
	zipData := makeZIP(t, New(Presentation), d)
	prefix := []byte("unrelated data from host")
	source := bytes.NewReader(append(append(prefix, zipData...), prefix...))
	section := io.NewSectionReader(source, int64(len(prefix)), int64(len(zipData)))
	a, err := OpenSnapshotReader(section, section.Size(), Desktop())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	doc, err := a.MaterializeEditor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	b := obj(array(doc["assets"])[0])["data"].(*Blob)
	if b.VerifiedReader() != nil {
		t.Fatal("unverified media visible")
	}
	if err = a.Verify(); err != nil {
		t.Fatal(err)
	}
	r := b.VerifiedReader()
	if r == nil || r.Size() != int64(len(payload)) {
		t.Fatal("incorrect media bounds")
	}
	var tail [4]byte
	if n, err := r.ReadAt(tail[:], r.Size()-1); err != io.EOF || n != 1 || tail[0] != payload[len(payload)-1] {
		t.Fatal("leaked adjacent bytes", n, err)
	}
	if _, err := r.ReadAt(tail[:], -1); err == nil {
		t.Fatal("read before start")
	}
	if _, ok := b.snapshotBytes(); ok {
		t.Fatal("retained the whole archive on the Go heap")
	}
	var out bytes.Buffer
	if err = b.Stream(&out); err != nil || !bytes.Equal(out.Bytes(), payload) {
		t.Fatal("stream", err)
	}
	got, release, err := b.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if !bytes.Equal(got, payload) {
		t.Fatal("snapshot changed on read")
	}
}
