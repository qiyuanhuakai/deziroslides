package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestRepeatedSaveWhileTyping(t *testing.T) {
	h, _ := testEditor(t, store.NewPresentation(), 0)
	path := filepath.Join(t.TempDir(), "typing.dzs")
	if err := h.doc.Save(path); err != nil {
		t.Fatal(err)
	}
	edit := func(title string) {
		_, err := h.doc.Change(h.doc.Read().Revision, false, func(d O, _ *store.Plan) error { store.Obj(d["meta"])["title"] = title; return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	edit("first")
	first := h.doc.Read()
	h.files.progress = "savingFile"
	h.files.cancel = func() {}
	for _, title := range []string{"second", "third"} {
		edit(title)
		if err := h.requestSave(false); err != nil {
			t.Fatal(err)
		}
	}
	edit("still typing")
	if err := h.doc.SaveSnapshot(t.Context(), path, first, store.SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	h.files.cancel = nil
	h.files.progress = ""
	if err := h.resumeSave(first); err != nil {
		t.Fatal(err)
	}
	p, err := store.OpenProject(path, false)
	if err != nil || store.Obj(p.Doc["meta"])["title"] != "third" || !h.doc.Read().Dirty || store.Obj(h.doc.Read().Doc["meta"])["title"] != "still typing" {
		t.Fatal("queued save dropped or included subsequent edits", err)
	}
	h.files.progress = "savingFile"
	h.files.cancel = func() {}
	if err = h.requestSave(false); err != nil || h.files.queued == nil {
		t.Fatal("missing queued save", err)
	}
	h.cancelWrite()
	if h.files.queued != nil {
		t.Fatal("cancelled write restarted itself")
	}
}

func TestResourceFileBudgets(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "图 片.svg")
	if e := os.WriteFile(file, []byte("<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"16\" height=\"16\"><circle cx=\"8\" cy=\"8\" r=\"4\"/></svg>"), 0600); e != nil {
		t.Fatal(e)
	}
	if a, e := replacementAsset(file); e != nil || a["filename"] != filepath.Base(file) {
		t.Fatal(e)
	}
	if e := os.Truncate(file, (16<<20)+1); e != nil {
		t.Fatal(e)
	}
	if _, e := replacementAsset(file); e == nil || store.FileError(e).Code != "LIMIT_EXCEEDED" {
		t.Fatal("oversized svg read", e)
	}
}

func TestSaveDiagnostic(t *testing.T) {
	h, _ := testEditor(t, store.NewPresentation(), 0)
	for _, lang := range []string{"en", "zh"} {
		h.prefs.Language = lang
		for err, key := range map[error]string{
			dzs.Fail("CONFLICT", "/file/busy"):        "saveFileBusy",
			dzs.Fail("WRITE_FAILED", "/output/space"): "saveDiskFull",
		} {
			help := h.prefs.T(key)
			if key == help || !strings.HasPrefix(h.fileError(err), help) {
				t.Fatal(lang, key, h.fileError(err))
			}
		}
	}
}

func TestOpenDispatch(t *testing.T) {
	h, _ := testEditor(t, store.NewPresentation(), 0)
	dir := t.TempDir()
	sample := func(ext string) string {
		t.Helper()
		file := filepath.Join(dir, "图 例."+ext)
		data, e := os.ReadFile("examples/dzs/minimal." + ext)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(file, data, 0600); e != nil {
			t.Fatal(e)
		}
		return file
	}
	doc, template, scene := sample("dzs"), sample("dzst"), sample("dzss")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(h.load("open", doc))
	original := h.doc.Read()
	if original.Path != doc || original.Origin.ID() == "" || original.Origin.SourceMode {
		t.Fatal("wrong presentation mode")
	}
	act := func(name, mode string) error {
		t.Helper()
		q, _ := json.Marshal(fileRequest{Token: h.files.panel.token, Action: name, Mode: mode})
		return h.fileAction("files.action", string(q))
	}
	for _, q := range []string{"close", "insert"} {
		check(h.load("open", scene))
		if h.files.panel == nil || h.files.panel.mode != "insert" || h.doc.Read().Plan != original.Plan || h.doc.Read().Dirty {
			t.Fatal("scene preview modified canvas")
		}
		check(act(q, "page"))
		if q == "insert" {
			if len(h.doc.Read().Book.Pages) != 2 || !h.doc.History(false) {
				t.Fatal("page insertion")
			}
		}
		if h.doc.Read().Plan != original.Plan || h.doc.Read().Dirty {
			t.Fatal("cancel/undo leaked a change")
		}
	}
	check(h.load("open", template))
	instance := h.doc.Read()
	if instance.Path != "" || instance.Origin.Kind() != dzs.Presentation || instance.Origin.SourceMode {
		t.Fatal("template source writable")
	}
	if e := h.doc.SaveProject(t.Context(), template, store.SaveOptions{Overwrite: true}); e == nil {
		t.Fatal("template overwritten")
	}
	old := chooseProjectFile
	t.Cleanup(func() { chooseProjectFile = old })
	output := filepath.Join(dir, "独立")
	chooseProjectFile = func(o mygo.SaveDialogOptions) (string, error) {
		if filepath.Ext(o.DefaultPath) != ".dzs" {
			t.Fatal(o.DefaultPath)
		}
		return output, nil
	}
	check(h.requestSave(false))
	if h.doc.Read().Path != output+".dzs" {
		t.Fatal("template was not saved as a new presentation")
	}
	for _, item := range []struct{ mode, file, kind string }{{"editTemplate", template, dzs.Template}, {"editScene", scene, dzs.Scene}} {
		check(h.load(item.mode, item.file))
		r := h.doc.Read()
		if r.Path != item.file || !r.Origin.SourceMode || h.model().SourceKind != item.kind {
			t.Fatal("missing source mode")
		}
		check(h.requestSave(false))
		if h.doc.Read().Origin.ID() != r.Origin.ID() {
			t.Fatal("source id changed")
		}
	}
	wrong := filepath.Join(dir, "wrong.dzst")
	check(os.Rename(doc, wrong))
	if err := h.load("open", wrong); !dzs.Is(err, "KIND_MISMATCH") {
		t.Fatal(err)
	}
	check(h.load("inspectFile", wrong))
	if !h.readonly || h.doc.Read().Path != "" || h.save(false) == nil {
		t.Fatal("wrong suffix became writable")
	}
}

func TestCanvasMediaIsScopedAndLazy(t *testing.T) {
	d := store.NewPresentation()
	a, err := store.Resource("demo.png", "image/png", "demo", icon)
	if err != nil {
		t.Fatal(err)
	}
	d["assets"] = []any{a}
	base := store.Obj(store.Obj(store.List(d["scenes"])[0])["base"])
	base["elements"] = []any{O{"id": "asset", "type": "image", "assetId": a["id"], "x": 20, "y": 30, "w": 50, "h": 60}}
	s, e := store.New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "image.dzs")
	if e = s.Save(path); e != nil {
		t.Fatal(e)
	}
	p, e := store.OpenProject(path, false)
	if e != nil {
		t.Fatal(e)
	}
	local := p.Book.Scenes["s1"]
	var m canvasMedia
	view := func(token string) string {
		plan, e := m.plan(token, p.Plan, local)
		if e != nil {
			t.Fatal(e)
		}
		b, e := json.Marshal(plan)
		if e != nil || bytes.Contains(b, []byte(store.Str(a["data"]))) {
			t.Fatal("media included in view", e)
		}
		info := store.Obj(store.Obj(store.Obj(plan.Doc["meta"])["x-assets"])[store.Str(a["id"])])
		url := store.Str(info["localURL"])
		if !strings.HasPrefix(url, resourcePrefix) {
			t.Fatal(url)
		}
		return url
	}
	before := view("first")
	if view("first") != before {
		t.Fatal("new url for every frame")
	}
	serve := func(u string, want int) {
		req := httptest.NewRequest(http.MethodGet, u, nil)
		req.Header.Set("Range", "bytes=8-31")
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		if w.Code != want || want == 206 && !bytes.Equal(w.Body.Bytes(), icon[8:32]) {
			t.Fatal("incorrect media response", w.Code)
		}
	}
	serve(before, 206)
	after := view("next")
	serve(before, 404)
	serve(resourcePrefix+"../LICENSE", 404)
	serve(after, 206)
	b, e := json.Marshal(local)
	if e != nil || !bytes.Contains(b, []byte(store.Str(a["data"]))) || bytes.Contains(b, []byte(resourcePrefix)) {
		t.Fatal("preview leaked into playback")
	}
}
