package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func asJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func readDisk(t *testing.T, path string) []byte {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestDZSCompatibility(t *testing.T) {
	for _, name := range []string{"traversal", "geometry", "explore", "route"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "中文 复本.dzs")
			j := filepath.Join("..", "..", "examples", name+".deziro.json")
			original := readDisk(t, j)
			v, e := Parse(original)
			if e != nil {
				t.Fatal(e)
			}
			d, e := Migrate(v)
			if e != nil {
				t.Fatal(e)
			}
			root, e := Compile(d)
			if e != nil {
				t.Fatal(e)
			}
			p, e := OpenProject(j, true)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(asJSON(t, d), asJSON(t, p.Doc)) {
				t.Fatal("migration mismatch")
			}
			s := &Store{}
			s.Adopt(p)
			if s.Read().Path != "" || s.Read().Origin.ID() != "" {
				t.Fatal("legacy path adopted")
			}
			if e = s.Save(path); e != nil {
				t.Fatal(e)
			}
			if s.Read().Dirty || s.Read().Path != path || s.Read().Origin.ID() == "" {
				t.Fatal("baseline")
			}
			pkg, e := OpenProject(path, true)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(asJSON(t, d), asJSON(t, pkg.Doc)) {
				t.Fatal("changed logical fields")
			}
			if len(pkg.Book.Scenes) != len(root.Book.Scenes) {
				t.Fatal()
			}
			for id, r := range root.Book.Scenes {
				got := pkg.Book.Scenes[id]
				if len(got.Steps) != len(r.Steps) {
					t.Fatal(id)
				}
				for n := 0; n <= len(r.Steps); n++ {
					left, right := r.At(n), got.At(n)
					if left.Duration != right.Duration || !bytes.Equal(asJSON(t, left.P), asJSON(t, right.P)) || !bytes.Equal(asJSON(t, left.S), asJSON(t, right.S)) {
						t.Fatalf("state %s/%d", id, n)
					}
				}
			}
			out := filepath.Join(dir, "recovered.deziro.json")
			if e = ExportJSON(t.Context(), dzs.Transaction{Path: out}, pkg.Doc, pkg.Origin.Container); e != nil {
				t.Fatal(e)
			}
			back, e := OpenProject(out, true)
			if e != nil || back.Origin.ID() != pkg.Origin.ID() || !reflect.DeepEqual(d, back.Doc) || !bytes.Equal(original, readDisk(t, j)) {
				t.Fatal("roundtrip", e)
			}
			id := s.Read().Origin.ID()
			if e = s.Save(path); e != nil || s.Read().Origin.ID() != id {
				t.Fatal("second save", e)
			}
			if e = s.Save(filepath.Join(dir, "another.dzs")); e != nil || s.Read().Origin.ID() == id {
				t.Fatal("copy", e)
			}
		})
	}
}
func revise(t *testing.T, s *Store, title string) {
	t.Helper()
	_, err := s.Change(s.Read().Revision, false, func(d O, _ *Plan) error { Obj(d["meta"])["title"] = title; return nil })
	if err != nil {
		t.Fatal(err)
	}
}
func TestDZSConflicts(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "real.dzs")
	s, _ := New(NewPresentation(), "")
	if e := s.Save(path); e != nil {
		t.Fatal(e)
	}
	before := readDisk(t, path)
	revise(t, s, "1")
	e := s.SaveProject(ctx, path, SaveOptions{BeforeCommit: func() { revise(t, s, "2") }})
	if e == nil || !s.Read().Dirty || !bytes.Equal(before, readDisk(t, path)) {
		t.Fatal("changed revision", e)
	}
	if e = s.Save(path); e != nil {
		t.Fatal(e)
	}
	p, e := OpenProject(path, false)
	if e != nil {
		t.Fatal(e)
	}
	other := &Store{}
	other.Adopt(p)
	revise(t, other, "3")
	revise(t, s, "4")
	if e = other.Save(path); e != nil {
		t.Fatal(e)
	}
	changed := readDisk(t, path)
	if e = s.Save(path); !dzs.Is(e, "CONFLICT") || !s.Read().Dirty || !bytes.Equal(changed, readDisk(t, path)) {
		t.Fatal("overwrote competing save", e)
	}
	revise(t, other, "5")
	cancelled, cancel := context.WithCancel(ctx)
	e = other.SaveProject(cancelled, path, SaveOptions{BeforeCommit: cancel})
	if e == nil || !other.Read().Dirty || !bytes.Equal(changed, readDisk(t, path)) {
		t.Fatal("cancelled", e)
	}
	e = other.SaveProject(ctx, path, SaveOptions{BeforeCommit: func() {
		if e := os.WriteFile(path, before, 0600); e != nil {
			t.Fatal(e)
		}
	}})
	if !dzs.Is(e, "CONFLICT") || !other.Read().Dirty || !bytes.Equal(before, readDisk(t, path)) {
		t.Fatal("external rewrite", e)
	}
}
func TestDZSHandles(t *testing.T) {
	d := NewPresentation()
	a, e := Resource("test.svg", "image/svg+xml", "demo", []byte("<svg xmlns='http://www.w3.org/2000/svg' width='10' height='10'><rect width='10' height='10'/></svg>"))
	if e != nil {
		t.Fatal(e)
	}
	d["assets"] = []any{a}
	base := Obj(Obj(List(d["scenes"])[0])["base"])
	for n := range 30 {
		base["elements"] = append(List(base["elements"]), O{"id": fmt.Sprint("a", n), "type": "image", "assetId": a["id"], "x": 2, "y": n, "w": 12, "h": 10})
	}
	path := filepath.Join(t.TempDir(), "media.dzs")
	s, e := New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Save(path); e != nil {
		t.Fatal(e)
	}
	p, e := OpenProject(path, false)
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := Obj(List(p.Doc["assets"])[0])["data"].(*dzs.Blob); !ok {
		t.Fatal("eager media")
	}
	s.Adopt(p)
	for n := range 2 {
		revise(t, s, fmt.Sprint(n))
		if e = s.Save(path); e != nil {
			t.Fatal(e)
		}
	}
	if !s.History(false) || !s.History(false) || !bytes.Equal(asJSON(t, d), asJSON(t, s.Read().Doc)) {
		t.Fatal("old snapshot lost")
	}
}
