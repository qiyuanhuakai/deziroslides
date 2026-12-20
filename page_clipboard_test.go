package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func clipboardBook(t *testing.T) *store.Plan {
	t.Helper()
	data, err := os.ReadFile("scripts/testdata/book.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Initial []any }
	if err = json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	d, err := store.New(store.NewPresentation(), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Commands(d.Read().Revision, f.Initial, false, false); err != nil {
		t.Fatal(err)
	}
	return d.Read().Plan
}

func TestClipboardDoesNotBindToCoincidentalTargets(t *testing.T) {
	p := clipboardBook(t)
	clip, err := store.CopyPages(p, []any{"qaSouth"})
	if err != nil {
		t.Fatal(err)
	}
	clip["workspace"] = "source"
	s := store.Find(clip, "scenes", "qaSceneSouth")
	s["events"] = []any{O{"id": "go", "actions": []any{O{"type": "jump", "slideId": "qaNorth"}}}}
	same := store.Copy(clip)
	warnings, err := prepareClipboard(same, p.Book, "source")
	if err != nil || len(warnings) > 0 {
		t.Fatal("original link changed")
	}
	warnings, err = prepareClipboard(clip, p.Book, "different")
	if err != nil || len(warnings) != 2 {
		t.Fatal("expected two warnings", warnings, err)
	}
	if len(store.List(s["events"])) != 0 || store.Definition(s, "ref")["type"] != "text" || store.Definition(s, "ref")["content"] != "Plot 1" {
		t.Fatal("detached label or jump incorrect")
	}
	dst := store.Copy(p.Doc)
	if _, err = store.PastePages(dst, clip, "qaNorth"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Compile(dst); err != nil {
		t.Fatal(err)
	}
}

func TestClipboardRemapsBothSidesInBatch(t *testing.T) {
	p := clipboardBook(t)
	clip, err := store.CopyPages(p, []any{"qaSouth", "qaNorth"})
	if err != nil {
		t.Fatal(err)
	}
	warnings, err := prepareClipboard(clip, p.Book, "other")
	if err != nil || len(warnings) != 0 {
		t.Fatal(warnings, err)
	}
	dst := store.Copy(p.Doc)
	first, err := store.PastePages(dst, clip, "qaNorth")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := store.Compile(dst)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := plan.Book.Page(first)
	newTarget := plan.Book.Pages[page.Number].SceneID()
	label := store.Definition(plan.Book.Get("scenes", page.SceneID()), "ref")
	if store.Obj(label["referenceKey"])["sceneId"] != newTarget || newTarget == "qaSceneNorth" {
		t.Fatal("incorrect cross-page reference")
	}
}
