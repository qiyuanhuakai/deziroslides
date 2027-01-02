package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var projects = []mygo.FileFilter{
	{Name: "DeziroSlides", Extensions: []string{"dzs", "dzst", "dzss", "json"}},
	{Name: "DeziroSlides (*.dzs)", Extensions: []string{"dzs"}},
	{Name: "DeziroSlides (*.dzst)", Extensions: []string{"dzst"}},
	{Name: "DeziroSlides (*.dzss)", Extensions: []string{"dzss"}},
	{Name: "JSON (*.deziro.json)", Extensions: []string{"json"}},
}
var chooseProjectFile = mygo.Dialog.Save
var chooseOpenFile = mygo.Dialog.Open

type filePanel struct {
	token, mode, path string
	revision          uint64
	project           *store.Project
	data              O
	replacements      map[string]O
}
type queuedSave struct {
	snapshot store.Snapshot
	as       bool
}

type fileState struct {
	queued         *queuedSave
	panel          *filePanel
	cancel         context.CancelFunc
	progress       string
	cancelledUntil time.Time
	cover          string
	recent         []string
	noHistory      bool
}

func (h *host) fileView() O {
	cancelled := time.Now().Before(h.files.cancelledUntil)
	if h.files.panel == nil && h.files.progress == "" && !h.doc.Visible().Origin.Indexing() && !cancelled {
		return nil
	}
	v := O{"progress": h.files.progress, "indexing": h.doc.Visible().Origin.Indexing(), "cancelled": cancelled}
	if dialog := h.files.panel; dialog != nil {
		v["mode"] = dialog.mode
		v["token"] = dialog.token
		v["data"] = dialog.data
		v["name"] = filepath.Base(dialog.path)
	}
	return v
}
func (h *host) panelForFile(mode, path string, p *store.Project, extra O) {
	if mode == "insert" && p != nil {
		if extra == nil {
			extra = O{}
		}
		extra["allowComponent"] = p.InlineComponent()
	}
	h.files.panel = &filePanel{token: store.Unique("file"), mode: mode, path: path, revision: h.doc.Read().Revision, project: p, data: extra, replacements: map[string]O{}}
	h.refresh()
}
func (h *host) pickFile(kind string) (string, error) {
	filter := projects
	switch kind {
	case "open":
		filter = append(slices.Clone(projects), mygo.FileFilter{Name: h.prefs.T("shellExtension") + " (*.dzsp)", Extensions: []string{"dzsp"}})
	case "fileInsert", "editScene":
		filter = projects[3:4]
	case "fromTemplate", "editTemplate":
		filter = projects[2:3]
	}
	files, e := chooseOpenFile(mygo.OpenDialogOptions{Parent: h.win, Title: h.prefs.T(kind), Filters: filter})
	if e != nil || len(files) == 0 {
		return "", e
	}
	return files[0], nil
}

func (h *host) load(kind, path string) error {
	if h.files.cancel != nil {
		return errors.New(h.prefs.T("writeInProgress"))
	}
	if kind == "new" || kind == "example" || kind == "exampleReport" || kind == "exampleExplore" {
		d := store.NewPresentation()
		if kind != "new" {
			name := map[string]string{"example": "traversal", "exampleReport": "geometry", "exampleExplore": "explore"}[kind]
			var e error
			d, e = store.NewExample(name, "", "")

			if e != nil {
				return e
			}
		}
		p, e := store.Compile(d)
		if e != nil {
			return e
		}
		h.openEditor(&store.Project{Plan: p}, kind == "new")
		return nil
	}
	if path == "" {
		var e error
		path, e = h.pickFile(kind)
		if e != nil || path == "" {
			return e
		}
	}
	if kind == "open" && strings.EqualFold(filepath.Ext(path), ".dzsp") {
		return h.reviewPackage(path)
	}
	var p *store.Project
	var e error
	if kind == "inspectFile" {
		p, e = store.OpenProjectMode(path, false, true)
	} else if kind == "open" && h.win != nil {
		p, e = store.OpenInitial(path)
	} else {
		p, e = store.OpenProject(path, false)
	}
	if e != nil {
		if h.win == nil || kind == "mcp" {
			return e
		}
		data := O{"problem": store.FileError(e)}
		if a, openErr := dzs.Open(path); openErr == nil {
			defer a.Close()
			info := a.Info(path)
			data["info"] = info
			if b := a.Cover(); len(b) > 0 {
				data["cover"] = coverURL(b)
			}
			if !info.ReadOnly && a.ReadRecoveryIndex() == nil {
				data["canRescue"] = true
			}
		}
		h.panelForFile("diagnostic", path, nil, data)
		return nil
	}
	actual := p.Origin.Kind()
	if (kind == "fromTemplate" || kind == "editTemplate") && actual != dzs.Template || (kind == "fileInsert" || kind == "editScene") && actual != dzs.Scene {
		return dzs.Fail("KIND_MISMATCH", "/file", actual)
	}
	if kind == "editTemplate" || kind == "editScene" {
		p.Origin.SourceMode = true
	}
	if kind == "inspectFile" {
		p.Origin.ReadOnly = true
	}
	if !p.Origin.ReadOnly && !p.Origin.SourceMode {
		switch actual {
		case dzs.Template:
			p, e = p.Instance()
			if e != nil {
				return e
			}
		case dzs.Scene:
			h.rememberFile(path)
			h.panelForFile("insert", path, p, O{"kind": actual})
			return nil
		}
	}
	if h.openEditor(p, false) && !p.Origin.ReadOnly && kind != "mcp" {
		h.rememberFile(path)
	}
	return nil
}
func (h *host) openEditor(p *store.Project, starter bool) bool {
	if h.files.cancel != nil || !h.discard() {
		return false
	}
	h.doc.Adopt(p)
	h.recovered = ""
	h.selection = nil
	h.index = 0
	h.scope = "global"
	h.files.panel = nil
	h.files.cancelledUntil = time.Time{}
	h.lastPrefetch = ""
	h.files.cover = store.Str(p.Origin.Container.Meta["x-coverSlideId"])
	h.workspace = workspace{token: store.Unique("work"), slideID: store.Str(p.Origin.Container.Entry["slideId"])}
	if p.Origin.Legacy {
		h.suggest = store.SuggestDZS(p.Origin.Source)
	}
	if starter {
		h.starterRevision = h.doc.Visible().Revision
	}
	h.readonly = p.Origin.ReadOnly
	h.refresh()
	if p.Origin.Indexing() {
		token := h.token
		src := p.Origin.Source
		go func() {
			err := h.doc.FinishOpening()
			mygo.RunOnMain(func() {
				if h.win == nil || h.win.IsDestroyed() || token != h.token {
					return
				}
				h.lastPrefetch = ""
				if err != nil {
					h.readonly = true
					h.panelForFile("diagnostic", src, nil, O{"problem": store.FileError(err), "canRescue": true})
					return
				}
				h.refresh()
				if h.show == nil {
					requestReclaim()
				}
			})
		}()
	}
	return true
}

// MyGo editors commit to the same UI thread as save. Snapshot only after
// the focused field and notes have committed their current text.
func (h *host) requestSave(as bool) error {
	if h.editor != nil {
		if err := h.editor.commitText(); err != nil {
			return err
		}
	}
	return h.save(as)
}

func (h *host) saveDestination(suggest, kind, label string) (string, error) {
	ext := dzs.Ext(kind)
	filter := projects[1:2]
	switch kind {
	case dzs.Template:
		filter = projects[2:3]
	case dzs.Scene:
		filter = projects[3:4]
	case "JSON":
		filter = projects[4:5]
		ext = ".deziro.json"
	}
	p, e := chooseProjectFile(mygo.SaveDialogOptions{Parent: h.win, DefaultPath: suggest, Title: h.prefs.T(label), Filters: filter})
	if e != nil || p == "" {
		return "", e
	}
	if strings.HasSuffix(strings.ToLower(p), ext) {
		return p, nil
	}
	if dzs.Kind(p) != "" || kind != "JSON" && strings.EqualFold(filepath.Ext(p), ".json") {
		return "", dzs.Fail("KIND_MISMATCH", "/destination", kind, ext)
	}
	if kind == "JSON" && strings.EqualFold(filepath.Ext(p), ".json") {
		p = strings.TrimSuffix(p, filepath.Ext(p))
	}
	p += ext
	// The system dialog only confirmed replacing the original typed name.
	if _, e := os.Lstat(p); e == nil {
		t := h.prefs.T
		answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: h.win, Type: mygo.MessageWarning, Title: "DeziroSlides", Message: t("overwrite") + "\n" + filepath.Base(p), Buttons: []string{t("cancel"), t("yes")}, DestructiveButtons: []int{1}})
		if err != nil || answer.Button != 1 {
			return "", err
		}
	} else if !os.IsNotExist(e) {
		return "", dzs.Fail("WRITE_FAILED", "/destination")
	}
	return p, nil
}
func (h *host) save(as bool) error {
	if err := h.flushNote(); err != nil {
		return err
	}
	if h.readonly {
		return errors.New(h.prefs.T("readonly"))
	}
	r := h.doc.Read()
	if h.files.cancel != nil {
		if h.files.progress == "savingFile" {
			// Coalesce repeated saves, keeping the last *requested* state.
			h.files.queued = &queuedSave{snapshot: r, as: as}
		}
		return nil
	}
	return h.saveSnapshot(r, as)
}

func (h *host) saveSnapshot(r store.Snapshot, as bool) error {
	path := r.Path
	// Older embedders may construct an in-memory v1 Store directly with an
	// explicit JSON path. UI imports always have an empty working path.
	if !as && path != "" && r.Origin.Kind() == dzs.Presentation && dzs.Kind(path) == "" && !r.Origin.Legacy && !r.Origin.GitSource {
		return h.doc.Save(path)
	}
	if as && r.Origin.GitSource {
		path = strings.TrimSuffix(store.SuggestDZS(path), ".dzs") + dzs.Ext(r.Origin.Kind())
	}
	if path == "" || as {
		if path == "" {
			path = h.suggest
		}
		if path == "" {
			path = r.Origin.Suggest(store.Str(store.Obj(r.Doc["meta"])["title"]))
		}
		var e error
		path, e = h.saveDestination(path, r.Origin.Kind(), "saveAs")
		if e != nil || path == "" {
			return e
		}
	}
	if as && dzs.SamePath(r.Path, path) {
		return dzs.Fail("CONFLICT", "/source")
	}
	disable := h.prefs.NoPreviews || (r.Origin.GitSource && !as)
	cover := h.files.cover
	if page, ok := r.Book.Page(cover); !ok || !r.PublicPage(page) {
		cover = ""
	}
	win := h.win
	write := func(ctx context.Context) error {
		opt := store.SaveOptions{Overwrite: r.Path != "" || !r.Origin.Legacy, Copy: as, CoverSlide: &cover}
		if !dzs.SamePath(r.Path, path) {
			b, err := dzs.Baseline(path)
			if err != nil {
				return err
			}
			opt.Expected = &b
		}
		if !disable && win != nil {
			images, err := savePreviews(ctx, r.Plan, r.Origin.Container, cover, renderExport, h.doc.PreviewBaseline(r.Origin.Container))
			if err != nil && !errors.Is(err, errNoPreview) {
				return err
			}
			opt.Previews = images
		}
		return h.doc.SaveSnapshot(ctx, path, r, opt)
	}
	return h.startWrite("savingFile", write, func() {
		if !h.doc.Read().Dirty {
			h.clearRecovered()
		}
		h.rememberFile(path)
		h.suggest = ""
		h.files.cover = cover
		if err := h.resumeSave(r); err != nil {
			h.report(err)
		}
	})
}

func (h *host) resumeSave(written store.Snapshot) error {
	q := h.files.queued
	h.files.queued = nil
	if q == nil || q.snapshot.Plan == written.Plan && !q.as {
		return nil
	}
	// The preceding write may have assigned a new name and fingerprint.
	// Preserve the queued content even if typing has continued in the meantime.
	saved := h.doc.Read()
	if q.snapshot.Origin != written.Origin && q.snapshot.Origin != saved.Origin {
		return dzs.Fail("CONFLICT", "/source")
	}
	q.snapshot.Origin, q.snapshot.Path = saved.Origin, saved.Path
	return h.saveSnapshot(q.snapshot, q.as)
}

func (h *host) cancelWrite() {
	h.files.queued = nil
	if h.files.cancel != nil {
		h.files.cancel()
	}
}
func (h *host) startWrite(label string, write func(context.Context) error, success func()) error {
	if h.win == nil {
		if err := write(context.Background()); err != nil {
			return err
		}
		success()
		h.refresh()
		return nil
	}
	if h.files.cancel != nil {
		return errors.New(h.prefs.T("writeInProgress"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.files.cancel = cancel
	h.files.cancelledUntil = time.Time{}
	h.files.progress = label
	h.refresh()
	go func() {
		err := write(ctx)
		cancel()
		mygo.RunOnMain(func() {
			if h.win.IsDestroyed() {
				return
			}
			h.files.progress = ""
			h.files.cancel = nil
			if err != nil {
				h.files.queued = nil
			}
			if err == nil {
				success()
			} else if errors.Is(err, context.Canceled) {
				until := time.Now().Add(3 * time.Second)
				h.files.cancelledUntil = until
				time.AfterFunc(time.Until(until), func() {
					mygo.RunOnMain(func() {
						if !h.win.IsDestroyed() && h.files.cancelledUntil == until {
							h.files.cancelledUntil = time.Time{}
							h.refresh()
						}
					})
				})
			} else {
				prob := store.FileError(err)
				if prob.Code == "CONFLICT" && label == "savingFile" {
					busy := prob.Path == "/file/busy"
					h.panelForFile("conflict", "", nil, O{"reload": !busy && h.doc.Read().Path != "", "busy": busy})
				} else {
					h.report(prob)
				}
			}
			h.refresh()
		})
	}()
	return nil
}

func coverURL(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	return "data:image/webp;base64," + base64.StdEncoding.EncodeToString(data)
}
func (h *host) recentPath() string {
	if h.win == nil || h.files.noHistory || prefsPath() == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(prefsPath()), "recent.json")
}
func (h *host) recentFiles() []string {
	if h.files.recent == nil {
		h.files.recent = []string{}
		if b, e := os.ReadFile(h.recentPath()); e == nil && len(b) < 256<<10 {
			var paths []string
			if json.Unmarshal(b, &paths) == nil {
				h.files.recent = paths[:min(24, len(paths))]
			}
		}
	}
	return h.files.recent
}
func (h *host) rememberFile(path string) {
	name := h.recentPath()
	if name == "" || path == "" {
		return
	}
	path, e := filepath.Abs(path)
	if e != nil {
		return
	}
	items := slices.DeleteFunc(slices.Clone(h.recentFiles()), func(other string) bool { return strings.EqualFold(other, path) })
	items = append([]string{path}, items...)
	h.files.recent = items[:min(len(items), 24)]
	raw, _ := json.Marshal(h.files.recent)
	_ = store.AtomicWrite(name, raw)
}
func (h *host) fileError(err error) string {
	t := h.prefs.T
	var diag *contract.Diagnostic
	if errors.As(err, &diag) {
		return packageDiagnostic(t, err)
	}
	var p *store.Problem
	var z *dzs.Error
	if !errors.As(err, &p) && !errors.As(err, &z) {
		return err.Error()
	}
	fault := store.FileError(err)
	message := t(fault.Code)
	if fault.Code == "WRITE_FAILED" && fault.Path == "/output/space" {
		message = t("saveDiskFull")
	} else if fault.Code == "CONFLICT" && fault.Path == "/file/busy" {
		message = t("saveFileBusy")
	}
	if key := "fileError." + fault.Code; t(key) != key {
		message = t(key)
	}
	detail := strings.TrimSpace(fault.Code + "  " + fault.Path)
	if len(fault.IDs) > 0 {
		detail += "  " + strings.Join(fault.IDs, ", ")
	}
	return fmt.Sprintf("%s\n%s", message, detail)
}
