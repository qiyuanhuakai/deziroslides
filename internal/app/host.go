// Package app implements the native editor, player, CLI and MCP host.
package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/fontlist"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/updates"
)

type O = store.O
type host struct {
	editor       *nativeEditor
	pendingTake  *takeDraft
	exportStatus deliveryStatus
	visualStatus deliveryStatus
	mcpArgs      []string
	workspace
	connections
	lastPrefetch      string
	files             fileState
	prefetch          store.Prefetch
	show              *show
	doc               *store.Store
	drafts            *store.Drafts
	recovered         string
	win               *mygo.Window
	shell             *desktop.Shell
	prefs             desktop.Prefs
	index             int
	scope             string
	selection, fonts  []string
	ortho, readonly   bool
	update, available string
	updater           updateState
	actions           map[string]func() error
}
type editorServices struct{ h *host }
type CanvasView struct {
	Files     O                   `json:"files,omitempty"`
	Navigator Navigator           `json:"navigator"`
	Plan      *store.Plan         `json:"plan"`
	Index     int                 `json:"index"`
	Revision  uint64              `json:"revision"`
	Prefs     desktop.Prefs       `json:"prefs"`
	Theme     desktop.CanvasTheme `json:"theme"`
	ReadOnly  bool                `json:"readOnly"`
	Ortho     bool                `json:"ortho"`
	Scope     string              `json:"scope"`
	Selection []string            `json:"selection"`
}

func (h *host) canvas() CanvasView {
	root := h.doc.Visible()
	r := h.local(root)
	if root.Book != nil {
		sc := root.Book.Get("scenes", h.sceneID)
		if root.Book.NeedsRuntime(sc) {
			if p, e := root.InspectScene(h.sceneID); e == nil {
				r.Plan = p
			}
		}
	}
	return CanvasView{Files: h.fileView(), Navigator: h.navigator(root), Plan: r.Plan, Index: min(h.index, len(r.Steps)), Revision: r.Revision, Prefs: h.prefs, Theme: h.prefs.CanvasTheme(), ReadOnly: h.readonly, Ortho: h.ortho, Scope: h.scope, Selection: slices.Clone(h.selection)}
}
func (h *host) model() *desktop.Model {
	root := h.doc.Visible()
	r := h.local(root)
	requested := h.index
	h.index = min(max(0, h.index), len(r.Steps))
	if e := h.editor; e != nil && e.cv != nil && e.clock.enabled && e.cv.Index > 0 && e.restoring == nil &&
		e.cv.Revision != r.Revision && e.cv.Navigator.Scene == h.sceneID && e.cv.Navigator.Current == h.slideID && e.cv.Index == requested && e.clock.address.step != r.Plan.ID(h.index) {
		if idx := r.Plan.Index(e.clock.address.step); idx > 0 {
			h.index = idx
		} else if e.hint != nil {
			e.notify(h.prefs.T("timeRemoved"))
		}
	}
	scene := h.editorState(r)
	if h.index == 0 {
		h.scope = "global"
	}
	h.selection = slices.DeleteFunc(slices.Clone(h.selection), func(id string) bool { return scene.Elements[id] == nil })
	w, ht := store.Viewport(r.Doc)
	m := &desktop.Model{Prefs: h.prefs, Version: "v" + version, Title: store.Str(store.Obj(r.Doc["meta"])["title"]), Scope: h.scope, Index: h.index, Objects: scene.Objects(), Camera: scene.Camera, Selected: h.selection, Width: w, Height: ht, Dirty: r.Dirty, Undo: r.Undo, Redo: r.Redo, ReadOnly: h.readonly, Ortho: h.ortho, Fonts: h.fonts, Update: h.update}
	m.Available = h.available
	m.UpdateLocked = h.updater.locked()
	if root.Origin != nil && root.Origin.SourceMode {
		m.SourceKind = root.Origin.Kind()
	}
	m.Objects = slices.DeleteFunc(slices.Clone(m.Objects), func(o O) bool { return store.Has(o, "x-master") })
	m.Cards = []desktop.Card{{}}
	h.pageModel(root, m)
	m.Ordinary = r.Plan.OrdinarySlide()
	for i, v := range store.List(r.Doc["steps"]) {
		o := store.Obj(v)
		c := desktop.Card{ID: store.Str(o["id"]), Title: store.Str(o["title"]), Note: store.Str(o["note"]), Duration: r.Steps[i].Duration}
		if i+1 == h.index || h.index == 0 && i == 0 {
			defs := o
			if win := r.Steps[i].Window; win != nil && win.Ahead > 0 {
				defs = store.Obj(store.List(r.Doc["steps"])[i+win.Ahead])
			}
			for _, v := range store.List(defs["x-motion"]) {
				c.Motion = append(c.Motion, store.Obj(v))
			}
			c.Starts = make(map[string]int)
			for _, tr := range r.Steps[i].Tracks {
				c.Starts[tr.OpID] = tr.Start
			}
		}
		for _, u := range store.List(o["ops"]) {
			c.Ops = append(c.Ops, store.Obj(u))
		}
		m.Cards = append(m.Cards, c)
	}
	return m
}
func (h *host) refresh() {
	if s := h.show; s != nil && s.surface != nil && s.surface.prefs != h.prefs {
		if s.speaker != nil && !s.speaker.IsDestroyed() {
			s.speaker.SetTitle(h.prefs.T("presenter"))
			if h.prefs.Vibrancy() != s.surface.prefs.Vibrancy() {
				s.speaker.SetVibrancy(h.prefs.Vibrancy())
			}
		}
		if s.audience != nil && !s.audience.IsDestroyed() {
			s.audience.SetTitle(h.prefs.T(s.titleKey))
		}
		s.surface.restyle(h.prefs)
	}
	snap := h.doc.Visible()
	h.drafts.Schedule(snap)
	if h.win != nil && h.lastPrefetch != h.sceneID {
		h.prefetch.Start(snap, h.slideID)
		h.lastPrefetch = h.sceneID
	}
	h.shell.Model.Set(h.model())
	if h.editor != nil {
		h.editor.refresh(h.canvas())
	}
}
func (h *host) do(k, v string) {
	if err := h.act(k, v); err != nil {
		h.report(err)
	}
}
func (h *host) report(err error) { mygo.Dialog.Error(h.prefs.T("error"), h.fileError(err)) }
func prefsPath() string {
	dir, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(dir, "DeziroSlides", "settings.json")
}
func loadPrefs() desktop.Prefs {
	p := desktop.Prefs{Language: "zh", Material: "flat", Strip: true, Auto: true}
	if data, err := os.ReadFile(prefsPath()); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	p.Material = p.ThemeKey()
	p.UpdateChannel = updates.Channel(p.UpdateChannel, version)
	return p
}

func (h *host) writePrefs() error {
	if err := os.MkdirAll(filepath.Dir(prefsPath()), 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(h.prefs, "", "  ")
	return store.AtomicWrite(prefsPath(), data)
}
func (h *host) discard() bool {
	if h.editor != nil {
		if e := h.editor.commitText(); e != nil {
			h.report(e)
			return false
		}
	}
	if h.show != nil && h.show.take != nil && (h.show.take.capture != nil || h.show.take.ready) {
		h.speaker()
		return false
	}
	if h.pendingTake != nil {
		if err := h.author("recordings", O{"pending": true}); err != nil {
			h.report(err)
		}
		return false
	}
	if e := h.flushNote(); e != nil {
		h.report(e)
		return false
	}
	if !h.doc.Read().Dirty {
		return true
	}
	t := h.prefs.T
	result, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: h.win, Type: mygo.MessageWarning, Title: "DeziroSlides", Message: t("discard"), Buttons: []string{t("cancel"), t("yes")}, DestructiveButtons: []int{1}})
	return e == nil && result.Button == 1
}

var ready []func(*host)
var cli []func([]string) bool

func handleCommand(args []string) bool {
	if showHelp(args) {
		return true
	}
	if len(args) > 0 && args[0] == "commands" {
		if err := describeCommands(args[1:], os.Stdout); err != nil {
			exitDiagnostic(err, slices.Contains(args, "--json"))
		}
		return true
	}
	if len(args) > 0 && (args[0] == "mcp" || consoleEntry && args[0] == "--mcp") {
		if err := mcpCommand(args[1:]); err != nil {
			exitDiagnostic(err, false)
		}
		return true
	}
	if len(args) == 1 && args[0] == "--skill-path" {
		path, err := skillPath()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(path)
		return true
	}
	for _, f := range cli {
		if f(args) {
			return true
		}
	}
	return false
}

var testWindowOptions func(*mygo.WindowOptions)

// Windows can change vibrancy live only on a window created with a
// backdrop. Reserve that capability for both editor and speaker.
func newThemedWindow(opts mygo.WindowOptions) *mygo.Window {
	want := opts.Vibrancy
	if runtime.GOOS == "windows" && want == mygo.VibrancyNone {
		opts.Vibrancy = mygo.VibrancyGlass
	}
	if testWindowOptions != nil {
		testWindowOptions(&opts)
	}
	win := mygo.NewWindow(opts)
	if opts.Vibrancy != want {
		win.SetVibrancy(want)
	}
	return win
}

func runEditor(args []string) {
	stopPolicy := beginResourcePolicy()
	defer stopPolicy()
	doc, err := store.New(store.NewPresentation(), "")
	if err != nil {
		log.Fatal(err)
	}
	h := &host{doc: doc, workspace: workspace{token: store.Unique("work"), starterRevision: doc.Read().Revision}, scope: "global", prefs: loadPrefs(), actions: map[string]func() error{}}
	if len(args) > 0 && args[0] == "--mcp" {
		h.mcpArgs = args[1:]
	}
	configureGraphics(h.prefs)
	mygo.App.SetName("DeziroSlides")
	mygo.App.SetLanguages("zh-Hans", "en")
	mygo.App.SetLocale(h.prefs.Locale())
	mygo.App.WhenReady(func() {
		h.initRecovery()
		h.shell = desktop.New(h.model(), h.do)
		h.editor = newNativeEditor(h)
		flushWorkspace := bindWorkspaceFile(h.shell, workspacePath())
		if h.mcpArgs == nil && testWindowOptions == nil {
			h.editor.drafts.Set(len(h.drafts.List()))
		}
		h.shell.Content = h.editor.content
		h.shell.Logo, _ = ui.DecodeBitmap(icon)
		opts := mygo.WindowOptions{Title: "DeziroSlides", TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, Width: 1380, Height: 874, MinWidth: 1090, MinHeight: 670, Vibrancy: h.prefs.Vibrancy(), Content: ui.View(h.shell.View)}
		h.win = newThemedWindow(opts)
		h.shell.Window = h.win
		h.win.OnMaximize(func() { h.shell.Maximized.Set(true) })
		h.win.OnUnmaximize(func() { h.shell.Maximized.Set(false) })
		h.shell.Maximized.Set(h.win.IsMaximized())
		h.win.SetIcon(icon)
		h.win.OnClose(func(e *mygo.CloseEvent) {
			if h.files.cancel != nil || !h.discard() {
				e.PreventDefault()
				return
			}
			flushWorkspace()
		})
		h.win.OnClosed(func() { h.editor.close(); h.cancelWrite(); h.drafts.Close(); mygo.App.Quit() })
		h.win.OnFileDrop(func(event *mygo.FileDropEvent) {
			paths := event.Paths
			if len(paths) > 0 {
				if imageType(paths[0]) != "" {
					if err := h.dropImages(paths); err != nil {
						h.report(err)
					}
					return
				}
				if err := h.load("open", paths[0]); err != nil {
					h.report(err)
				}
			}
		})
		for _, f := range ready {
			f(h)
		}
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			if e := h.load("open", args[0]); e != nil {
				h.report(e)
			}
		}
		go func() {
			fonts := append([]string{"system-ui", "sans-serif", "serif", "monospace"}, fontlist.Installed()...)
			mygo.RunOnMain(func() { h.fonts = fonts; h.shell.Model.Set(h.model()); requestReclaim() })
		}()
	})
	if err = mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
