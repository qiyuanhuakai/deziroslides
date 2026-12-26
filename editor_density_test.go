package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func TestEditorDensityPreference(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	if rel, err := filepath.Rel(dir, prefsPath()); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("test config path")
	}
	e, w := nativeEditorTest(t, store.NewPresentation(), "en", 1090, 670)
	h := e.h
	p := h.prefs
	for range 10 {
		if err := h.act("page.add", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.act("add", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.act("shape", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	e.setPan(editorZoom{scale: 1.25, x: 9, y: 5})
	e.pageScroll.ScrollTo(0, 260)
	w.Frame()
	sel, page, index, zoom := slices.Clone(e.selection), h.slideID, h.index, e.pan
	rev, doc := h.doc.Read().Revision, jsonText(h.doc.Read().Doc)
	if index < 1 || len(sel) == 0 || e.pageScroll.Y() != 260 {
		t.Fatal("invalid scroll fixture", index, sel, e.pageScroll.Y())
	}
	if err := h.act("density", "legacy"); err == nil {
		t.Fatal("invalid density accepted")
	}
	click := func(k string) {
		t.Helper()
		if err := w.Click(p.T(k)); err != nil {
			t.Fatal(k, err)
		}
		w.Frame()
		w.Frame()
	}
	click("settings")
	for _, d := range []string{"touch", "compact", "standard"} {
		click("density." + d)
		if h.prefs.EditorDensity() != d {
			t.Fatalf("expected %q, got %q", d, h.prefs.Density)
		}
		saveNativeUI(t, w, "density-settings-"+d)
		click("close")
		for _, action := range [][2]string{{"material", "glass"}, {"dark", ""}, {"material", "flat"}, {"dark", ""}} {
			if err := h.act(action[0], action[1]); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if e.pageScroll.Y() != 260 || !slices.Equal(sel, e.selection) || e.h.index != index || e.pan != zoom {
				t.Fatal("theme change lost edit state", action)
			}
		}
		if rev != h.doc.Read().Revision || doc != jsonText(h.doc.Read().Doc) || page != h.slideID || index != h.index || !slices.Equal(sel, e.selection) || zoom != e.pan || e.pageScroll.Y() != 260 {
			t.Fatal("lost author state", e.pageScroll.Y(), h.index, e.selection, e.pan)
		}
		data, err := os.ReadFile(prefsPath())
		var reloaded desktop.Prefs
		if err != nil || json.Unmarshal(data, &reloaded) != nil || reloaded.EditorDensity() != d {
			t.Fatal("preference not saved", err)
		}
		if d == "touch" {
			_, grips := e.handles(e.tr())
			found := false
			for _, g := range grips {
				if g.dir == "se" {
					found = e.gripAt(g.X+11, g.Y+2).dir == "se"
				}
			}
			if !found {
				t.Fatal("touch grip hit target")
			}
		}
		saveNativeUI(t, w, "density-editor-"+d)
		click("settings")
	}
	w.Key(0, ui.KeyEscape)
}

func TestSmallTouchWorkbench(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1090, 670)
	p := &e.h.prefs
	p.Density = "touch"
	e.h.refresh()
	w.Frame()
	w.Frame()
	split, ok := w.Find(p.T("resizeInspector"))
	if !ok {
		t.Fatal("missing splitter")
	}
	left := split.Center()
	left.X -= 176
	w.Drag(split.Center(), left)
	e.thumbWidth.Set(380)
	w.Frame()
	w.Frame()
	if e.plane.Bounds().W >= 300 {
		t.Fatal("expected narrow canvas", e.plane.Bounds())
	}
	key := p.T("quickViewMenu")
	r, ok := w.Find(key)
	if !ok || r.W < 43 || r.H < 43 || r.X < e.plane.Bounds().X {
		t.Fatal("unreachable view menu", r, e.plane.Bounds())
	}
	if err := w.Click(key); err != nil {
		t.Fatal(err)
	}
	checkMenu(t, w, p.T("zoomIn"))
	saveNativeUI(t, w, "density-narrow-menu")
	if err := w.Click(p.T("zoomIn")); err != nil || e.pan.scale <= 1 {
		t.Fatal(err, e.pan)
	}
	w.Frame()
	if err := w.Click(key); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Key(0, ui.KeyEnd)
	w.Frame()
	if !w.Focused(p.T("actualSize")) {
		t.Fatal("last quick action did not take focus")
	}
	if err := w.Click(p.T("actualSize")); err != nil {
		t.Fatal("last quick action is clipped", err)
	}
	w.Frame()
	if e.pan.scale <= 1.16 {
		t.Fatal("actual size action", e.pan)
	}
	e.thumbWidth.Set(136)
	w.Frame()
	w.Frame()
	for _, key := range []string{"newSlide", "newSection", "collapsePages"} {
		b, ok := w.Find(p.T(key))
		if !ok || b.W < 43 || b.H < 43 || b.X < 0 || b.X+b.W > e.plane.Bounds().X {
			t.Fatal("touch target", key, b, e.plane.Bounds())
		}
	}
	if err := w.Click(p.T("collapsePages")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if err := w.Click(p.T("expandPages")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	saveNativeUI(t, w, "density-narrow")
}
