package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type fileRequest struct {
	Token        string            `json:"token"`
	Tab          string            `json:"tab"`
	Action       string            `json:"action"`
	Index        int               `json:"index"`
	ID           string            `json:"id"`
	Examples     bool              `json:"examples"`
	Scene        string            `json:"scene"`
	UseSelection bool              `json:"selection"`
	Resolve      string            `json:"resolve"`
	Rebind       map[string]string `json:"rebind"`
	Mode         string            `json:"mode"`
	TargetTheme  bool              `json:"targetTheme"`
	Label        string            `json:"label"`
	Cover        string            `json:"cover"`
	Disable      bool              `json:"disable"`
}
type fileTask struct {
	fileRequest
	panel              filePanel
	snapshot           store.Snapshot
	ids                []string
	scene, slide, lang string
	step               int
	paths              []string
}

func (h *host) fileTask(q fileRequest) (fileTask, error) {
	p := h.files.panel
	if p == nil || p.token != q.Token {
		return fileTask{}, outputProblem("CONFLICT")
	}
	r := h.doc.Read()
	if p.revision != r.Revision && q.Action != "close" {
		return fileTask{}, outputProblem("CONFLICT")
	}
	panel := *p
	panel.replacements = maps.Clone(p.replacements)
	return fileTask{q, panel, r, slices.Clone(h.selection), h.sceneID, h.slideID, h.prefs.Language, h.index, slices.Clone(h.recentFiles())}, nil
}
func (a fileTask) insert() store.InsertOptions {
	return store.InsertOptions{SlideID: a.slide, SceneID: a.scene, Mode: a.Mode, TargetTheme: a.TargetTheme, Label: a.Label}
}
func (a fileTask) bundle() (*store.Bundle, error) {
	switch a.Tab {
	case "template":
		return store.MakeTemplate(a.snapshot.Plan, a.Examples, a.lang)
	case "scene":
		opt := store.Selection{SceneID: cmp.Or(a.Scene, a.scene), Resolve: a.Resolve, Rebind: a.Rebind}
		if a.UseSelection {
			if len(a.ids) == 0 {
				return nil, outputProblem("NO_VISIBLE_SELECTION")
			}
			opt.SceneID = a.scene
			opt.Step = a.step
			opt.IDs = a.ids
		}
		return store.Extract(a.snapshot.Plan, opt)
	}
	return nil, outputProblem("INVALID_ARGUMENT")
}

func (b *Bridge) FileReview(raw string) (O, error) {
	var q fileRequest
	if json.Unmarshal([]byte(raw), &q) != nil {
		return nil, outputProblem("INVALID_ARGUMENT")
	}
	var a fileTask
	var e error
	mygo.RunOnMain(func() { a, e = b.h.fileTask(q) })
	if e != nil {
		return nil, e
	}
	r, p := a.snapshot, a.panel
	switch p.mode {
	case "library":
		var list []any
		for i, path := range a.paths {
			if s, e := os.Stat(path); e != nil || !s.Mode().IsRegular() {
				continue
			}
			item := O{"index": i, "name": filepath.Base(path), "kind": "JSON"}
			if dzs.Kind(path) != "" {
				file, e := dzs.Open(path)
				if e != nil {
					item["error"] = store.FileError(e).Code
				} else {
					info := file.Info(path)
					item["info"] = info
					item["kind"] = info.Kind
					if data, e := systemThumbnail(path, 320); e == nil {
						item["poster"] = pngURL(data)
					}
					file.Close()
				}
			}
			list = append(list, item)
		}
		return O{"items": list}, nil
	case "insert":
		if p.project == nil {
			return nil, outputProblem("INVALID_COMMAND")
		}
		result, e := b.h.doc.InsertPackage(r.Revision, true, p.project, a.insert())
		if e != nil && result.Review.Kind == "" {
			return nil, store.FileError(e)
		}
		if e != nil {
			result.Review.Issues = append(result.Review.Issues, *store.FileError(e))
		}
		plan, e := p.project.InspectScene(p.project.Book.Pages[0].SceneID())
		if e != nil {
			return nil, store.FileError(e)
		}
		return O{"review": result.Review, "plan": plan}, nil
	case "share":
		switch q.Tab {
		case "cover":
			if q.Disable {
				return O{}, nil
			}
			cover, e := coverPreview(context.Background(), r.Plan, r.Origin.Container, q.Cover)
			if e != nil && q.Cover != "" {
				return nil, errNoPreview
			}
			return O{"cover": coverURL(cover)}, nil
		case "JSON", "presentation":
			return O{}, nil
		}
		bundle, e := a.bundle()
		if e != nil {
			return nil, store.FileError(e)
		}
		result := O{"review": bundle.Review}
		if bundle.Ready() == nil {
			plan, e := store.Compile(bundle.Doc)
			if e != nil {
				return nil, store.FileError(e)
			}
			preview, e := plan.InspectScene(plan.Book.Pages[0].SceneID())
			if e == nil {
				result["plan"] = preview
			}
		}
		return result, nil
	case "rescue":
		out, e := store.Salvage(context.Background(), p.path, p.replacements)
		if e != nil && out == nil {
			return nil, store.FileError(e)
		}
		return O{"report": out}, nil
	}
	return O{}, nil
}
func (h *host) fileMenu(tab string) {
	r := h.doc.Read()
	var pages, scenes []O
	for _, page := range r.Book.Pages {
		if !r.PublicPage(page) {
			continue
		}
		pages = append(pages, O{"id": page.ID(), "title": fmt.Sprintf("%d · %s", page.Number, cmp.Or(page.Title(), page.ID()))})
	}
	for _, v := range store.List(r.Doc["scenes"]) {
		sc := store.Obj(v)
		id := store.Str(sc["id"])
		title := cmp.Or(store.Str(sc["title"]), store.Str(r.Book.Roots[id]["title"]), id)
		scenes = append(scenes, O{"id": id, "title": title})
	}
	h.panelForFile("share", "", nil, O{"tab": tab, "kind": r.Origin.Kind(), "pages": pages, "scenes": scenes, "scene": h.sceneID, "cover": h.files.cover, "selection": len(h.selection), "ids": h.selection, "disabled": h.prefs.NoPreviews})
}

func (h *host) fileAction(k, v string) error {
	switch k {
	case "files.cancel":
		if h.files.cancel != nil {
			h.files.progress = "cancellingWrite"
			h.cancelWrite()
			h.refresh()
		}
		return nil
	case "files.ready", "files.abort":
		if h.files.pending == "" || h.files.pending != v {
			return nil
		}
		h.files.pending = ""
		if k == "files.abort" {
			return errors.New(h.prefs.T("commitFailed"))
		}
		return h.save(h.files.saveAs)
	case "fileShare", "files.shareScene", "fileLibrary", "fileInsert":
		if e := h.flushNote(); e != nil {
			return e
		}
		if k == "fileLibrary" {
			h.panelForFile("library", "", nil, nil)
			return nil
		}
		if k == "fileInsert" {
			return h.load(k, "")
		}
		if k == "files.shareScene" {
			h.fileMenu("scene")
			return nil
		}
		h.fileMenu("template")
		return nil
	}
	var q fileRequest
	if json.Unmarshal([]byte(v), &q) != nil {
		return outputProblem("INVALID_ARGUMENT")
	}
	if q.Action == "close" {
		if h.files.panel != nil && h.files.panel.token == q.Token && h.files.cancel == nil {
			h.files.panel = nil
			h.refresh()
		}
		return nil
	}
	a, e := h.fileTask(q)
	if e != nil {
		return e
	}
	p := a.panel
	closeDialog := func() { h.files.panel = nil; h.refresh() }
	switch q.Action {
	case "recent":
		if p.mode != "library" || q.Index < 0 || q.Index >= len(a.paths) {
			return outputProblem("NOT_FOUND")
		}
		action := "open"
		if q.Mode == "editTemplate" || q.Mode == "editScene" {
			action = q.Mode
		}
		return h.load(action, a.paths[q.Index])
	case "clear":
		h.files.recent = []string{}
		if path := h.recentPath(); path != "" {
			if err := store.AtomicWrite(path, []byte("[]")); err != nil {
				return err
			}
		}
		h.panelForFile("library", "", nil, nil)
		return nil
	case "browse":
		if !slices.Contains([]string{"open", "editTemplate", "editScene", "fromTemplate", "fileInsert"}, q.Mode) {
			return outputProblem("INVALID_ARGUMENT")
		}
		return h.load(q.Mode, "")
	case "source":
		if p.mode != "insert" || p.project == nil {
			return outputProblem("INVALID_COMMAND")
		}
		return h.load("editScene", p.path)
	case "inspect":
		if p.mode != "diagnostic" {
			return outputProblem("INVALID_COMMAND")
		}
		return h.load("inspectFile", p.path)
	case "rescue":
		if p.mode != "diagnostic" || p.data["canRescue"] != true {
			return outputProblem("INVALID_COMMAND")
		}
		h.panelForFile("rescue", p.path, nil, nil)
		return nil
	case "relink":
		if p.mode != "rescue" {
			return outputProblem("INVALID_COMMAND")
		}
		files, err := chooseOpenFile(mygo.OpenDialogOptions{Parent: h.win, Title: h.prefs.T("locateMedia"), Filters: []mygo.FileFilter{{Name: h.prefs.T("embeddedFiles"), Extensions: []string{"jpg", "jpeg", "png", "gif", "webp", "svg", "mp4"}}}})
		if err != nil || len(files) == 0 {
			return err
		}
		replacement, err := replacementAsset(files[0])
		if err != nil {
			return err
		}
		h.files.panel.replacements[q.ID] = replacement
		h.files.panel.token = store.Unique("relink")
		h.refresh()
		return nil
	case "retry", "copy", "reload":
		if p.mode != "conflict" {
			return outputProblem("INVALID_COMMAND")
		}
		closeDialog()
		if q.Action == "reload" {
			path := a.snapshot.Path
			if path == "" {
				return outputProblem("NOT_FOUND")
			}
			mode := "open"
			if a.snapshot.Origin.SourceMode {
				if a.snapshot.Origin.Kind() == dzs.Template {
					mode = "editTemplate"
				} else {
					mode = "editScene"
				}
			}
			return h.load(mode, path)
		}
		return h.save(q.Action == "copy")
	case "insert":
		if h.readonly || p.mode != "insert" || p.project == nil {
			return outputProblem("READ_ONLY")
		}
		res, err := h.doc.InsertPackage(a.snapshot.Revision, false, p.project, a.insert())
		if err != nil {
			return err
		}
		if res.SlideID != "" {
			if err = h.switchPage(res.SlideID, res.SceneID); err != nil {
				return err
			}
		}
		h.selection = res.IDs
		h.index = 0
		h.scope = "global"
		closeDialog()
		return nil
	case "save":
		if p.mode != "share" && p.mode != "rescue" {
			return outputProblem("INVALID_ARGUMENT")
		}
		if p.mode == "share" && q.Tab == "cover" {
			if h.readonly {
				return outputProblem("READ_ONLY")
			}
			h.prefs.NoPreviews = q.Disable
			h.files.cover = q.Cover
			if h.win != nil {
				if e := h.writePrefs(); e != nil {
					return e
				}
			}
			closeDialog()
			return nil
		}
		if h.readonly && p.mode == "share" {
			return outputProblem("READ_ONLY")
		}
		return h.shareFile(a)
	}
	return outputProblem("INVALID_ARGUMENT")
}

func (h *host) shareFile(a fileTask) error {
	r := a.snapshot
	title := cmp.Or(store.SafeFilename(store.Str(store.Obj(r.Doc["meta"])["title"])), "Slides")
	if a.Tab == "scene" {
		title = cmp.Or(store.SafeFilename(store.Str(r.Book.Get("scenes", cmp.Or(a.Scene, a.scene))["title"])), title)
	}
	kind := a.Tab
	if a.panel.mode == "rescue" {
		kind = dzs.Presentation
		title = "Recovered"
	}
	if dzs.Ext(kind) == "" && kind != "JSON" {
		return outputProblem("INVALID_COMMAND")
	}
	ext := dzs.Ext(kind)
	if kind == "JSON" {
		ext = ".deziro.json"
	}
	path, err := h.saveDestination(title+ext, kind, "saveAs")
	if err != nil || path == "" {
		return err
	}
	denied := append(slices.Clone(r.Origin.Protected), r.Origin.Source, r.Path, a.panel.path)
	transaction := dzs.Transaction{Path: path, Overwrite: a.panel.mode != "rescue", Protect: denied}
	disable := h.prefs.NoPreviews || h.win == nil
	return h.startWrite("savingCopy", func(ctx context.Context) error {
		before, e := dzs.Baseline(path)
		if e != nil {
			return e
		}
		transaction.Expected = &before
		transaction.Commit = func(swap func() (dzs.Fingerprint, error)) error { return h.doc.CommitExport(r, swap) }
		if kind == "JSON" {
			return store.ExportJSON(ctx, transaction, r.Doc, r.Origin.Container)
		}
		var d O
		var c dzs.Package
		switch {
		case a.panel.mode == "rescue":
			result, e := store.Salvage(ctx, a.panel.path, a.panel.replacements)
			if e != nil {
				return e
			}
			d = result.Project.Doc
			c = result.Project.Origin.Container
		case kind == dzs.Presentation:
			c = r.Origin.Container
			c.Kind = dzs.Presentation
			c.ID = dzs.New(kind).ID
			c.Created = dzs.Writer
			c.Entry = O{"slideId": a.slide}
			d = r.Doc
		default:
			b, e := a.bundle()
			if e != nil {
				return e
			}
			if e = b.Ready(); e != nil {
				return e
			}
			d, c = b.Doc, b.File
		}
		if !disable {
			plan, e := store.Compile(d)
			if e != nil {
				return e
			}
			c.Previews, e = makePreviews(ctx, plan, c, store.Str(c.Meta["x-coverSlideId"]), printer.render)
			if e != nil && !errors.Is(e, errNoPreview) {
				return e
			}
		}
		return store.WriteProject(ctx, transaction, d, c)
	}, func() { h.files.panel = nil; h.rememberFile(path) })
}

func (b *Bridge) StoredPreview(id string, revision uint64) string {
	r := b.h.doc.Visible()
	if revision != r.Revision {
		return ""
	}
	return coverURL(r.ThumbnailBytes(id))
}

func pngURL(b []byte) string {
	return "data:image/png;base64," + strings.TrimPrefix(coverURL(b), "data:image/webp;base64,")
}
