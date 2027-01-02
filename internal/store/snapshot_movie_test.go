package store

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func TestMovieBoxBounds(t *testing.T) {
	box := func(tag string, n int, size uint64) []byte {
		b := make([]byte, n)
		copy(b[4:], tag)
		if size > 1<<32-1 {
			binary.BigEndian.PutUint32(b, 1)
			binary.BigEndian.PutUint64(b[8:], size)
		} else {
			binary.BigEndian.PutUint32(b, uint32(size))
		}
		return b
	}
	ftyp := box("ftyp", 16, 16)
	movie := box("moov", 16, 16)
	body := box("mdat", 10, 10)
	ext := box("mdat", 20, 20)
	binary.BigEndian.PutUint32(ext, 1)
	binary.BigEndian.PutUint64(ext[8:], 20)
	pack := func(b ...[]byte) []byte { return bytes.Join(b, nil) }
	for _, tc := range []struct {
		ok bool
		b  []byte
	}{
		{true, pack(ftyp, movie, body)},
		{true, pack(ftyp, ext, movie)},
		{true, pack(ftyp, movie, box("mdat", 9, 0))},
		{false, pack(ftyp, movie, box("mdat", 8, 0))},
		{false, pack(ftyp, movie, box("mdat", 12, 13))},
		{false, pack(ftyp, movie, box("mdat", 16, ^uint64(0)))},
		{false, pack(ftyp, movie, ext[:15])},
		{false, pack(movie, ftyp, body)},
		{false, pack(ftyp, movie, body, []byte{1})},
		{false, pack(ftyp, body)},
		{false, pack(nil)},
	} {
		for _, src := range []io.Reader{bytes.NewBuffer(tc.b), bytes.NewReader(tc.b)} {
			if got := movieBoxes(src, int64(len(tc.b))); got != tc.ok {
				t.Errorf("%T accepted=%t, input=%x", src, got, tc.b)
			}
		}
	}
}

func TestPublicMovieHasIndependentBounds(t *testing.T) {
	d, _ := vertexDocument()
	data := []byte("\x00\x00\x00\x10ftypisom0000\x00\x00\x00\x10moov00000000\x00\x00\x00\x09mdatx")
	digest := dzs.Sum(data)
	d["assets"] = []any{O{"id": "clip", "mediaType": "video/mp4", "data": base64.StdEncoding.EncodeToString(data), "digest": digest}}
	var archive bytes.Buffer
	if err := dzs.New(dzs.Presentation).Write(t.Context(), &archive, d); err != nil {
		t.Fatal(err)
	}
	a, err := dzs.OpenSnapshotReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()), dzs.Desktop())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	doc, err := a.MaterializeEditor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	file := Obj(List(doc["assets"])[0])
	view := PublicAsset(file)
	if r, _ := VerifiedMovie(view); r != nil {
		t.Fatal("unverified public movie")
	}
	if err = a.Verify(); err != nil {
		t.Fatal(err)
	}
	if r, _ := VerifiedMovie(file); r != nil {
		t.Fatal("nonpublic movie")
	}
	r, err := VerifiedMovie(view)
	if err != nil || r == nil {
		t.Fatal("verified movie", err)
	}
	buf, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(buf, data) {
		t.Fatal("wrong section", err)
	}
	view["mediaType"] = "image/svg+xml"
	if r, _ := VerifiedMovie(view); r != nil {
		t.Fatal("SVG skipped sanitization")
	}
	view["mediaType"] = "video/mp4"
	file["digest"] = "bad"
	if r, err := VerifiedMovie(view); r != nil || err == nil {
		t.Fatal("record mismatch")
	}
}
