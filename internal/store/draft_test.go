package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestDraftLifeCycle(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "source.deziro.json")
	if err := os.WriteFile(f, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	s, e := New(sampleBook(), f)
	if e != nil {
		t.Fatal(e)
	}
	d := NewDrafts(dir, nil)
	defer d.Close()
	if _, e = s.Change(s.Read().Revision, false, func(o O, _ *Plan) error { Obj(o["meta"])["title"] = "Draft"; return nil }); e != nil {
		t.Fatal(e)
	}
	d.Schedule(s.Read())
	d.write()
	if len(d.List()) > 0 {
		t.Fatal("live draft was offered")
	}
	id := "3000000001-aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.deziro.json"
	if e = os.Rename(d.current, filepath.Join(dir, id)); e != nil {
		t.Fatal(e)
	}
	if len(d.List()) != 1 {
		t.Fatal("missing draft")
	}
	if _, e = d.Read("../source.deziro.json"); e == nil {
		t.Fatal("read from outside draft folder")
	}
	p, e := d.Read(id)
	if e != nil {
		t.Fatal(e)
	}
	s.Restore(p)
	if r := s.Read(); !r.Dirty || r.Path != "" || Obj(r.Doc["meta"])["title"] != "Draft" {
		t.Fatal("restore retained source path or contents lost")
	}
	d.Schedule(s.Read())
	d.write()
	if e = s.Save(filepath.Join(dir, "recovered.deziro.json")); e != nil {
		t.Fatal(e)
	}
	d.Schedule(s.Read())
	d.write()
	if _, e = os.Stat(d.current); !os.IsNotExist(e) {
		t.Fatal("save must invalidate autosave with identical revision")
	}
	if e = d.Forget(id); e != nil || len(d.List()) != 0 {
		t.Fatal("discard", e)
	}
	if data, _ := os.ReadFile(f); string(data) != "unchanged" {
		t.Fatal("original was replaced")
	}
}
func TestPageTransferRemapsAndPreservesSource(t *testing.T) {
	src := sampleBook()
	src["themes"] = []any{Theme("academic")}
	Obj(src["meta"])["themeId"] = "academic"
	src["datasets"] = []any{O{"id": "tbl", "rows": []any{O{"id": "one", "value": 2}}}, O{"id": "unused", "rows": []any{}}}
	Obj(List(Obj(Find(src, "scenes", "s1")["base"])["elements"])[0])["datasetId"] = "tbl"
	p, e := Compile(src)
	if e != nil {
		t.Fatal(e)
	}
	original := Copy(src)
	clip, e := CopyPages(p, []any{"p1", "p2"})
	if e != nil {
		t.Fatal(e)
	}
	if len(List(clip["datasets"])) != 1 {
		t.Fatal("unrelated dependency")
	}
	dst := NewPresentation()
	Find(dst, "themes", "academic")["background"] = "#000000"
	dst["datasets"] = []any{O{"id": "tbl", "rows": []any{}}}
	id, e := PastePages(dst, clip, "p1")
	if e != nil {
		t.Fatal(e)
	}
	target, e := Compile(dst)
	if e != nil {
		t.Fatal(e)
	}
	page, ok := target.Book.Page(id)
	if !ok || id == "p1" || page.SceneID() == "s1" || page.Slide["themeId"] == "academic" || !reflect.DeepEqual(original, src) {
		t.Fatal("source or shared ID changed")
	}
	if len(target.Book.Pages) != 3 || target.Book.Pages[1].ID() != id {
		t.Fatal("wrong order")
	}
	if len(List(dst["datasets"])) != 2 {
		t.Fatal("dataset overwrite")
	}
}
func TestPlaybackDoesNotExposeHiddenOrNotes(t *testing.T) {
	d := sampleBook()
	Find(d, "slides", "p2")["hidden"] = true
	Find(d, "slides", "p2")["title"] = "SECRET_PAGE"
	Find(d, "slides", "p1")["note"] = "SECRET_NOTE"
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	r, e := p.Playback(false)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(r)
	if slices.ContainsFunc([]string{"SECRET_NOTE", "SECRET_PAGE"}, func(key string) bool { return strings.Contains(string(raw), key) }) {
		t.Fatal("leak")
	}
}
