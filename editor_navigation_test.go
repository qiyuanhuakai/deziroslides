package main

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func TestNavigatorScopedReferences(t *testing.T) {
	if sid, id := navPath("/scenes/@x~0y/base/elements/@a~1b/x"); sid != "x~y" || id != "a/b" {
		t.Fatal(sid, id)
	}
	d := store.NewPresentation()
	sc := store.Find(d, "scenes", "s1")
	object := O{"id": "shared", "name": "First", "type": "shape", "shape": "rect", "x": 20., "y": 30., "w": 165., "h": 43.}
	store.Obj(sc["base"])["elements"] = []any{object}
	s2 := store.Copy(sc)
	s2["id"] = "s2"
	ref := store.Copy(object)
	ref["name"] = "Second"
	ref["x-kind"] = "reference"
	ref["referenceKey"] = O{"sceneId": "s1", "elementId": "shared"}
	store.Obj(s2["base"])["elements"] = []any{ref}
	d["scenes"] = append(store.List(d["scenes"]), s2)
	d["slides"] = append(store.List(d["slides"]), O{"id": "p2", "sceneId": "s2", "title": "Two"})
	store.Obj(store.List(d["sections"])[0])["slideIds"] = []any{"p1", "p2"}
	e, w := nativeEditorTest(t, d, "en", 1340, 850)
	before := store.Digest(e.h.doc.Read().Doc)
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	e.navFilter.Set("NO SUCH THING")
	w.Frame()
	if !w.HasText(e.h.prefs.T("navNoMatch")) {
		t.Fatal("search", w.Texts())
	}
	e.navFilter.Set("fir")
	w.Frame()
	if err := w.Click("First · shared"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if !slices.Equal(e.selection, []string{"shared"}) || e.h.sceneID != "s1" {
		t.Fatal(e.selection, e.h.sceneID)
	}
	if err := w.Click(e.h.prefs.T("linksNav")); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	saveNativeUI(t, w, "workspace-links")
	if err := w.Click("Second · /scenes/@s2/elements/@shared"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if !slices.Equal(e.selection, []string{"shared"}) || e.h.sceneID != "s2" {
		t.Fatal(e.selection, e.h.sceneID)
	}
	if err := w.Click("First · /scenes/@s1/elements/@shared"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if e.h.sceneID != "s1" || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("lost target or modified source")
	}
}

func waitNav(t *testing.T, w *ui.Tester, label string) {
	t.Helper()
	end := time.Now().Add(7 * time.Second)
	for time.Now().Before(end) {
		w.Frame()
		if w.HasText(label) {
			return
		}
		time.Sleep(4 * time.Millisecond)
	}
	t.Fatal("navigator never showed", label, w.Texts())
}

func TestNavigatorReview(t *testing.T) {
	config := t.TempDir()
	for _, key := range []string{"AppData", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, config)
	}
	cache := store.LocalReviews()
	if rel, err := filepath.Rel(config, cache.Dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("review cache not isolated")
	}
	doc, _ := store.NewExample("flow", "en", "")
	e, w := nativeEditorTest(t, doc, "en", 1370, 905)
	r := e.h.doc.Read()
	before := store.Digest(r.Doc)
	groups := []store.ChangeGroup{
		{ID: "title", Title: "Move title", Operations: []any{patchObject("scene", "title", O{"x": 125.})}},
		{ID: "series", Title: "Move series", Operations: []any{patchObject("scene", "series", O{"x": 180.})}},
	}
	p, _, err := store.PrepareProposal(r, store.Task{Mode: "proposal", Reason: "Layout suggestions"}, groups)
	if err != nil {
		t.Fatal(err)
	}
	if err = cache.Save(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	count := 0
	if err = cache.Visit(ctx, r.DocumentID(), func(q *store.Proposal) { count++; cancel() }); err != context.Canceled || count != 1 {
		t.Fatal("review scan ignored cancellation", err, count)
	}
	if list, err := listReviewGroups(t.Context(), "unrelated"); err != nil || len(list) != 0 {
		t.Fatal("review leaked across documents", err, list)
	}
	// Protect against both replacements during async selection and stale IDs.
	for _, bad := range []O{
		{"proposal": p.ID, "digest": "obsolete", "group": "series"},
		{"proposal": p.ID, "digest": p.Digest, "group": "missing"},
	} {
		d := openTestForm(t, w, e, "proposalEditor", bad)
		end := time.Now().Add(7 * time.Second)
		for d.busy.Peek() && time.Now().Before(end) {
			time.Sleep(4 * time.Millisecond)
			w.Frame()
		}
		w.Frame()
		if d.err.Peek() != d.T("navProposalChanged") || w.HasText(d.T("reviewCurrent")) || store.Digest(e.h.doc.Read().Doc) != before {
			t.Fatal("stale group", d.err.Peek(), w.Texts())
		}
		d.dismiss()
		w.Advance(240 * time.Millisecond)
		w.Frame()
	}
	e.h.shell.SwitchWorkspace(desktop.ReviewWorkspace)
	waitNav(t, w, groups[1].Title)
	saveNativeUI(t, w, "workspace-review")
	if err = w.Click(e.h.prefs.T("navReviewGroup") + " · " + groups[1].Title); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	w.Advance(220 * time.Millisecond)
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || !d.active() {
		t.Fatal("no proposal", w.Texts())
	}
	waitForm(t, w, d)
	if !w.HasText(d.T("reviewCurrent")) || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("preview", w.Texts())
	}
	saveNativeUI(t, w, "workspace-comparison")
	if err = w.Click(d.T("reviewAccept")); err != nil {
		t.Fatal(err)
	}
	waitForm(t, w, d)
	sc := e.h.doc.Read().Book.Get("scenes", "scene")
	if store.Definition(sc, "series")["x"] != 180. || store.Definition(sc, "title")["x"] == 125. {
		t.Fatal("applied unrelated changes", store.Definition(sc, "series"), store.Definition(sc, "title"))
	}
	waitNav(t, w, groups[0].Title)
	if err = e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("undo", err)
	}
}
