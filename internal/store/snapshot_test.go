package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func TestSaveWhileEditing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.dzs")
	s, err := New(NewPresentation(), "")
	if err != nil {
		t.Fatal(err)
	}
	revise(t, s, "requested")
	requested := s.Read()
	revise(t, s, "during preview")
	if err = s.SaveSnapshot(t.Context(), path, requested, SaveOptions{BeforeCommit: func() {
		revise(t, s, "during write")
	}}); err != nil {
		t.Fatal(err)
	}
	current := s.Read()
	if !current.Dirty || current.Path != path || Obj(current.Doc["meta"])["title"] != "during write" {
		t.Fatal("lost the later edits or marked them clean")
	}
	stored, err := OpenProject(path, false)
	if err != nil || Obj(stored.Doc["meta"])["title"] != "requested" || !current.Origin.Fingerprint.Equal(stored.Origin.Fingerprint) {
		t.Fatal("inconsistent saved baseline", err)
	}
	if !s.History(false) || !s.Read().Dirty || !s.History(false) || s.Read().Dirty || s.Read().Plan != requested.Plan {
		t.Fatal("undo failed to reach the on-disk snapshot")
	}
	if !s.History(true) || !s.Read().Dirty || !s.History(true) {
		t.Fatal("redo")
	}
	if err = s.Save(path); err != nil || s.Read().Dirty {
		t.Fatal("next save", err)
	}
	stored, err = OpenProject(path, false)
	if err != nil || Obj(stored.Doc["meta"])["title"] != "during write" {
		t.Fatal("subsequent save", err)
	}
}

func TestBackgroundSaveGuards(t *testing.T) {
	for _, mode := range []string{"reopen", "competing save", "external modification", "strict revision"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "example.dzs")
			s, err := New(NewPresentation(), "")
			if err != nil {
				t.Fatal(err)
			}
			if err = s.Save(path); err != nil {
				t.Fatal(err)
			}
			revise(t, s, "requested")
			requested := s.Read()
			revise(t, s, "later")
			opt := SaveOptions{}
			var want []byte
			opt.BeforeCommit = func() {
				switch mode {
				case "reopen":
					p, e := OpenProject(path, false)
					if e != nil {
						t.Fatal(e)
					}
					s.Adopt(p)
				case "external modification":
					if e := os.WriteFile(path, []byte("external"), 0600); e != nil {
						t.Fatal(e)
					}
				}
				want = readDisk(t, path)
			}
			if mode == "strict revision" {
				opt.Revision = requested.Revision
				want = readDisk(t, path)
			}
			if mode == "competing save" {
				if err = s.Save(path); err != nil {
					t.Fatal(err)
				}
				want = readDisk(t, path)
			}
			err = s.SaveSnapshot(t.Context(), path, requested, opt)
			if err == nil || FileError(err).Code != "CONFLICT" || !bytes.Equal(readDisk(t, path), want) {
				t.Fatal("stale write succeeded or corrupted disk state", err)
			}
		})
	}
}

func TestDraftSurvivesBackgroundSave(t *testing.T) {
	for _, saveAs := range []bool{true, false} {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.dzs")
		s, err := New(NewPresentation(), "")
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Save(path); err != nil {
			t.Fatal(err)
		}
		revise(t, s, "requested")
		req := s.Read()
		revise(t, s, "not yet saved")
		d := NewDrafts(filepath.Join(dir, "drafts"), func(err error) { t.Error(err) })
		defer d.Close()
		d.Schedule(s.Read())
		d.write()
		first := d.current
		if saveAs {
			path = filepath.Join(dir, "b.dzs")
		}
		if err = s.SaveSnapshot(t.Context(), path, req, SaveOptions{Copy: saveAs}); err != nil {
			t.Fatal(err)
		}
		d.Schedule(s.Read())
		if _, err = os.Stat(first); err != nil {
			t.Fatal("draft removed before replacement", err)
		}
		d.write()
		if saveAs {
			if _, err = os.Stat(first); !os.IsNotExist(err) {
				t.Fatal("obsolete draft retained")
			}
		}
		archive, err := dzs.Open(d.current)
		if err != nil {
			t.Fatal("draft not republished", err)
		}
		cp := Obj(archive.Meta[checkpointKey])
		archive.Close()
		if cp["sourceKey"] != pathDigest(path) || cp["digest"] != s.Read().Origin.Fingerprint.Digest {
			t.Fatal("wrong draft baseline")
		}
		p, err := OpenProject(d.current, false)
		if err != nil || Obj(p.Doc["meta"])["title"] != "not yet saved" {
			t.Fatal("draft content", err)
		}
		if err = s.Save(path); err != nil {
			t.Fatal(err)
		}
		d.Schedule(s.Read())
		if _, err = os.Stat(d.current); !os.IsNotExist(err) {
			t.Fatal("clean document has a live draft")
		}
	}
}
