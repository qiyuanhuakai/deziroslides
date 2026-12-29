package app

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"path/filepath"
	"testing"
)

func TestGitCLI(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("../../examples", "dzs", "geometry.dzs")
	entry := filepath.Join(dir, "source", "project.deziro.json")
	run := func(args ...string) {
		t.Helper()
		if e := filesCLI(args, false); e != nil {
			t.Fatal(args, e)
		}
	}
	run("unpack", src, filepath.Dir(entry), "--git")
	run("validate", entry, "--full")
	run("pack", filepath.Dir(entry), filepath.Join(dir, "out.dzs"), "--no-previews")
	run("convert", src, filepath.Join(dir, "another.deziro.json"), "--git")
	run("convert", entry, filepath.Join(dir, "copy.dzs"), "--no-previews")
	p, e := store.OpenProject(entry, true)
	if e != nil {
		t.Fatal(e)
	}
	if !p.Origin.GitSource || p.Origin.ID() == "" {
		t.Fatal("missing source metadata")
	}
	asset := store.Str(store.Obj(store.List(p.Doc["assets"])[0])["id"])
	got, e := locateSource(p, fileFlags{"asset": asset})
	if e != nil || got["definitions"] != 1 {
		t.Fatal(got, e)
	}
	for _, m := range got["matches"].([]O) {
		if m["role"] == "definition" {
			if _, e := os.Stat(filepath.Join(filepath.Dir(entry), store.Str(m["blob"]))); e != nil {
				t.Fatal(e)
			}
		}
	}
	for _, id := range []string{"one", "two"} {
		p.Doc["scenes"] = append(store.List(p.Doc["scenes"]), O{"id": id, "base": O{"elements": []any{O{"id": "el2"}}}, "steps": []any{O{"id": "s", "ops": []any{O{"op_id": "duplicate_op", "targetId": "el2"}}}}})
	}
	got, e = locateSource(p, fileFlags{"op": "duplicate_op"})
	if e != nil || got["definitions"] != 2 {
		t.Fatal(e, got)
	}
	got, e = locateSource(p, fileFlags{"element": "el2", "scene": "two"})
	if e != nil || got["definitions"] != 1 || got["references"] != 1 {
		t.Fatal(e, got)
	}
	for _, m := range got["matches"].([]O) {
		if m["scene"] != "two" {
			t.Fatal(m)
		}
	}
}
