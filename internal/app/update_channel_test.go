package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/updates"
)

func updateTestPrefs(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, dir)
	}
	if rel, err := filepath.Rel(dir, prefsPath()); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("test config path")
	}
	previous := mygo.Updater.Prereleases()
	t.Cleanup(func() { mygo.Updater.SetPrereleases(previous) })
}

func TestUpdateChannelPreference(t *testing.T) {
	updateTestPrefs(t)
	old := version
	t.Cleanup(func() { version = old })
	version = "0.5.0-rc.3"
	if err := os.MkdirAll(filepath.Dir(prefsPath()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefsPath(), []byte(`{"material":"acrylic","auto":false,"dark":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	p := loadPrefs()
	if p.UpdateChannel != updates.Preview || p.Material != "cove" || p.Auto || !p.Dark {
		t.Fatal("old settings", p)
	}
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1090, 670)
	h := e.h
	h.prefs = p
	h.refresh()
	setupUpdates(h)
	if !mygo.Updater.Prereleases() {
		t.Fatal("startup didn't opt into preview")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stale := &updateCheck{cancel: cancel}
	h.updater.check = stale
	h.updater.next = &mygo.Update{Version: "0.5.0-rc.4"}
	h.available = "v0.5.0-rc.4"
	if err := h.act("updateChannel", updates.Stable); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil || h.available != "" || h.updater.next != nil || mygo.Updater.Prereleases() {
		t.Fatal("retained old check or offer")
	}
	h.updateChecked(stale, &mygo.Update{Version: "0.5.0-rc.4"}, nil)
	if h.available != "" || h.updater.next != nil || h.update != "" {
		t.Fatal("stale response returned after a switch")
	}
	if loadPrefs().UpdateChannel != updates.Stable {
		t.Fatal("explicit opt out lost")
	}
	if err := h.act("updateChannel", "nightly"); err == nil {
		t.Fatal("accepted unknown channel")
	}
	h.updater.installing = true
	if err := h.act("updateChannel", updates.Preview); err != nil || h.prefs.UpdateChannel != updates.Stable {
		t.Fatal("channel switched during install", err)
	}
	h.updater.installing = false
	if err := h.act("updateChannel", updates.Preview); err != nil {
		t.Fatal(err)
	}
	version = "0.5.0"
	if p := loadPrefs(); p.UpdateChannel != updates.Preview || p.Auto || !p.Dark || !mygo.Updater.Prereleases() {
		t.Fatal("lost explicit opt in on final", p)
	}
	w.Frame()
}

func TestThemeAndChannelControls(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			updateTestPrefs(t)
			doc, err := store.NewExample("gridRule", lang, "")
			if err != nil {
				t.Fatal(err)
			}
			e, w := nativeEditorTest(t, doc, lang, 1090, 670)
			h := e.h
			e.do("seek", "1")
			h.shell.Navigation.Set("treeNav")
			h.shell.ShowAnimations()
			h.prefs.UpdateChannel = updates.Stable
			h.refresh()
			frame := func() { w.Frame(); w.Frame() }
			frame()
			revision := h.doc.Read().Revision
			click := func(k string) {
				t.Helper()
				if err := w.Click(h.prefs.T(k)); err != nil {
					t.Fatal(k, err)
				}
				frame()
			}
			click("settings")
			click("channel.preview")
			if h.prefs.UpdateChannel != updates.Preview || loadPrefs().UpdateChannel != updates.Preview || !w.HasText(h.prefs.T("channel.previewHint")) {
				t.Fatal("preview switch")
			}
			click("auto")
			click("autoInstall")
			for _, theme := range []string{"scifi", "cove", "folio", "glass", "flat"} {
				click(theme)
				if h.prefs.ThemeKey() != theme || loadPrefs().ThemeKey() != theme {
					t.Fatal("theme not applied", theme)
				}
				w.SetVibrancy(h.prefs.Vibrancy() != mygo.VibrancyNone)
				frame()
				for _, k := range []string{"material", "channel.stable", "channel.preview", "check", "auto", "autoInstall", "close", theme} {
					if r, ok := w.Find(h.prefs.T(k)); !ok || r.X < 125 || r.X+r.W > 965 || r.Y < 10 || r.Y+r.H > 660 || r.H < 8 {
						t.Fatalf("%s/%s outside settings: %+v", theme, k, r)
					}
				}
				saveNativeUI(t, w, "settings-"+theme+"-"+lang)
				click("close")
				saveNativeUI(t, w, "editor-"+theme+"-"+lang)
				click("settings")
			}
			click("channel.stable")
			if h.prefs.UpdateChannel != updates.Stable || !h.prefs.Auto || !h.prefs.AutoInstall || h.doc.Read().Revision != revision || h.index != 1 {
				t.Fatal("lost settings or changed document")
			}
		})
	}
}

func TestSpeakerAndAudienceWithSkins(t *testing.T) {
	for _, speaker := range []bool{true, false} {
		a := nativeSurface(t, "matrix", "zh")
		view, kind := a.view, "show"
		if speaker {
			view, kind = a.speakerView, "speaker"
		}
		v := ui.NewTester(view, 1190, 740)
		v.SetLocale(a.prefs.Locale())
		v.SetSystemMenus(true)
		v.Frame()
		for _, material := range []string{"scifi", "cove", "folio", "glass", "flat"} {
			p := a.prefs
			p.Material = material
			p.Dark = material == "scifi" || material == "glass"
			v.SetVibrancy(speaker && p.Vibrancy() != mygo.VibrancyNone)
			a.restyle(p)
			v.Frame()
			v.Frame()
			saveNativeUI(t, v, kind+"-"+material)
			v.RightClickAt(ui.Point{X: 160, Y: 154})
			v.Frame()
			if v.SystemMenu() != nil || !v.HasText(p.T("menuTools")) {
				t.Fatal(kind, material, "missing themed menu")
			}
			v.Key(0, ui.KeyEscape)
			v.Frame()
		}
		v.Close()
	}
}
