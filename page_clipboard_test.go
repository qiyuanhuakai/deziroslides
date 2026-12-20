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

func TestSelectionTransferPreservesEditorTypesAndData(t *testing.T) {
	source := clipboardBook(t)
	clip, err := store.CopyObjects(source, "qaSceneNorth", 0, []string{"plot", "sheet", "label", "local", "ref"})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.List(clip["datasets"])) != 1 || len(store.List(clip["externalLabels"])) != 0 {
		t.Fatal("unexpected dependencies")
	}
	d := store.NewPresentation()
	d["datasets"] = []any{O{"id": "qaData", "rows": []any{}}}
	dest, err := store.New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	base := dest.Read()
	var selected []string
	_, err = dest.Change(base.Revision, false, func(d O, plan *store.Plan) error {
		selected, err = store.PasteObjects(d, plan, "s1", 0, "global", clip, false)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	after := dest.Read()
	if len(selected) != 5 || len(store.List(after.Doc["datasets"])) != 2 {
		t.Fatal("wrong object or dataset count")
	}
	scene := after.Book.Get("scenes", "s1")
	for i, kind := range []string{"chart", "table", "text", "text", "reference"} {
		el := store.Definition(scene, selected[i])
		if el["type"] != kind || el["x-kind"] != nil || el["x-dataset"] != nil {
			t.Fatal("not editable", kind)
		}
	}
	chart := store.Definition(scene, selected[0])
	table := store.Definition(scene, selected[1])
	if chart["datasetId"] == "qaData" || chart["datasetId"] != table["datasetId"] {
		t.Fatal("dataset collision")
	}
	if store.Obj(store.Definition(scene, selected[2])["style"])["color"] != "#7847ae" || store.Obj(store.Definition(scene, selected[3])["style"])["color"] != "#336699" {
		t.Fatal("appearance changed")
	}
	if store.Obj(store.Definition(scene, selected[4])["referenceKey"])["elementId"] != selected[0] {
		t.Fatal("label points outside copy")
	}
	dest.History(false)
	if dest.Read().Plan != base.Plan {
		t.Fatal("orphan import after undo")
	}
}

func TestDuplicateRetainsMasterInheritance(t *testing.T) {
	p := clipboardBook(t)
	clip, e := store.CopyObjects(p, "qaSceneNorth", 0, []string{"label", "local"})
	if e != nil {
		t.Fatal(e)
	}
	dst := store.Copy(p.Doc)
	ids, e := store.PasteObjects(dst, p, "qaSceneNorth", 0, "global", clip, true)
	if e != nil {
		t.Fatal(e)
	}
	if store.Obj(store.Definition(store.Find(dst, "scenes", "qaSceneNorth"), ids[0])["style"])["color"] != nil {
		t.Fatal("inherited value became a local override")
	}
	store.Obj(store.Obj(store.Find(dst, "masters", "qaMaster")["styles"])["Heading"])["color"] = "#123456"
	plan, e := store.Compile(dst)
	if e != nil {
		t.Fatal(e)
	}
	els := plan.Book.Scenes["qaSceneNorth"].Base.Elements
	if store.Obj(els[ids[0]]["style"])["color"] != "#123456" || store.Obj(els[ids[1]]["style"])["color"] != "#336699" {
		t.Fatal("wrong inherited or local style")
	}
}
