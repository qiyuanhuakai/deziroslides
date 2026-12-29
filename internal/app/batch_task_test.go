package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestScopedBatchModes(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"AppData", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, dir)
	}
	cache := store.LocalReviews()
	if !strings.HasPrefix(cache.Dir, dir) {
		t.Fatal("test needs a private review cache")
	}
	src := "../../examples/dzs/geometry.dzs"
	input, err := store.OpenProject(src, true)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Origin.Container.Archive.Close()
	id := input.Origin.ID()
	commands := filepath.Join(dir, "edit.json")
	task := filepath.Join(dir, "scope.json")
	dst := filepath.Join(dir, "draft.dzs")
	write := func(path, s string) {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(commands, `[{"type":"update_slide","slide_id":"start","patch":{"title":"In review"}}]`)
	write(task, `{"task_id":"title","scope":{"slide_ids":["start"],"properties":["text"]},"task_constraints":{"preserve_layout":true},"reason":"Correct a spelling error"}`)
	run := func(args ...string) error {
		return filesCLI(append([]string{"apply", src, "--commands", commands, "--task", task}, args...), false)
	}
	for _, args := range [][]string{{"--mode", "proposal", "--dry-run"}, {"--mode", "suggest"}} {
		if e := run(args...); e != nil {
			t.Fatal(e)
		}
		if len(cache.List(id)) != 0 {
			t.Fatal("preview left a review")
		}
	}
	if e := run("--mode", "proposal"); e != nil {
		t.Fatal(e)
	}
	items := cache.List(id)
	if len(items) != 1 || items[0]["task_id"] != "title" {
		t.Fatal(items)
	}
	proposal, e := cache.Load(id, store.Str(items[0]["proposal_id"]))
	if e != nil {
		t.Fatal(e)
	}
	var doc store.Store
	doc.Adopt(input)
	review, e := proposal.Review(doc.Read(), proposal.All(), nil)
	if e != nil || review.Plan == nil || store.Find(review.Plan.Doc, "slides", "start")["title"] != "In review" {
		t.Fatal(e, review)
	}
	if store.Find(doc.Read().Doc, "slides", "start")["title"] == "In review" {
		t.Fatal("mutated during review")
	}
	if e := run(dst); e != nil {
		t.Fatal(e)
	}
	saved, e := store.OpenProject(dst, true)
	if e != nil {
		t.Fatal(e)
	}
	defer saved.Origin.Container.Archive.Close()
	if saved.Origin.ID() == id || store.Find(saved.Doc, "slides", "start")["title"] != "In review" || len(cache.List(saved.Origin.ID())) != 0 {
		t.Fatal("save identity or changes")
	}
	for _, bad := range []string{`{"mode":"suggest"}`, `{"task_constraints":{"preserv_layout":true}}`, `{"scopes":{}}`, `null`} {
		write(task, bad)
		if err := run(dst, "--overwrite", "--mode", "direct"); err == nil {
			t.Fatal("invalid task accepted", bad)
		}
	}
}

func TestBatchInputConflictAtCommit(t *testing.T) {
	for _, git := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "talk.deziro.json")
		args := []string{"convert", "../../examples/dzs/geometry.dzs", path}
		if git {
			args = append(args, "--git")
		}
		if err := filesCLI(args, false); err != nil {
			t.Fatal(err)
		}
		doc, err := store.OpenProject(path, true)
		if err != nil {
			t.Fatal(err)
		}
		src := path
		if git {
			err = filepath.WalkDir(dir, func(name string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() && name != path && strings.HasSuffix(name, ".json") {
					src = name
				}
				return err
			})
			if err != nil || src == path {
				t.Fatal("missing tree", err)
			}
		}
		if err = doc.Origin.CheckSource(t.Context()); err != nil {
			t.Fatal(err)
		}
		var s store.Store
		s.Adopt(doc)
		dst := filepath.Join(dir, "result.dzs")
		err = s.SaveProject(t.Context(), dst, store.SaveOptions{Copy: true, VerifySource: true, BeforeCommit: func() {
			f, e := os.OpenFile(src, os.O_APPEND|os.O_WRONLY, 0)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if _, e = f.WriteString(" "); e != nil {
				t.Fatal(e)
			}
		}})
		if err == nil || !strings.Contains(err.Error(), "CONFLICT") && !dzs.Is(err, "CONFLICT") {
			t.Fatal("stale batch", err)
		}
		if _, e := os.Stat(dst); !os.IsNotExist(e) {
			t.Fatal("published stale output", e)
		}
	}
}
