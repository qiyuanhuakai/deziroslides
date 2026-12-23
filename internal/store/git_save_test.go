package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func gitStore(t *testing.T) (*Store, string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "演示", "demo.deziro.json")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	a, err := dzs.Open(filepath.Join("..", "..", "examples", "dzs", "geometry.dzs"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.ExportGit(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	p, err := OpenInitial(path)
	if err != nil || p.Origin.Path() != path {
		t.Fatal("no working path", err)
	}
	s := &Store{}
	s.Adopt(p)
	return s, path, filepath.Join(filepath.Dir(path), "demo.files")
}

func TestGitSaveDelta(t *testing.T) {
	s, entry, dir := gitStore(t)
	id := s.Read().Origin.ID()
	scene := Obj(List(s.Read().Doc["scenes"])[0])
	sid := Str(scene["id"])
	page := filepath.Join(dir, dzs.GitRecord("slides", Str(Obj(List(s.Read().Doc["slides"])[0])["id"])))
	// Formatting from a collaborator does not get normalized by Ctrl+S.
	if err := os.WriteFile(page, append(readDisk(t, page), '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := OpenInitial(entry)
	if err != nil {
		t.Fatal(err)
	}
	s.Adopt(p)
	stamps := map[string]dzs.Fingerprint{}
	if err = filepath.Walk(filepath.Dir(entry), func(path string, info os.FileInfo, e error) error {
		if e != nil || info.IsDir() {
			return e
		}
		stamp, e := dzs.Baseline(path)
		stamps[path] = stamp
		return e
	}); err != nil {
		t.Fatal(err)
	}
	edit := func(add bool) {
		_, e := s.Change(s.Read().Revision, false, func(d O, _ *Plan) error {
			sc := Obj(List(d["scenes"])[0])
			steps := List(sc["steps"])
			if add {
				sc["steps"] = append(steps, O{"id": "added", "ops": []any{}})
			} else {
				Obj(steps[len(steps)-1])["note"] = "one edit"
			}
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
		if e = s.Save(entry); e != nil {
			t.Fatal(e)
		}
	}
	edit(true)
	step := filepath.Join(dir, dzs.GitStep(sid, "added"))
	for path, b := range stamps {
		if path == filepath.Join(dir, dzs.GitRecord("scenes", sid)) {
			continue
		}
		if current, e := dzs.Baseline(path); e != nil || !b.Equal(current) {
			t.Errorf("unrelated rewrite %s %v", path, e)
		}
	}
	scenePath := filepath.Join(dir, dzs.GitRecord("scenes", sid))
	before, _ := dzs.Baseline(scenePath)
	edit(false)
	if current, e := dzs.Baseline(scenePath); e != nil || !before.Equal(current) || !bytes.Contains(readDisk(t, step), []byte("one edit")) {
		t.Fatal("step-only edit", e)
	}
	if !s.History(false) || !s.History(false) {
		t.Fatal("undo")
	}
	if err = s.Save(entry); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(step); !os.IsNotExist(err) {
		t.Fatal("orphan step")
	}
	if p, err = OpenProject(entry, true); err != nil || p.Origin.ID() != id {
		t.Fatal("reopen", err)
	}
	revise(t, s, "saved")
	r := s.Read()
	if err = s.SaveSnapshot(t.Context(), entry, r, SaveOptions{BeforeCommit: func() { revise(t, s, "later") }}); err != nil {
		t.Fatal(err)
	}
	if !s.Read().Dirty || !bytes.Contains(readDisk(t, entry), []byte("saved")) {
		t.Fatal("lost queued edit")
	}
	if err = s.Save(entry); err != nil || s.Read().Dirty {
		t.Fatal("repeat", err)
	}
	copyPath := filepath.Join(filepath.Dir(entry), "copy.dzs")
	if err = s.SaveProject(t.Context(), copyPath, SaveOptions{Copy: true}); err != nil || s.Read().Origin.GitSource || s.Read().Origin.ID() == id {
		t.Fatal("save as", err)
	}
}

func TestGitSaveExternalConflict(t *testing.T) {
	s, entry, dir := gitStore(t)
	page := filepath.Join(dir, dzs.GitRecord("slides", Str(Obj(List(s.Read().Doc["slides"])[0])["id"])))
	before := readDisk(t, entry)
	revise(t, s, "local")
	external := append(readDisk(t, page), ' ')
	e := s.SaveProject(t.Context(), entry, SaveOptions{BeforeCommit: func() {
		if e := os.WriteFile(page, external, 0600); e != nil {
			t.Fatal(e)
		}
	}})
	if !dzs.Is(e, "CONFLICT") || !s.Read().Dirty || !bytes.Equal(readDisk(t, entry), before) || !bytes.Equal(readDisk(t, page), external) {
		t.Fatal("conflict", e)
	}
}
