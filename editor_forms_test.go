package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func waitForm(t *testing.T, w *ui.Tester, d *editDialog) {
	t.Helper()
	end := time.Now().Add(9 * time.Second)
	for d.busy.Peek() && time.Now().Before(end) {
		time.Sleep(4 * time.Millisecond)
		w.Frame()
	}
	w.Frame()
	if d.busy.Peek() || d.err.Peek() != "" {
		t.Fatalf("%s failed: %s busy %t", d.kind, d.err.Peek(), d.busy.Peek())
	}
}
func openTestForm(t *testing.T, w *ui.Tester, e *nativeEditor, kind string, extra O) *editDialog {
	t.Helper()
	if err := e.h.author(kind, extra); err != nil {
		t.Fatal(kind, err)
	}
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || !d.active() || d.build == nil {
		t.Fatal("no form", kind)
	}
	return d
}
func submitTestForm(t *testing.T, w *ui.Tester, d *editDialog) {
	t.Helper()
	if err := w.Click(d.ok); err != nil {
		t.Fatal(err, d.kind, w.Texts())
	}
	waitForm(t, w, d)
	if d.active() {
		t.Fatal("form still open", d.err.Peek())
	}
	w.Advance(220 * time.Millisecond)
	w.Frame()
}
func TestNativeEditorForms(t *testing.T) {
	for _, kind := range strings.Fields("table chart equation code markdown image figure") {
		t.Run(kind, func(t *testing.T) {
			e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1240, 790)
			before := store.Digest(e.h.doc.Read().Doc)
			var extra O
			if kind == "image" || kind == "figure" {
				asset, err := store.Resource("Example.svg", "image/svg+xml", "example", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="80" height="40" fill="#00f"/></svg>`))
				if err != nil {
					t.Fatal(err)
				}
				list := []O{asset}
				if kind == "figure" {
					list = append(list, asset)
				}
				extra = O{"assets": list}
			}
			d := openTestForm(t, w, e, kind, extra)
			saveNativeUI(t, w, "form-"+kind)
			if kind == "code" {
				w.RightClickAt(ui.Point{X: 360, Y: 285})
				checkMenu(t, w, "全选")
				if err := w.Click("全选"); err != nil {
					t.Fatal(err)
				}
				w.Type("print(45)")
				w.Frame()
			}
			if err := w.Click(d.T("draftPreview")); err != nil {
				t.Fatal(err, w.Texts())
			}
			waitForm(t, w, d)
			if d.previewImage.Peek() == nil || before != store.Digest(e.h.doc.Read().Doc) {
				t.Fatal("preview not isolated")
			}
			saveNativeUI(t, w, "preview-"+kind)
			submitTestForm(t, w, d)
			if len(e.selection) != 1 {
				t.Fatal("not selected", w.Texts())
			}
			o := store.Definition(d.local(), e.selection[0])
			if o["type"] != kind || kind == "code" && o["source"] != "print(45)" {
				t.Fatal(o)
			}
			if kind == "figure" && len(store.List(d.deck()["assets"])) != 1 {
				t.Fatal("asset deduplication")
			}
			if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
				t.Fatal("undo", err)
			}
		})
	}
}
func TestDataSheetPreservesTypesAndIDs(t *testing.T) {
	a, err := dataSheet("Head\tP\nH\t2", nil, "dataset", "title")
	if err != nil {
		t.Fatal(err)
	}
	row := recAt(store.List(a["rows"]), 0)
	row["id"] = "kept"
	a0 := store.Obj(row["values"])
	a0["c2"] = float64(2)
	a0["c1"] = "h\"\t\na"
	b, err := dataSheet(dataTSV(a), a, "dataset", "title")
	if err != nil || store.Digest(a) != store.Digest(b) {
		t.Fatal(b, err)
	}
}

func TestNativeEditorDesignTools(t *testing.T) {
	for _, kind := range strings.Fields("pageSize themeEditor masters savedLayout batchLayout editRoutes frameOrder alignObjects layoutBox styleOrigin") {
		t.Run(kind, func(t *testing.T) {
			doc, _ := store.NewExample("comparison", "zh", "")
			e, w := nativeEditorTest(t, doc, "zh", 1240, 790)
			if err := e.h.act("text", ""); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			d := openTestForm(t, w, e, kind, nil)
			if d.draft == nil {
				t.Fatal(kind, w.Texts())
			}
			if kind == "pageSize" {
				if err := w.Click("960 × 720"); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "styleOrigin" {
				if !w.HasText(d.T("resolvedAppearance")) {
					t.Fatal(w.Texts())
				}
				return
			}
			d.showDraft()
			waitForm(t, w, d)
			saveNativeUI(t, w, "design-"+kind)
			submitTestForm(t, w, d)
			if kind == "pageSize" {
				if x, _ := store.Viewport(e.h.doc.Read().Doc); x != 960 {
					t.Fatal(x)
				}
			}
		})
	}
}

func TestNativeDeliveryPanels(t *testing.T) {
	t.Setenv("DZS_BROWSER", "unavailable-browser.exe")
	for _, kind := range []string{"html", "png", "pdf", "pptx", "mp4", "sequence"} {
		t.Run(kind, func(t *testing.T) {
			doc, _ := store.NewExample("comparison", "en", "")
			e, w := nativeEditorTest(t, doc, "en", 1190, 768)
			d := openTestForm(t, w, e, "deliver", O{"format": kind})
			saveNativeUI(t, w, "output-"+kind)
			if !w.HasText(d.T("outputPreflight")) {
				t.Fatal(w.Texts())
			}
			if err := w.Click(d.T("outputPreflight")); err != nil {
				t.Fatal(err)
			}
			waitForm(t, w, d)
			if d.msg.Peek() == "" {
				t.Fatal("missing summary", w.Texts())
			}
		})
	}
}

func TestNativeEditorStartAndLibrary(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1300, 790)
	e.h.starterRevision = e.h.doc.Read().Revision
	e.h.files.recent = []string{"examples/dzs/geometry.dzs"}
	e.h.refresh()
	w.Frame()
	saveNativeUI(t, w, "starter")
	p := e.h.prefs
	if err := w.Click(p.T("fileLibrary")); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || d.kind != "file" {
		t.Fatal("file dialog")
	}
	waitForm(t, w, d)
	saveNativeUI(t, w, "library")
	if err := w.RightClick("geometry.dzs"); err != nil {
		t.Fatal(err, w.Texts())
	}
	checkMenu(t, w, p.T("open"))
	w.Key(0, ui.KeyEscape)
	w.Frame()
	d.dismiss()
	w.Frame()
	w.Advance(210 * time.Millisecond)
	w.Frame()
	if e.h.files.panel != nil {
		t.Fatal("not closed")
	}
	if err := w.Click(p.T("allLayouts")); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	saveNativeUI(t, w, "layouts")
	if err := w.Click(p.T("split")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Advance(210 * time.Millisecond)
	w.Frame()
	if len(e.stateAt().Order) == 0 {
		t.Fatal("layout not applied", e.problem)
	}
	if err := e.h.act("fileShare", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	d = e.dialog.Peek()
	if err := w.Click(p.T("fileCheck")); err != nil {
		t.Fatal(err)
	}
	waitForm(t, w, d)
	saveNativeUI(t, w, "share")
	if d.previewImage.Peek() == nil {
		t.Fatal("package preview missing", w.Texts())
	}
	d.dismiss()
	w.Frame()
}

func TestNativeEditorRehearsal(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1240, 790)
	r := e.h.doc.Read()
	plan, err := r.Route("", false)
	if err != nil {
		t.Fatal(err)
	}
	slide := plan.Stops[0].SlideID
	visits := []O{{"slideId": slide, "stepId": "", "visits": 1, "elapsedMs": 4100., "motionMs": 100.}, {"slideId": slide, "stepId": "", "visits": 1, "elapsedMs": 2100., "motionMs": 100.}}
	d := openTestForm(t, w, e, "timings", O{"stops": append(plan.Stops, plan.Stops...), "revision": r.Revision, "visits": visits})
	saveNativeUI(t, w, "rehearsal")
	submitTestForm(t, w, d)
	if value := e.h.doc.Read().Book.Get("slides", slide)["advanceMs"]; store.Num(value, -1) != 3000 {
		t.Fatalf("repeated holds: %v", value)
	}
	rows := []timedStop{{stop: plan.Stops[0]}}
	data := func(list []O) []byte { return []byte(jsonText(O{"format": "deziroslides.timings/1", "visits": list})) }
	if _, err = readTimings(data(visits[:1]), rows); err != nil {
		t.Fatal(err)
	}
	if _, err = readTimings(data(visits), rows); err == nil {
		t.Fatal("accepted duplicate keys")
	}
	visits[0]["motionMs"] = 4500.
	if _, err = readTimings(data(visits[:1]), rows); err == nil {
		t.Fatal("accepted more motion than rehearsal time")
	}
	visits[0]["motionMs"] = 100.
	visits[0]["stepId"] = "ghost"
	if _, err = readTimings(data(visits[:1]), rows); err == nil || err.Error() != "TIMING_MISMATCH" {
		t.Fatal(err)
	}
	d = openTestForm(t, w, e, "recordings", nil)
	waitForm(t, w, d)
	if !strings.Contains(strings.Join(w.Texts(), " "), d.T("recFromStart")) {
		t.Fatal("no recording actions", w.Texts())
	}
	saveNativeUI(t, w, "recordings")
}

func TestNativeEditorCitations(t *testing.T) {
	doc := store.NewPresentation()
	ref := O{"id": "refDemo", "title": "Demonstration", "author": "Example", "year": "2000"}
	doc["references"] = []any{ref}
	e, w := nativeEditorTest(t, doc, "zh", 1240, 820)
	d := openTestForm(t, w, e, "citation", nil)
	saveNativeUI(t, w, "citations")
	if err := w.Click(store.FormatReference(ref)); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	submitTestForm(t, w, d)
	if len(e.h.doc.Read().Book.Cited()) != 1 {
		t.Fatal("missing citation")
	}
	for _, kind := range []string{"autoAgenda", "bibliography", "table", "reference"} {
		d = openTestForm(t, w, e, kind, nil)
		if d.draft == nil {
			t.Fatal(kind, w.Texts())
		}
		d.showDraft()
		waitForm(t, w, d)
		submitTestForm(t, w, d)
	}
	if len(e.h.doc.Read().Book.Pages) != 3 {
		t.Fatal("list pages missing")
	}
}

func TestNativeEditorResources(t *testing.T) {
	doc, _ := store.NewExample("comparison", "zh", "")
	e, w := nativeEditorTest(t, doc, "zh", 1280, 816)
	if err := e.h.act("text", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	d := openTestForm(t, w, e, "fontsAndAssets", nil)
	waitForm(t, w, d)
	saveNativeUI(t, w, "font-report")
	d.showDraft()
	waitForm(t, w, d)
	if d.previewImage.Peek() == nil {
		t.Fatal("missing usage preview", w.Texts())
	}
	submitTestForm(t, w, d)
}

func TestNativeEditorVisualFix(t *testing.T) {
	t.Setenv("DZS_BROWSER", "missing-check-executable")
	doc, err := store.NewExample("flow", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	store.Definition(store.Find(doc, "scenes", "scene"), "title")["x"] = -40.
	e, w := nativeEditorTest(t, doc, "zh", 1280, 880)
	before := store.Digest(e.h.doc.Read().Doc)
	d := openTestForm(t, w, e, "layoutProblems", nil)
	waitForm(t, w, d)
	saveNativeUI(t, w, "visual")
	for i := 0; !w.HasText(d.T("visualFix")) && i < 15; i++ {
		if w.Click(d.T("next")) != nil {
			break
		}
		w.Frame()
	}
	if err := w.Click(d.T("visualFix")); err != nil {
		t.Fatal(err, w.Texts())
	}
	waitForm(t, w, d)
	if !w.HasText(d.T("visualRechecked")) || before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("unsafe preview", w.Texts())
	}
	saveNativeUI(t, w, "visual-preview")
	if err := w.Click(d.T("applyPatch")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if d.active() || before == store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("repair did not apply", d.err.Peek())
	}
	if err := e.h.act("undo", ""); err != nil || before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("undo after repair", err)
	}
}

func TestNativeEditorReview(t *testing.T) {
	config := t.TempDir()
	for _, key := range []string{"AppData", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, config)
	}
	cache := store.LocalReviews()
	if rel, err := filepath.Rel(config, cache.Dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("review cache not isolated")
	}
	doc, _ := store.NewExample("flow", "en", "")
	e, w := nativeEditorTest(t, doc, "zh", 1280, 895)
	r := e.h.doc.Read()
	before := store.Digest(r.Doc)
	cmd := patchObject("scene", "title", O{"x": 120.})
	p, _, err := store.PrepareProposal(r, store.Task{Mode: "proposal", Reason: "Example"}, []store.ChangeGroup{{ID: "title", Title: "Move title", Operations: []any{cmd}}})
	if err != nil {
		t.Fatal(err)
	}
	if err = cache.Save(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	d := openTestForm(t, w, e, "proposalEditor", nil)
	waitForm(t, w, d)
	if !w.HasText(d.T("reviewCurrent")) || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("preview", w.Texts())
	}
	saveNativeUI(t, w, "proposal")
	if err = w.Click(d.T("reviewAccept")); err != nil {
		t.Fatal(err)
	}
	waitForm(t, w, d)
	if d.active() || len(cache.List(r.DocumentID())) != 0 || store.Digest(e.h.doc.Read().Doc) == before {
		t.Fatal("review did not commit", d.err.Peek(), w.Texts())
	}
	if err = e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("undo", err)
	}
}

func TestNativeEditorSemantics(t *testing.T) {
	for _, kind := range strings.Fields("semanticObject guardEditor relationEditor controlEditor componentEditor") {
		t.Run(kind, func(t *testing.T) {
			e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1280, 880)
			for range 2 {
				if err := e.h.act("text", ""); err != nil {
					t.Fatal(err)
				}
				w.Frame()
			}
			before := store.Digest(e.h.doc.Read().Doc)
			d := openTestForm(t, w, e, kind, nil)
			if d.draft == nil {
				t.Fatal("no editable selection", w.Texts())
			}
			d.showDraft()
			waitForm(t, w, d)
			saveNativeUI(t, w, kind)
			submitTestForm(t, w, d)
			if store.Digest(e.h.doc.Read().Doc) == before {
				t.Fatal("no change", kind)
			}
			if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
				t.Fatal("undo", err)
			}
		})
	}
}

func TestNativeEditorComponentUpgrade(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1280, 880)
	if err := e.h.act("text", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	d := openTestForm(t, w, e, "componentEditor", nil)
	submitTestForm(t, w, d)
	original := recAt(store.List(d.local()["instances"]), 0)
	oldDef := store.Str(original["componentId"])
	run := func(mode string, inst O) {
		t.Helper()
		dialog := e.newDialog("componentEditor", 680)
		var change editDraft
		dialog.build = func() {
			if mode == "memberLayoutTool" {
				change = dialog.memberLayout()
			} else {
				change = dialog.manageComponent(mode, inst, store.Find(dialog.deck(), "components", store.Str(inst["componentId"])))
			}
		}
		dialog.transaction(func() ([]any, O, error) { return change() })
		dialog.show()
		w.Frame()
		w.Advance(250 * time.Millisecond)
		w.Frame()
		submitTestForm(t, w, dialog)
	}
	run("paramCopy", original)
	items := store.List(d.local()["instances"])
	if len(items) != 2 {
		t.Fatal("copy", len(items))
	}
	copyID := recID(recAt(items, 1))
	if _, err := e.h.doc.ManualCommands(e.h.doc.Read().Revision, []any{O{"type": "set_parameter", "scene_id": d.scene, "instance_id": copyID, "pinned": true}}, false); err != nil {
		t.Fatal(err)
	}
	e.h.refresh()
	w.Frame()
	run("paramVersion", original)
	if store.Find(d.local(), "instances", copyID)["componentId"] != oldDef || store.Find(d.local(), "instances", recID(original))["componentId"] == oldDef {
		t.Fatal("unexpected upgrade set")
	}
	if err := e.h.act("selection", jsonText([]string{})); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	run("memberLayoutTool", nil)
	if len(store.List(d.local()["relations"])) == 0 {
		t.Fatal("member arrangement missing")
	}
}

func TestNativeEditorOutline(t *testing.T) {
	for _, tab := range []string{"outlineTab", "beatUnit", "beatRoute", "taskTab"} {
		t.Run(tab, func(t *testing.T) {
			doc, _ := store.NewExample("flow", "zh", "")
			e, w := nativeEditorTest(t, doc, "zh", 1280, 850)
			active := false
			if tab == "taskTab" {
				e.h.mcpCancel = func() { active = true }
			}
			kind := "beatEditor"
			if tab == "outlineTab" || tab == "taskTab" {
				kind = "briefEditor"
			}
			d := openTestForm(t, w, e, kind, nil)
			if err := w.Click(d.T(tab)); err != nil {
				t.Fatal(err, w.Texts())
			}
			w.Frame()
			if tab == "outlineTab" || tab == "beatUnit" {
				if err := w.Click(d.T("appendRow")); err != nil {
					t.Fatal(err, w.Texts())
				}
				w.Frame()
			}
			saveNativeUI(t, w, tab)
			submitTestForm(t, w, d)
			if tab == "taskTab" && (active || e.h.authorPolicy.Mode != "proposal") {
				t.Fatal("task not activated", e.h.authorPolicy)
			}
			if tab == "outlineTab" && len(store.List(d.deck()["outline"])) == 0 {
				t.Fatal("missing outline")
			}
			if tab == "beatUnit" && len(store.List(d.local()["beats"])) == 0 {
				t.Fatal("missing beat")
			}
			if tab == "beatRoute" && len(store.List(d.deck()["routes"])) == 0 {
				t.Fatal("missing route")
			}
		})
	}
}

func TestNativeEditorInteractions(t *testing.T) {
	for _, kind := range []string{"eventsEditor", "dataBindings", "subsceneLibrary"} {
		t.Run(kind, func(t *testing.T) {
			e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1280, 880)
			if err := e.h.act("text", ""); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			before := store.Digest(e.h.doc.Read().Doc)
			d := openTestForm(t, w, e, kind, nil)
			add := func(key string) {
				if err := w.Click(d.T(key)); err != nil {
					t.Fatal(err, w.Texts())
				}
				w.Frame()
			}
			switch kind {
			case "eventsEditor":
				add("appendRow")
				add("testAction")
				waitForm(t, w, d)
			case "dataBindings":
				add("appendRow")
				add("bindingGroup")
				add("appendRow")
			case "subsceneLibrary":
				add("sceneNew")
			}
			d.showDraft()
			waitForm(t, w, d)
			saveNativeUI(t, w, kind)
			submitTestForm(t, w, d)
			if store.Digest(e.h.doc.Read().Doc) == before {
				t.Fatal("no changes")
			}
			if kind == "subsceneLibrary" && e.h.sceneID == d.scene {
				t.Fatal("no new scene")
			}
			if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
				t.Fatal("undo", err)
			}
		})
	}
}

func TestNativeSimulation(t *testing.T) {
	doc, _ := store.NewExample("comparison", "zh", "")
	e, w := nativeEditorTest(t, doc, "zh", 1280, 880)
	rev := e.h.doc.Read().Revision
	d := openTestForm(t, w, e, "simulateEvents", nil)
	w.RightClickAt(ui.Point{X: 555, Y: 434})
	checkMenu(t, w, d.T("simulateReset"))
	if strings.Count(strings.Join(w.Texts(), " "), d.T("simulateReset")) < 2 {
		t.Fatal("no simulation menu", w.Texts())
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	w.Advance(240 * time.Millisecond)
	w.Frame()
	for _, label := range []string{"next", "simulateReset"} {
		if err := w.Click(d.T(label)); err != nil {
			t.Fatal(err, w.Texts())
		}
		waitForm(t, w, d)
		k := "0 / 100"
		if label == "next" {
			k = "1 / 100"
			saveNativeUI(t, w, "simulation")
		}
		if !strings.Contains(strings.Join(w.Texts(), " "), k) {
			t.Fatal(k, w.Texts())
		}
	}
	if e.h.doc.Read().Revision != rev {
		t.Fatal("simulation modified document")
	}
}

func TestNativeComparison(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1350, 980)
	before := store.Digest(e.h.doc.Read().Doc)
	d := openTestForm(t, w, e, "compareEditor", nil)
	for _, key := range []string{d.T("newCompare"), d.T("comparePhases"), "50%"} {
		if err := w.Click(key); err != nil {
			t.Fatal(err, w.Texts())
		}
		waitForm(t, w, d)
	}
	saveNativeUI(t, w, "compare-native")
	if d.previewImage.Peek() == nil {
		t.Fatal("no stage")
	}
	submitTestForm(t, w, d)
	r := e.h.doc.Read()
	a := recAt(store.List(r.Doc["links"]), 0)
	if len(linkPoints(a)) != 4 || len(store.List(d.local()["steps"])) != 2 {
		t.Fatal("sample", a)
	}
	d = openTestForm(t, w, e, "semanticLinks", nil)
	saveNativeUI(t, w, "view-links")
	p := linkPoints(a)[0]
	label := componentName(store.Find(r.Doc, "scenes", store.Str(p["sceneId"]))) + " / point   ×"
	if err := w.Click(label); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	submitTestForm(t, w, d)
	edited := linkPoints(recAt(store.List(e.h.doc.Read().Doc["links"]), 0))
	if len(edited) != 3 || edited[0]["sceneId"] == p["sceneId"] {
		t.Fatal("wrong point", edited)
	}
	for range 2 {
		if err := e.h.act("undo", ""); err != nil {
			t.Fatal(err)
		}
	}
	if store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("undo")
	}
}

func TestNativeSpatial(t *testing.T) {
	for _, k := range strings.Fields("spaceLayers spacePlanes spaceTags spaceStyle explode flip focus orbit stack peel front camera") {
		t.Run(k, func(t *testing.T) {
			doc, _ := store.NewExample("comparison", "zh", "")
			e, w := nativeEditorTest(t, doc, "zh", 1290, 920)
			original := store.Digest(e.h.doc.Read().Doc)
			for _, raw := range store.Definitions(store.Find(e.h.doc.Read().Doc, "scenes", e.h.sceneID)) {
				if raw["type"] == "shape" {
					e.selection = append(e.selection, recID(raw))
				}
			}
			if len(e.selection) < 2 {
				t.Fatal("sample")
			}
			kind := k
			if !strings.HasPrefix(kind, "space") {
				kind = "spaceMotion"
			}
			d := openTestForm(t, w, e, kind, O{"action": k})
			if k == "spaceTags" {
				if err := w.Click(d.T("semanticZoom")); err != nil {
					t.Fatal(err, w.Texts())
				}
				w.Frame()
			}
			d.showDraft()
			waitForm(t, w, d)
			if k == "explode" || k == "spaceTags" {
				saveNativeUI(t, w, k)
			}
			submitTestForm(t, w, d)
			undo := 1
			if kind == "spaceMotion" {
				if store.Obj(d.currentStep()["x-space"])["action"] != k {
					t.Fatal("missing preset", e.cv.Index, k)
				}
				if k == "explode" || k == "focus" {
					action := "assemble"
					if k == "focus" {
						action = "restoreCamera"
					}
					d = openTestForm(t, w, e, kind, O{"action": action})
					d.showDraft()
					waitForm(t, w, d)
					submitTestForm(t, w, d)
					undo++
					if store.Obj(d.currentStep()["x-space"])["action"] != action {
						t.Fatal("missing return")
					}
				}
			}
			if store.Digest(e.h.doc.Read().Doc) == original {
				t.Fatal("no change")
			}
			for range undo {
				if err := e.h.act("undo", ""); err != nil {
					t.Fatal(err)
				}
			}
			if store.Digest(e.h.doc.Read().Doc) != original {
				t.Fatal("undo")
			}
		})
	}
}

func TestNativeEditMap(t *testing.T) {
	doc, _ := store.NewExample("matrix", "en", "")
	e, w := nativeEditorTest(t, doc, "en", 1370, 870)
	orig := store.Digest(e.h.doc.Read().Doc)
	d := openTestForm(t, w, e, "spaceMap", nil)
	if cs, _, e := d.draft(); e != nil || len(cs) != 0 {
		t.Fatal("opening map dirtied document", e, cs)
	}
	saveNativeUI(t, w, "editor-map")
	a, b := ui.Point{X: 528, Y: 344}, ui.Point{X: 607, Y: 359}
	w.Drag(a, b)
	w.Frame()
	if commands, _, e := d.draft(); e != nil || len(commands) != 1 || store.Num(store.Obj(store.Obj(store.Obj(commands[0])["patch"])["frame"])["x"], 0) <= 0 {
		t.Fatal("drag", commands, e)
	}
	w.RightClickAt(b)
	checkMenu(t, w, d.T("mapCapture"))
	if strings.Count(strings.Join(w.Texts(), " "), d.T("mapCapture")) < 2 {
		t.Fatal(w.Texts())
	}
	w.Key(0, ui.KeyEscape)
	w.Advance(240 * time.Millisecond)
	w.Frame()
	for _, k := range []string{"mapCapture", "mapNest", "mapTrail", "mapLink"} {
		if err := w.Click(d.T(k)); err != nil {
			t.Fatal(k, err, w.Texts())
		}
		waitForm(t, w, d)
	}
	d.showDraft()
	waitForm(t, w, d)
	saveNativeUI(t, w, "editor-map-route")
	submitTestForm(t, w, d)
	if len(store.Obj(d.slide()["frame"])) == 0 || len(store.List(d.deck()["routes"])) == 0 {
		t.Fatal("map or route missing")
	}
	if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != orig {
		t.Fatal("undo", err)
	}
}

func TestNativeMotionStyles(t *testing.T) {
	for _, scope := range []string{"doc", "objects", "pages"} {
		t.Run(scope, func(t *testing.T) {
			doc, _ := store.NewExample("comparison", "zh", "")
			e, w := nativeEditorTest(t, doc, "zh", 1290, 900)
			orig := store.Digest(e.h.doc.Read().Doc)
			var extra O
			if scope == "objects" {
				e.selection = []string{"title"}
			} else if scope == "pages" {
				extra = O{"slides": []string{e.h.slideID}}
			}
			d := openTestForm(t, w, e, "motionStyle", extra)
			d.showDraft()
			waitForm(t, w, d)
			if d.player.Peek() == nil {
				t.Fatal("no style preview")
			}
			saveNativeUI(t, w, "styles-"+scope)
			submitTestForm(t, w, d)
			if store.Digest(e.h.doc.Read().Doc) == orig {
				t.Fatal("no changes")
			}
			if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != orig {
				t.Fatal("undo", err)
			}
		})
	}
}

func TestNativeTimeline(t *testing.T) {
	doc, _ := store.NewExample("comparison", "zh", "")
	e, w := nativeEditorTest(t, doc, "zh", 1270, 900)
	d := openTestForm(t, w, e, "timeEditor", nil)
	d.showDraft()
	waitForm(t, w, d)
	if d.player.Peek() == nil || d.player.Peek().index != 1 {
		t.Fatal("wrong stop")
	}
	saveNativeUI(t, w, "timeline")
	submitTestForm(t, w, d)
	if e.cv.Index != 1 {
		t.Fatal(e.cv.Index)
	}
}

func TestNativeTransitionLibrary(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1290, 940)
	before := store.Digest(e.h.doc.Read().Doc)
	start := e.h.slideID
	d := openTestForm(t, w, e, "motionLibrary", nil)
	d.showDraft()
	waitForm(t, w, d)
	saveNativeUI(t, w, "motion-library")
	submitTestForm(t, w, d)
	if e.h.slideID == start || len(e.pages()) != 2 {
		t.Fatal("not inserted", e.h.slideID)
	}
	d = openTestForm(t, w, e, "motionTransition", nil)
	if err := w.Click(d.T("cut")); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Advance(200 * time.Millisecond)
	w.Frame()
	if err := w.Click(d.T("morph")); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Advance(200 * time.Millisecond)
	w.Frame()
	d.showDraft()
	waitForm(t, w, d)
	view := d.player.Peek()
	if view == nil || view.index != 1 || view.plan.At(1).Transition == nil || view.plan.At(1).Transition.Type != "morph" {
		t.Fatal("no transition", view, d.err.Peek())
	}
	saveNativeUI(t, w, "transition-panel")
	submitTestForm(t, w, d)
	if store.Obj(d.slide()["transition"])["type"] != "morph" {
		t.Fatal("wrong transition")
	}
	for range 2 {
		if e := e.h.act("undo", ""); e != nil {
			t.Fatal(e)
		}
	}
	if before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("undo")
	}
}

func TestNativeMotionStudio(t *testing.T) {
	for _, kind := range []string{"motionEditor", "motionAdvanced", "motionArrange", "appearance", "view"} {
		t.Run(kind, func(t *testing.T) {
			doc, _ := store.NewExample("comparison", "zh", "")
			e, w := nativeEditorTest(t, doc, "zh", 1300, 920)
			orig := store.Digest(e.h.doc.Read().Doc)
			e.selection = []string{"title"}
			tool := kind
			if kind == "appearance" || kind == "view" {
				tool = "motionEditor"
			}
			d := openTestForm(t, w, e, tool, nil)
			click := func(k string) {
				if err := w.Click(k); err != nil {
					t.Fatal(k, err, w.Texts())
				}
				w.Frame()
			}
			switch kind {
			case "motionAdvanced":
				click(d.T("motionAdd") + "   ＋")
				click(d.T("motionCopy"))
			case "appearance":
				click(d.T("motionAppearance"))
				click(d.T("fx.arrow"))
			case "view":
				click(d.T("fx.savedViews"))
				click(d.T("appendRow"))
			}
			d.showDraft()
			waitForm(t, w, d)
			saveNativeUI(t, w, kind)
			if d.player.Peek() == nil {
				t.Fatal("missing preview")
			}
			submitTestForm(t, w, d)
			if store.Digest(e.h.doc.Read().Doc) == orig {
				t.Fatal("not saved")
			}
			s := d.local()
			if kind == "appearance" {
				if store.Obj(store.Definition(s, "title")["appearance"])["arrow"] != false {
					t.Fatal("no appearance")
				}
			} else if kind == "view" {
				if len(store.List(s["namedViews"])) != 1 {
					t.Fatal("no pose")
				}
			} else {
				n := 0
				for _, raw := range store.List(s["steps"]) {
					n += len(store.List(store.Obj(raw)["motion"]))
				}
				if n == 0 || n != 2 && kind == "motionAdvanced" {
					t.Fatal("wrong motion count", n)
				}
			}
			if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != orig {
				t.Fatal("undo", err)
			}
		})
	}
}
