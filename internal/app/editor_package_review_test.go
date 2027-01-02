package app

import (
	"os"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func TestPackageShelfInsertExistingExample(t *testing.T) {
	r := shelfAcademic(t)
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1230, 745)
	d := openTestForm(t, w, e, "componentShelf", nil)
	waitForm(t, w, d)
	d.viewPackage(r, "flow", nil)
	waitForm(t, w, d)
	v := shelfDialog(t, e, w, "pkgPreviewFile")
	shelfClick(t, w, v, "pkgOpenScene")
	v = shelfDialog(t, e, w, "file")
	if w.HasText(v.T("editScene")) || e.h.files.panel == nil || e.h.files.panel.data["embedded"] != true {
		t.Fatal("unbacked scene offered source editor")
	}
	if count := len(e.h.doc.Read().Book.Pages); count != 1 {
		t.Fatal("inserted before approval", count)
	}
	shelfClick(t, w, v, "fileInsert")
	if count := len(e.h.doc.Read().Book.Pages); count != 2 {
		t.Fatal("failed insertion", count)
	}
	if !e.h.doc.History(false) || len(e.h.doc.Read().Book.Pages) != 1 {
		t.Fatal("insertion cannot be undone")
	}
}
func TestPackageShelfPendingAndConflict(t *testing.T) {
	src, err := os.ReadFile("../../examples/lua/figure.lua")
	if err != nil {
		t.Fatal(err)
	}
	opt := compose.Local()
	opt.Runner = luahost.Run
	c, err := compose.Run(t.Context(), store.Snapshot{}, compose.Request{Source: string(src)}, opt)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := c.Preview(store.Task{})
	if err != nil {
		t.Fatal(err)
	}
	doc := store.Copy(plan.Doc)
	sc := store.Find(doc, "scenes", "harmonics")
	bar := func(s O) O { return store.Obj(store.Definition(s, "orbit")["style"]) }
	bar(sc)["border"] = "#ee00cc"
	b := store.Obj(store.List(sc[compose.Bindings])[0])
	next := strings.Replace(string(src), "#61DAFB", "#ffaa11", 1)
	b["source"], b["pending_digest"] = next, contract.Digest([]byte(next))
	e, w := nativeEditorTest(t, doc, "en", 1360, 810)
	for attempt := 0; attempt < 2; attempt++ {
		d := openTestForm(t, w, e, "generatedItem", O{"binding_id": "script"})
		if !w.HasText(d.T("pkgChanged")) {
			t.Fatal("missing pending warning")
		}
		shelfClick(t, w, d, "pkgGrant")
		shelfClick(t, w, d, "pkgPreviewRun")
		v := shelfDialog(t, e, w, "pkgReview")
		if !w.HasText(v.T("pkgKeep")) || !w.HasText(v.T("pkgUseNew")) || w.HasText(v.T("pkgRetry")) {
			t.Fatal("unclear review", w.Texts())
		}
		if attempt == 0 {
			saveNativeUI(t, w, "s5-conflict")
			v.dismiss()
			w.Frame()
			if e.h.doc.Read().Undo || bar(d.local())["border"] != "#ee00cc" {
				t.Fatal("close discarded original")
			}
		} else {
			t.Setenv("DZS_DISABLE_LUA", "1")
			shelfClick(t, w, v, "pkgUseNew")
			if bar(d.local())["border"] != "#ffaa11" {
				t.Fatal("did not apply inspected result", bar(d.local()))
			}
			if !e.h.doc.History(false) || e.h.doc.Read().Undo || bar(d.local())["border"] != "#ee00cc" {
				t.Fatal("one undo did not restore")
			}
		}
	}
}
