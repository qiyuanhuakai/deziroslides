package store

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func sizedPNG(t *testing.T, n int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		return b.Bytes()
	}
	// One valid private ancillary PNG chunk, so the fixture needs no external file.
	chunk := make([]byte, n-b.Len())
	binary.BigEndian.PutUint32(chunk, uint32(len(chunk)-12))
	copy(chunk[4:], "dzSt")
	binary.BigEndian.PutUint32(chunk[len(chunk)-4:], crc32.ChecksumIEEE(chunk[4:len(chunk)-4]))
	return bytes.Join([][]byte{b.Bytes()[:b.Len()-12], chunk, b.Bytes()[b.Len()-12:]}, nil)
}
func TestReplaceOneOfThirty(t *testing.T) {
	raw := sizedPNG(t, 5<<20)
	if _, e := png.Decode(bytes.NewReader(raw)); e != nil {
		t.Fatal(e)
	}
	old, err := Resource("old.png", "image/png", "alt", raw)
	if err != nil {
		t.Fatal(err)
	}
	next, err := Resource("new.png", "image/png", "next", sizedPNG(t, 0))
	if err != nil {
		t.Fatal(err)
	}
	d := NewPresentation()
	d["assets"] = []any{old}
	var objects []any
	for i := range 30 {
		el := O{"type": "image", "id": fmt.Sprintf("img%d", i), "assetId": old["id"], "x": i * 20, "y": 5, "w": 15, "h": 14, "opacity": .5, "crop": O{"left": .2}}
		objects = append(objects, el)
	}
	Obj(Find(d, "scenes", "s1")["base"])["elements"] = objects
	f := filepath.Join(t.TempDir(), "picture.dzs")
	if e := WriteProject(t.Context(), dzs.Transaction{Path: f}, d, dzs.New(dzs.Presentation)); e != nil {
		t.Fatal(e)
	}
	p, e := OpenProject(f, true)
	if e != nil {
		t.Fatal(e)
	}
	if p.Origin.Container.Archive.Info(f).MediaEntries != 1 || len(AssetUses(p.Doc)[Str(old["id"])]) != 30 {
		t.Fatal("lost media or instances")
	}
	s := &Store{}
	s.Adopt(p)
	rev := s.Read().Revision
	commands := []any{O{"type": "upsert_record", "collection": "assets", "record": next}, O{"type": "replace_asset", "scene_id": "s1", "element_id": "img7", "id": old["id"], "replacement": next["id"]}}
	if _, e = s.Commands(rev, commands, false, true); e != nil || s.Read().Revision != rev {
		t.Fatal(e)
	}
	if _, e = s.Commands(rev, commands, false, false); e != nil {
		t.Fatal(e)
	}
	if e = s.Save(f); e != nil {
		t.Fatal(e)
	}
	p, e = OpenProject(f, true)
	if e != nil {
		t.Fatal(e)
	}
	uses := AssetUses(p.Doc)
	if len(uses[Str(next["id"])]) != 1 || len(uses[Str(old["id"])]) != 29 {
		t.Fatal(uses)
	}
	el := Definition(p.Book.Get("scenes", "s1"), "img7")
	if el["assetId"] != next["id"] || el["x"] != 140. || Obj(el["crop"])["left"] != .2 {
		t.Fatal("instance changed", el)
	}
	if !s.History(false) || len(AssetUses(s.Read().Doc)[Str(old["id"])]) != 30 {
		t.Fatal("undo")
	}
}
