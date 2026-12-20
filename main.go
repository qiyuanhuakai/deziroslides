// DeziroSlides is a native MyGo editor with an embedded, offline web renderer.
package main

import (
	"embed"
	"encoding/json"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/fontlist"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed examples/traversal.deziro.json
var example []byte

//go:embed examples/geometry.deziro.json
var reportExample []byte

//go:embed examples/explore.deziro.json
var explorationExample []byte

//go:embed docs/icon.png
var icon []byte

//go:embed frontend/package.json
var packageJSON []byte

var version string

func init() {
	if version == "" {
		var info struct{ Version string }
		if err := json.Unmarshal(packageJSON, &info); err != nil {
			panic(err)
		}
		version = info.Version
	}
}

type O = store.O
type host struct {
	workspace
	connections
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
	actions           map[string]func() error
}
type Bridge struct{ h *host }
type CanvasView struct {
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

var viewEvent = mygo.NewEvent[CanvasView]("view")
var previewEvent = mygo.NewEvent[bool]("preview")

// MyGo invokes bindings on independent goroutines. Serialize reads of the
// editor and window state with user input and native signal updates.
func (b *Bridge) View() CanvasView {
	var view CanvasView
	mygo.RunOnMain(func() { view = b.h.canvas() })
	return view
}
func (h *host) canvas() CanvasView {
	root := h.doc.Read()
	r := h.local(root)
	if root.Book != nil {
		sc := root.Book.Get("scenes", h.sceneID)
		if len(store.List(sc["views"])) > 0 || len(store.List(sc["bindings"])) > 0 {
			if p, e := root.InspectScene(h.sceneID); e == nil {
				r.Plan = p
			}
		}
	}
	return CanvasView{Navigator: h.navigator(root), Plan: r.Plan, Index: min(h.index, len(r.Steps)), Revision: r.Revision, Prefs: h.prefs, Theme: h.prefs.CanvasTheme(), ReadOnly: h.readonly, Ortho: h.ortho, Scope: h.scope, Selection: slices.Clone(h.selection)}
}
func (b *Bridge) Action(name, value string) error {
	var err error
	mygo.RunOnMain(func() { err = b.h.act(name, value) })
	return err
}
func (h *host) model() *desktop.Model {
	root := h.doc.Read()
	r := h.local(root)
	h.index = min(max(0, h.index), len(r.Steps))
	scene := r.At(h.index).S
	if h.index == 0 {
		h.scope = "global"
	}
	h.selection = slices.DeleteFunc(slices.Clone(h.selection), func(id string) bool { return scene.Elements[id] == nil })
	w, ht := store.Viewport(r.Doc)
	m := &desktop.Model{Prefs: h.prefs, Version: "v" + version, Title: store.Str(store.Obj(r.Doc["meta"])["title"]), Scope: h.scope, Index: h.index, Objects: scene.Objects(), Camera: scene.Camera, Selected: h.selection, Width: w, Height: ht, Dirty: r.Dirty, Undo: r.Undo, Redo: r.Redo, ReadOnly: h.readonly, Ortho: h.ortho, Fonts: h.fonts, Update: h.update}
	m.Available = h.available
	m.Objects = slices.DeleteFunc(slices.Clone(m.Objects), func(o O) bool { return store.Has(o, "x-master") })
	m.Cards = []desktop.Card{{}}
	h.pageModel(root, m)
	for i, v := range store.List(r.Doc["steps"]) {
		o := store.Obj(v)
		c := desktop.Card{ID: store.Str(o["id"]), Title: store.Str(o["title"]), Note: store.Str(o["note"]), Duration: r.Steps[i].Duration}
		if i+1 == h.index {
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
	h.drafts.Schedule(h.doc.Read())
	h.shell.Model.Set(h.model())
	if h.win != nil {
		viewEvent.Emit(h.win, h.canvas())
	}
}
func (h *host) do(k, v string) {
	if err := h.act(k, v); err != nil {
		h.report(err)
	}
}
func (h *host) report(err error) { mygo.Dialog.Error(h.prefs.T("error"), err.Error()) }
func prefsPath() string {
	dir, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(dir, "DeziroSlides", "settings.json")
}
func (h *host) writePrefs() error {
	if err := os.MkdirAll(filepath.Dir(prefsPath()), 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(h.prefs, "", "  ")
	return store.AtomicWrite(prefsPath(), data)
}
func (h *host) discard() bool {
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

var projects = []mygo.FileFilter{{Name: "DeziroSlides", Extensions: []string{"json"}}}
var chooseProjectFile = mygo.Dialog.Save

func (h *host) load(kind, path string) error {
	var raw []byte
	var err error
	switch kind {
	case "open":
		if path == "" {
			files, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: h.win, Title: h.prefs.T("open"), Filters: projects})
			if e != nil || len(files) == 0 {
				return e
			}
			path = files[0]
		}
		raw, err = os.ReadFile(path)
		if err != nil {
			return err
		}
	case "new":
		raw, _ = json.Marshal(store.NewPresentation())
	case "exampleReport":
		raw = reportExample
	case "exampleExplore":
		raw = explorationExample
	default:
		raw = example
	}
	d, err := store.Parse(raw)
	if err != nil {
		return err
	}
	legacy := d["schemaVersion"] != store.PresentationVersion
	d, err = store.Migrate(d)
	if err != nil {
		return err
	}
	if !h.discard() {
		return nil
	}
	// Never overwrite the original v1 file on the first Save.
	suggest := ""
	if legacy && path != "" {
		suggest = path
		for _, suffix := range []string{".json", ".deziro"} {
			if strings.HasSuffix(strings.ToLower(suggest), suffix) {
				suggest = suggest[:len(suggest)-len(suffix)]
			}
		}
		suggest += "-v2.deziro.json"
		path = ""
	}
	if err = h.doc.Load(d, path); err != nil {
		return err
	}
	h.clearRecovered()
	h.selection = nil
	h.index = 0
	h.scope = "global"
	h.workspace = workspace{token: store.Unique("work"), suggest: suggest}
	if kind == "new" {
		h.starterRevision = h.doc.Read().Revision
	}
	h.readonly = false
	h.refresh()
	return nil
}
func (h *host) save(as bool) error {
	path := h.doc.Read().Path
	if path == "" || as {
		if path == "" {
			path = h.suggest
			if path == "" {
				path = "Slides.deziro.json"
			}
		}
		p, e := chooseProjectFile(mygo.SaveDialogOptions{Parent: h.win, DefaultPath: path, Title: h.prefs.T("saveAs"), Filters: projects})
		if e != nil || p == "" {
			return e
		}
		path = p
		if !strings.HasSuffix(strings.ToLower(path), ".deziro.json") {
			if strings.EqualFold(filepath.Ext(path), ".json") {
				path = strings.TrimSuffix(path, filepath.Ext(path))
			}
			path += ".deziro.json"
			// The dialog's overwrite confirmation only covered the exact name it returned.
			if _, statErr := os.Stat(path); statErr == nil {
				t := h.prefs.T
				answer, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: h.win, Type: mygo.MessageWarning, Title: "DeziroSlides", Message: t("overwrite") + "\n" + path, Buttons: []string{t("cancel"), t("yes")}, DestructiveButtons: []int{1}})
				if e != nil || answer.Button != 1 {
					return e
				}
			} else if !os.IsNotExist(statErr) {
				return statErr
			}
		}
	}
	if err := h.doc.Save(path); err != nil {
		return err
	}
	h.clearRecovered()
	h.refresh()
	return nil
}

var ready []func(*host)
var cli []func([]string) bool

func main() {
	args := os.Args[1:]
	for _, f := range cli {
		if f(args) {
			return
		}
	}
	doc, err := store.New(store.NewPresentation(), "")
	if err != nil {
		log.Fatal(err)
	}
	h := &host{doc: doc, workspace: workspace{token: store.Unique("work"), starterRevision: doc.Read().Revision}, scope: "global", prefs: desktop.Prefs{Language: "zh", Material: "flat", Strip: true, Auto: true}, actions: map[string]func() error{}}
	if data, e := os.ReadFile(prefsPath()); e == nil {
		json.Unmarshal(data, &h.prefs)
	}
	frontend, _ := fs.Sub(assets, "frontend/dist")
	mygo.SetFrontend(frontend)
	mygo.App.SetName("DeziroSlides")
	mygo.Bind(&Bridge{h})
	mygo.Bind(printer)
	if len(args) > 0 && args[0] == "--bindings" {
		if e := mygo.WriteTypeScript("frontend/generated.ts"); e != nil {
			log.Fatal(e)
		}
		return
	}
	mygo.App.WhenReady(func() {
		h.initRecovery()
		h.shell = desktop.New(h.model(), h.do)
		// Windows only supports live changes on a window created with a
		// backdrop. Reserve compositing even when starting in FlatWhite.
		backdrop := h.prefs.Vibrancy()
		if runtime.GOOS == "windows" && backdrop == mygo.VibrancyNone {
			backdrop = mygo.VibrancyGlass
		}
		h.win = mygo.NewWindow(mygo.WindowOptions{Title: "DeziroSlides", Width: 1380, Height: 874, MinWidth: 1090, MinHeight: 670, Vibrancy: backdrop, Content: ui.View(h.shell.View)})
		if backdrop != h.prefs.Vibrancy() {
			h.win.SetVibrancy(h.prefs.Vibrancy())
		}
		h.win.SetIcon(icon)
		h.win.OnClose(func(e *mygo.CloseEvent) {
			if !h.discard() {
				e.PreventDefault()
			}
		})
		h.win.OnClosed(func() { h.drafts.Close(); h.clearRecovered(); mygo.App.Quit() })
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
		web, e := h.win.NewWebView(mygo.WebViewOptions{URL: "/"})
		if e != nil {
			log.Fatal(e)
		}
		h.shell.Web.Set(web)
		for _, f := range ready {
			f(h)
		}
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			if e = h.load("open", args[0]); e != nil {
				h.report(e)
			}
		}
		go func() {
			fonts := append([]string{"system-ui", "sans-serif", "serif", "monospace"}, fontlist.Installed()...)
			mygo.RunOnMain(func() { h.fonts = fonts; h.shell.Model.Set(h.model()) })
		}()
	})
	if err = mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
