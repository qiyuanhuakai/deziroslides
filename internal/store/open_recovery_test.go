package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func TestOpenInitialAndFullIndexBarrier(t *testing.T) {
	name := filepath.Join("..", "..", "examples", "dzs", "geometry.dzs")
	start, e := OpenInitial(name)
	if e != nil {
		t.Fatal(e)
	}
	if !start.Origin.Indexing() || len(start.Book.Pages) >= 5 || len(start.Book.Pages) == 0 || start.Book.Pages[0].ID() != "start" {
		t.Fatalf("expected a first-screen plan, got %d pages", len(start.Book.Pages))
	}
	s := &Store{}
	s.Adopt(start)
	r := s.Visible()
	if !r.Origin.Indexing() || len(r.ThumbnailBytes("measure")) == 0 {
		t.Fatal("no early thumbnail")
	}
	if _, e = s.Change(r.Revision, false, func(d O, plan *Plan) error {
		if len(plan.Book.Pages) != 5 || len(List(d["scenes"])) != 5 {
			t.Fatal("incomplete index during global edit")
		}
		Find(d, "slides", "scale")["title"] = "changed"
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if len(s.Read().ThumbnailBytes("measure")) != 0 || !s.History(false) || s.Read().Dirty {
		t.Fatal("preview not invalidated or incorrect undo baseline")
	}
	if len(s.Read().ThumbnailBytes("measure")) == 0 {
		t.Fatal("undo lost cached preview")
	}
	pending, e := OpenInitial(name)
	if e != nil {
		t.Fatal(e)
	}
	s.Adopt(pending)
	if e = s.Load(NewPresentation(), ""); e != nil {
		t.Fatal(e)
	}
	<-pending.Origin.pending.done
	if len(s.Read().Book.Pages) != 1 || s.Read().Path != "" {
		t.Fatal("stale job overwrote new workspace")
	}
}

func TestOpenDamagedBackgroundSlide(t *testing.T) {
	name := filepath.Join("..", "..", "examples", "dzs", "geometry.dzs")
	raw := readDisk(t, name)
	a, e := dzs.Open(name)
	if e != nil {
		t.Fatal(e)
	}
	pos, e := a.Files["scenes/00000005.msgpack"].DataOffset()
	a.Close()
	if e != nil {
		t.Fatal(e)
	}
	raw[pos+1] ^= 0x7f
	bad := filepath.Join(t.TempDir(), "damaged.dzs")
	if e = os.WriteFile(bad, raw, 0600); e != nil {
		t.Fatal(e)
	}
	start, e := OpenInitial(bad)
	if e != nil {
		t.Fatal(e)
	}
	s := &Store{}
	s.Adopt(start)
	if e = s.FinishOpening(); !dzs.Is(e, "BAD_DIGEST") {
		t.Fatal(e)
	}
	r := s.Read()
	if !r.Origin.ReadOnly || r.Path != "" || s.Save(bad) == nil {
		t.Fatal("editable damaged file")
	}
	if _, e = s.Change(r.Revision, false, func(O, *Plan) error { t.Fatal("edited damaged file"); return nil }); e == nil {
		t.Fatal("read only")
	}
	if !bytes.Equal(raw, readDisk(t, bad)) {
		t.Fatal("damaged source changed")
	}
}

func TestSessionRecoveryAndBaseline(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "not for sharing.dzs")
	duplicate := filepath.Join(dir, "copy.dzs")
	s, e := New(NewPresentation(), "")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Save(original); e != nil {
		t.Fatal(e)
	}
	raw := readDisk(t, original)
	if e = os.WriteFile(duplicate, raw, 0600); e != nil {
		t.Fatal(e)
	}
	cache := filepath.Join(dir, "recovery")
	paths := map[string]bool{}
	sessions := map[string]bool{}
	var recoverID string
	for _, source := range []string{original, original, duplicate} {
		p, e := OpenProject(source, false)
		if e != nil {
			t.Fatal(e)
		}
		s.Adopt(p)
		revise(t, s, "Unsaved work")
		d := NewDrafts(cache, func(e error) { t.Error(e) })
		defer d.Close()
		d.Schedule(s.Read())
		d.write()
		if paths[d.current] || sessions[d.session] {
			t.Fatal("overlapping draft sessions")
		}
		paths[d.current] = true
		sessions[d.session] = true
		if !strings.HasSuffix(d.current, "-"+pathDigest(source)[:16]+".dzs") {
			t.Fatal("path isolation")
		}
		revise(t, s, "Latest changes")
		r := s.Read()
		d.Schedule(r)
		d.write()
		archive, e := dzs.Open(d.current)
		if e != nil {
			t.Fatal(e)
		}
		cp := Obj(archive.Meta[checkpointKey])
		archive.Close()
		if cp["revision"] != strconv.FormatUint(r.Revision, 10) || cp["session"] != d.session || cp["sourceKey"] != pathDigest(source) || cp["digest"] != dzs.Sum(raw) {
			t.Fatal("incomplete checkpoint")
		}
		if bytes.Contains(readDisk(t, d.current), []byte(filepath.Base(source))) {
			t.Fatal("source path stored in checkpoint")
		}
		id := "5000000123-" + strings.SplitN(filepath.Base(d.current), "-", 2)[1]
		if e = os.Rename(d.current, filepath.Join(cache, id)); e != nil {
			t.Fatal(e)
		}
		if recoverID == "" {
			recoverID = id
		}
	}
	drafts := NewDrafts(cache, nil)
	defer drafts.Close()
	if len(drafts.List()) != 3 {
		t.Fatal("unavailable session")
	}
	revise(t, s, "External changes")
	if e = s.Save(duplicate); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(original, readDisk(t, duplicate), 0600); e != nil {
		t.Fatal(e)
	}
	external := readDisk(t, original)
	recovered, e := drafts.Recovered(recoverID)
	if e != nil {
		t.Fatal(e)
	}
	if recovered.Origin.ID() == s.Read().Origin.ID() || recovered.Origin.Path() != "" || Obj(recovered.Doc["meta"])["title"] != "Latest changes" {
		t.Fatal("unexpected recovery")
	}
	s.RestoreProject(recovered)
	if e = s.SaveProject(t.Context(), original, SaveOptions{Overwrite: true}); e == nil || !s.Read().Dirty || !bytes.Equal(readDisk(t, original), external) {
		t.Fatal("overwrote changed baseline")
	}
	copyName := filepath.Join(dir, "saved.dzs")
	if e = s.Save(copyName); e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(readDisk(t, copyName), []byte(checkpointKey)) || len(drafts.List()) != 3 {
		t.Fatal("private metadata carried over")
	}
	if e = drafts.Forget(recoverID); e != nil || len(drafts.List()) != 2 {
		t.Fatal("lost other recovery sessions")
	}
}

func TestCheckpointDeadline(t *testing.T) {
	s, e := New(NewPresentation(), "")
	if e != nil {
		t.Fatal(e)
	}
	revise(t, s, "typing")
	d := NewDrafts(t.TempDir(), func(err error) { t.Error(err) })
	defer d.Close()
	d.Schedule(s.Read())
	d.mu.Lock()
	d.waiting = time.Now().Add(-maxInterval)
	d.mu.Unlock()
	revise(t, s, "still typing")
	d.Schedule(s.Read())
	deadline := time.Now().Add(5 * time.Second)
	for {
		d.mu.Lock()
		ready := d.published != 0
		d.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("continuous edit deadline")
		}
		time.Sleep(time.Millisecond * 10)
	}
}
