package mcp

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestFileProtocol(t *testing.T) {
	p, e := store.OpenProject(filepath.Join("..", "..", "examples", "geometry.deziro.json"), true)
	if e != nil {
		t.Fatal(e)
	}
	db := &store.Store{}
	db.Adopt(p)
	dir := t.TempDir()
	f, e := NewFiles(dir, nil)
	if e != nil {
		t.Fatal(e)
	}
	edits := 0
	s := Service{Store: db, Files: f, Edited: func() { edits++ }}
	call := func(name string, args O) O {
		t.Helper()
		args["expected_revision"] = float64(db.Read().Revision)
		out, err := s.Call(t.Context(), name, args)
		if err != nil {
			t.Fatal(name, err)
		}
		return out
	}
	denied := func(name string, args O) {
		t.Helper()
		if _, e := s.Call(t.Context(), name, args); e == nil {
			t.Fatal("accepted", name)
		}
	}
	denied("get_capabilities", O{"file_protocol": "bad"})
	cap := call("get_capabilities", O{"file_protocol": fileProtocol})
	if store.Obj(cap["files"])["chunk_limit"] != chunkLimit {
		t.Fatal("capabilities")
	}
	idx := call("get_document_index", O{})
	page := idx["slides"].([]O)[0]
	call("get_slide", O{"slide_id": page["slide_id"]})
	call("get_scene", O{"scene_id": page["scene_id"]})
	for _, name := range []string{"create_template", "extract_scene", "insert_scene", "read_asset_chunk", "save_as"} {
		denied(name, O{})
	}
	denied("get_scene", O{"package_id": "../file.dzs", "scene_id": "s1"})
	denied("save_as", O{"expected_revision": float64(db.Read().Revision), "filename": "../write.dzs"})
	call("save_as", O{"filename": "slides.dzs"})
	if edits != 1 || db.Read().Path != filepath.Join(dir, "slides.dzs") || db.Read().Dirty {
		t.Fatal("save-as contract")
	}
	files := call("list_assets", O{"package_id": "slides.dzs"})["assets"].([]O)
	for _, record := range files {
		id := store.Str(record["id"])
		if store.Has(record, "data") {
			t.Fatal("implicit media")
		}
		b, done, err := dzs.AssetBytes(p.Book.Get("assets", id))
		if err != nil {
			t.Fatal(err)
		}
		chunk := call("read_asset_chunk", O{"package_id": "slides.dzs", "asset_id": id, "offset": 3, "length": 8})
		if store.Str(chunk["data"]) != base64.StdEncoding.EncodeToString(b[3:11]) {
			t.Fatal("different bytes")
		}
		done()
		denied("read_asset_chunk", O{"expected_revision": float64(db.Read().Revision), "asset_id": id, "offset": 0, "length": chunkLimit + 1})
	}
	rev := db.Read().Revision
	call("create_template", O{"filename": "sample.dzst", "examples": true})
	call("instantiate_template", O{"package_id": "sample.dzst", "filename": "example.dzs"})
	call("extract_scene", O{"filename": "image.dzss", "scene_id": page["scene_id"], "resolve": "detach"})
	call("validate_package", O{"package_id": "example.dzs"})
	call("preflight_insert_scene", O{"package_id": "image.dzss", "mode": "page", "slide_id": page["slide_id"]})
	if db.Read().Revision != rev || edits != 1 {
		t.Fatal("preflight mutated")
	}
	call("insert_scene", O{"package_id": "image.dzss", "mode": "page", "slide_id": page["slide_id"]})
	if len(db.Read().Book.Pages) != 6 || edits != 2 {
		t.Fatal("insert")
	}
	denied("insert_scene", O{"package_id": "image.dzss", "expected_revision": float64(rev)})
	call("history", O{"direction": "undo"})
	if len(db.Read().Book.Pages) != 5 {
		t.Fatal("undo")
	}
	call("history", O{"direction": "redo"})
	call("save_document", O{})
	disk, e := store.OpenProject(db.Read().Path, true)
	if e != nil || len(disk.Book.Pages) != 6 || db.Read().Dirty {
		t.Fatal(e)
	}
	original, e := os.ReadFile(db.Read().Path)
	if e != nil {
		t.Fatal(e)
	}
	denied("save_as", O{"expected_revision": float64(db.Read().Revision), "filename": "slides.dzs"})
	if current, _ := os.ReadFile(db.Read().Path); !bytes.Equal(current, original) {
		t.Fatal("overwritten")
	}
	other, _ := NewFiles(dir, nil)
	s.Files = other
	denied("save_document", O{"expected_revision": float64(db.Read().Revision)})
	s.Files = nil
	denied("save_as", O{"expected_revision": float64(db.Read().Revision), "filename": "another.dzs"})
}

func TestAlgorithmProtocol(t *testing.T) {
	doc, err := store.NewExample("sort", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	s := Service{Store: db}
	rev := db.Read().Revision
	out, err := s.Call(t.Context(), "preview_algorithm", O{"request": O{"route": "brief"}})
	summary := store.Obj(out["candidate"])
	if err != nil || summary["requires_review"] != false || len(store.List(summary["stops"])) != 4 || db.Read().Revision != rev {
		t.Fatal("invalid preview", out, err)
	}
	out, err = s.Call(t.Context(), "get_document", O{})
	if err != nil || len(store.List(out["algorithms"])) != 1 || len(store.List(store.Obj(store.List(out["algorithms"])[0])["stops"])) != 12 {
		t.Fatal("source changed", err)
	}
}

func TestGeneratorProtocol(t *testing.T) {
	doc, err := store.NewExample("gridRule", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	svc := Service{Store: db}
	before := db.Read()
	out, err := svc.Call(t.Context(), "preview_generator", O{"request": O{"generator_id": "samples", "freeze": true}})
	c := store.Obj(out["candidate"])
	if err != nil || c["releases"] != 12 || store.Str(c["candidate_digest"]) == "" || len(store.List(c["events"])) == 0 {
		t.Fatal(c, err)
	}
	out, err = svc.Call(t.Context(), "get_document", O{})
	if err != nil || len(store.List(out["generators"])) != 1 || db.Read().Revision != before.Revision {
		t.Fatal("changed input", err)
	}
	if len(store.List(store.Obj(store.List(out["generators"])[0])["ports"])) != 12 {
		t.Fatal("member ports missing")
	}
}
