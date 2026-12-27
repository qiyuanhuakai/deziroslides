package main

import (
	"testing"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestVisibleThumbnailsReuseResolvedPages(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1280, 800)
	for range 12 {
		if err := e.h.act("page.add", ""); err != nil {
			t.Fatal(err)
		}
	}
	w.Frame()
	pages := e.pages()
	id := pages[len(pages)-1].ID
	for until := time.Now().Add(4 * time.Second); time.Now().Before(until); {
		w.Frame()
		if entry := e.thumbs.entries[id]; entry != nil && entry.ready {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	img, ok := e.thumbs.cache.Get(id)
	if !ok || img == nil {
		t.Fatal("current thumbnail missing", len(e.thumbs.entries))
	}
	if len(e.thumbs.entries) >= len(pages) {
		t.Fatal("queued the whole deck")
	}
	first := e.h.doc.Read()
	_, err := e.h.doc.Change(first.Revision, false, func(d O, _ *store.Plan) error {
		store.Find(d, "slides", id)["note"] = "Changed notes only"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	e.h.refresh()
	w.Frame()
	if after, ok := e.thumbs.cache.Get(id); !ok || after != img {
		t.Fatal("note change redrew the page")
	}
	if err = e.h.act("text", ""); err != nil {
		t.Fatal(err)
	}
	now := e.h.doc.Read()
	if sameThumbnail(first.Plan, now.Plan, id) || !sameThumbnail(first.Plan, now.Plan, pages[0].ID) {
		t.Fatal("invalidated wrong scene")
	}
	if after, ok := e.thumbs.cache.Get(id); ok && after == img {
		t.Fatal("stale page thumbnail")
	}
}
