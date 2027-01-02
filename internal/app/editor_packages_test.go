package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func shelfDialog(t *testing.T, e *nativeEditor, w *ui.Tester, kind string) *editDialog {
	t.Helper()
	for i := 0; i < 3; i++ {
		w.Frame()
		w.Advance(250 * time.Millisecond)
		if d := e.dialog.Peek(); d != nil {
			waitForm(t, w, d)
		}
	}
	d := e.dialog.Peek()
	if d == nil || d.kind != kind || !d.active() {
		t.Fatalf("wanted %s, texts %v", kind, w.Texts())
	}
	return d
}
func shelfClick(t *testing.T, w *ui.Tester, d *editDialog, key string) {
	t.Helper()
	if err := w.Click(d.T(key)); err != nil {
		t.Fatal(err, key, w.Texts())
	}
	waitForm(t, w, d)
}

func TestPackageShelfImportAndRemove(t *testing.T) {
	t.Setenv("DZS_PACKAGE_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "local.dzsp")
	raw, err := dzsp.PackFS(t.Context(), os.DirFS("../../examples/extensions/leaf"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	e, w := nativeEditorTest(t, store.NewPresentation(), "en", 1260, 760)
	before := e.h.doc.Read()
	if err = e.h.load("open", path); err != nil {
		t.Fatal(err)
	}
	d := shelfDialog(t, e, w, "pkgImport")
	if !w.HasText(d.T("pkgScripts")) {
		t.Fatal(w.Texts())
	}
	saveNativeUI(t, w, "s5-import")
	if err = os.WriteFile(path, []byte("changed after review"), 0600); err != nil {
		t.Fatal(err)
	}
	shelfClick(t, w, d, "pkgInstall")
	d = shelfDialog(t, e, w, "componentShelf")
	idx, err := pkgmanager.User().List()
	if err != nil || len(idx.Packages) != 1 || idx.Packages[0].Package.SHA256 != contract.Digest(raw) {
		t.Fatal(err, idx)
	}
	if len(d.shelfRows(&libraryIndex{index: idx}, "pkgBrowse", "标签 leaves", false)) != 2 {
		t.Fatal("search")
	}
	shelfClick(t, w, d, "pkgManage")
	shelfClick(t, w, d, "pkgShowDetails")
	d = shelfDialog(t, e, w, "pkgShowDetails")
	shelfClick(t, w, d, "pkgRemove")
	d = shelfDialog(t, e, w, "pkgRemove")
	shelfClick(t, w, d, "pkgRemove")
	shelfDialog(t, e, w, "componentShelf")
	if i, err := pkgmanager.User().List(); err != nil || len(i.Packages) != 0 {
		t.Fatal(err, i)
	}
	if before.Revision != e.h.doc.Read().Revision {
		t.Fatal("import edited document")
	}
}
func shelfAcademic(t *testing.T) pkgmanager.Record {
	t.Helper()
	idx, err := pkgmanager.User().List()
	if err != nil {
		t.Fatal(err)
	}
	r, err := idx.Find("org.deziro.academic")
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestPackageShelfTemplateAndDetach(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1400, 870)
	before := e.h.doc.Read()
	d := openTestForm(t, w, e, "componentShelf", nil)
	waitForm(t, w, d)
	saveNativeUI(t, w, "s5-shelf")
	r := shelfAcademic(t)
	d.viewPackage(r, "paper", nil)
	waitForm(t, w, d)
	d = shelfDialog(t, e, w, "pkgAccess")
	saveNativeUI(t, w, "s5-template")
	shelfClick(t, w, d, "pkgPreview")
	v := shelfDialog(t, e, w, "pkgReview")
	if e.h.doc.Read().Revision != before.Revision {
		t.Fatal("preview committed")
	}
	saveNativeUI(t, w, "s5-candidate")
	shelfClick(t, w, v, "pkgRetry")
	d = shelfDialog(t, e, w, "pkgAccess")
	shelfClick(t, w, d, "pkgPreview")
	v = shelfDialog(t, e, w, "pkgReview")
	shelfClick(t, w, v, "pkgInsertHere")
	applied := e.h.doc.Read()
	if applied.Revision == before.Revision || !applied.Undo {
		t.Fatal("missing edit")
	}
	list := compose.Describe(applied.Doc, d.scene, nil)
	if len(list) != 1 || list[0].Objects < 1 {
		t.Fatal(list)
	}
	id := list[0].ID
	var member string
	for key, el := range e.stateAt().Elements {
		if compose.Owner(el) == id {
			member = key
			break
		}
	}
	if member == "" || e.generatedOwner(member) != id {
		t.Fatal("missing bound member", id)
	}
	e.choose([]string{member})
	w.Frame()
	if !w.HasText(d.T("generatedItem")) {
		t.Fatal("missing inspector action", w.Texts())
	}
	shelfClick(t, w, v, "generatedItem")
	v = shelfDialog(t, e, w, "pkgAccess")
	shelfClick(t, w, v, "pkgDetach")
	v = shelfDialog(t, e, w, "pkgDetachInfo")
	shelfClick(t, w, v, "pkgDetach")
	if len(compose.Describe(e.h.doc.Read().Doc, d.scene, nil)) != 0 || e.generatedOwner(member) != "" || e.stateAt().Elements[member] == nil {
		t.Fatal("failed detach")
	}
	if !e.h.doc.History(false) || len(compose.Describe(e.h.doc.Read().Doc, d.scene, nil)) != 1 {
		t.Fatal("detach undo")
	}
	if !e.h.doc.History(false) || len(compose.Describe(e.h.doc.Read().Doc, d.scene, nil)) != 0 || e.h.doc.Read().Undo {
		t.Fatal("insert was not atomic")
	}
}

func TestPackageShelfSourceNeedsApproval(t *testing.T) {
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
	first, err := c.Preview(store.Task{})
	if err != nil {
		t.Fatal(err)
	}
	e, w := nativeEditorTest(t, first.Doc, "zh", 1310, 832)
	d := openTestForm(t, w, e, "generatedItem", O{"binding_id": "script"})
	if !w.HasText("振幅") {
		t.Fatal(w.Texts())
	}
	h := e.h.doc.Read()
	shelfClick(t, w, d, "pkgSource")
	saveNativeUI(t, w, "s5-source")
	if err = d.apply(); err == nil || !strings.Contains(err.Error(), d.T("pkgNoAccess")) || d.busy.Peek() {
		t.Fatal("source inspection granted execution", err)
	}
	shelfClick(t, w, d, "pkgSource")
	shelfClick(t, w, d, "pkgGrant")
	shelfClick(t, w, d, "pkgPreviewRun")
	v := shelfDialog(t, e, w, "pkgReview")
	if h.Revision != e.h.doc.Read().Revision {
		t.Fatal("ran on live document")
	}
	v.dismiss()
	w.Frame()
	if h.Revision != e.h.doc.Read().Revision || e.h.doc.Read().Undo {
		t.Fatal("closing changed document")
	}
}

func TestPackageShelfFilePreview(t *testing.T) {
	r := shelfAcademic(t)
	e, w := nativeEditorTest(t, store.NewPresentation(), "en", 1210, 750)
	d := openTestForm(t, w, e, "componentShelf", nil)
	waitForm(t, w, d)
	d.viewPackage(r, "flow", nil)
	waitForm(t, w, d)
	v := shelfDialog(t, e, w, "pkgPreviewFile")
	saveNativeUI(t, w, "s5-example")
	h := e.h.doc.Read()
	shelfClick(t, w, v, "pkgOpenProject")
	if next := e.h.doc.Read(); next.Revision == h.Revision || next.Path != "" || next.Book == nil {
		t.Fatal("not independent")
	}
}

func TestPackageShelfStructuredFields(t *testing.T) {
	p := contract.Schema{Type: "object", Properties: map[string]contract.Schema{
		"labels": contract.Array(contract.Schema{Type: "string"}, 1, 3),
		"rows":   contract.Array(contract.Record(map[string]contract.Schema{"id": {Type: "string"}, "qty": {Type: "integer"}}), 1, 8),
		"note":   {Type: "string"}, "scale": {Type: "number", Default: 1.5},
	}, Required: []string{"labels", "rows"}}
	file := filepath.Join(t.TempDir(), "values.csv")
	if err := os.WriteFile(file, []byte("id,qty\na,2\nb,4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := readFieldData(t.Context(), file, p.Properties["rows"])
	if err != nil {
		t.Fatal(err)
	}
	form := newLibraryForm(p, O{"rows": rows, "labels": []any{"one", "two"}})
	data, err := form.read()
	if err != nil || len(data) != 3 || data["scale"] != 1.5 || len(store.List(data["rows"])) != 2 {
		t.Fatal(err, data)
	}
	form.fields[0].text.Set("")
	if _, err = form.read(); err == nil {
		t.Fatal("invalid empty array")
	}
}
