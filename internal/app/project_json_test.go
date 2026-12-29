package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestVersionedProjectConversion(t *testing.T) {
	run := func(t *testing.T, args ...string) {
		t.Helper()
		if err := filesCLI(append([]string{"convert"}, args...), false); err != nil {
			t.Fatal(args, err)
		}
	}
	read := func(t *testing.T, p string) []byte {
		t.Helper()
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	parse := func(t *testing.T, p string) O {
		t.Helper()
		d, e := dzs.ReadJSON(read(t, p))
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	for _, name := range []string{"minimal.dzs", "geometry.dzs", "explore.dzs", "route.dzs", "traversal.dzs", "minimal.dzss", "minimal.dzst"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join("../../examples", "dzs", name)
			text, bin, again := filepath.Join(root, "稿.deziro.json"), filepath.Join(root, name), filepath.Join(root, "again.deziro.json")
			run(t, src, text)
			run(t, text, bin)
			run(t, bin, again)
			if !bytes.Equal(read(t, text), read(t, again)) {
				t.Fatal("Git export drift")
			}
			// The fixtures use the canonical writer. Other valid ZIP compressors
			// may differ without changing a single logical record.
			if !bytes.Equal(read(t, src), read(t, bin)) {
				t.Fatal("canonical archive changed")
			}
		})
	}
	for _, name := range []string{"traversal", "explore", "geometry", "route"} {
		t.Run("json-"+name, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join("../../examples", name+".deziro.json")
			bin, copy, text := filepath.Join(root, "a.dzs"), filepath.Join(root, "b.dzs"), filepath.Join(root, "out.deziro.json")
			run(t, src, bin, "--no-previews")
			run(t, src, copy, "--no-previews")
			if !bytes.Equal(read(t, bin), read(t, copy)) {
				t.Fatal("unstable JSON build")
			}
			run(t, bin, text)
			if !reflect.DeepEqual(parse(t, src), parse(t, text)) {
				t.Fatal("changed source model")
			}
		})
	}
	t.Run("edit and rebuild", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join("../../examples", "dzs", "geometry.dzs")
		text, out := filepath.Join(root, "versioned.deziro.json"), filepath.Join(root, "edited.dzs")
		run(t, src, text)
		d := parse(t, text)
		container := store.Obj(d["x-deziro-package"])
		originalID := store.Obj(container["manifest"])["documentId"]
		if len(store.Obj(container["files"])) == 0 {
			t.Fatal("expected preview cache")
		}
		store.Obj(d["meta"])["title"] = "edited in Git"
		raw, e := json.MarshalIndent(d, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if err := os.WriteFile(text, raw, 0600); err != nil {
			t.Fatal(err)
		}
		edited, e := store.OpenProject(text, true)
		if e != nil {
			t.Fatal(e)
		}
		if len(edited.Origin.Container.Previews) != 0 || edited.Origin.Container.UnchangedJSON() {
			t.Fatal("edit retained stale previews")
		}
		run(t, text, out, "--no-previews")
		p, e := store.OpenProject(out, true)
		if e != nil {
			t.Fatal(e)
		}
		defer p.Origin.Container.Archive.Close()
		if p.Origin.ID() != originalID || store.Obj(p.Doc["meta"])["title"] != "edited in Git" || p.Origin.Container.Meta["title"] != "edited in Git" {
			t.Fatal("lost edit or identity")
		}
		for n := range p.Origin.Container.Archive.Files {
			if filepath.ToSlash(filepath.Dir(n)) == "previews/slides" || n == dzs.Cover {
				t.Fatal("stale preview", n)
			}
		}
		run(t, src, text, "--overwrite", "--no-previews")
		if len(store.Obj(store.Obj(parse(t, text)["x-deziro-package"])["files"])) != 0 {
			t.Fatal("preview data leaked into Git export")
		}
	})
}
